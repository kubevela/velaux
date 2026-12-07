/*
Copyright 2026 The KubeVela Authors.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

	http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package server

import (
	"context"
	"net"
	"net/http"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/config"
	"github.com/kubevela/velaux/pkg/server/domain/service"
)

type countingTrust struct {
	service.PortalTrustService
	joins atomic.Int32
}

func (c *countingTrust) JoinPortal(context.Context, service.JoinConfig) error {
	c.joins.Add(1)
	return nil
}

func TestAHubJoinsOnlyOnceItIsServing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	trust := &countingTrust{}
	s := &restServer{cfg: config.Config{Join: config.JoinConfig{PortalURL: "https://portal.example.com"}}, PortalTrustService: trust, listening: make(chan struct{})}

	go s.joinPortal(ctx)
	time.Sleep(200 * time.Millisecond)
	assert.Zero(t, trust.joins.Load(), "the portal checks the hub's URL as it joins, so the hub must answer first")

	close(s.listening)
	assert.Eventually(t, func() bool { return trust.joins.Load() == 1 }, 2*time.Second, 20*time.Millisecond)
}

func TestServingIsSignalledOnceTheListenerIsOpen(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())
	s := &restServer{cfg: config.Config{BindAddr: addr}, listening: make(chan struct{})}

	go func() {
		_ = s.serve(ctx, &http.Server{Addr: addr, Handler: http.NotFoundHandler(), ReadHeaderTimeout: time.Second})
	}()

	select {
	case <-s.listening:
	case <-time.After(2 * time.Second):
		t.Fatal("never signalled")
	}
	conn, err := net.Dial("tcp", addr)
	require.NoError(t, err, "signalled only once a connection is accepted")
	_ = conn.Close()
}

func TestARequestUnderWayIsAnsweredWhenTheServerStops(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	l, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	addr := l.Addr().String()
	require.NoError(t, l.Close())
	started := make(chan struct{})
	slow := http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		close(started)
		time.Sleep(300 * time.Millisecond)
		_, _ = w.Write([]byte("joined"))
	})
	s := &restServer{listening: make(chan struct{})}
	stopped := make(chan error, 1)
	go func() {
		stopped <- s.serve(ctx, &http.Server{Addr: addr, Handler: slow, ReadHeaderTimeout: time.Second})
	}()
	<-s.listening

	answered := make(chan string, 1)
	go func() {
		res, err := http.Get("http://" + addr) //nolint:noctx
		if err != nil {
			answered <- err.Error()
			return
		}
		defer res.Body.Close()
		b := make([]byte, 16)
		n, _ := res.Body.Read(b)
		answered <- string(b[:n])
	}()
	<-started
	cancel()

	assert.Equal(t, "joined", <-answered, "a join the portal has taken the token for must reach the hub")
	select {
	case err := <-stopped:
		assert.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("never stopped")
	}
}

func TestNextJoinWaitStopsAtAMinute(t *testing.T) {
	want := []time.Duration{20 * time.Second, 40 * time.Second, time.Minute, time.Minute}
	wait := 10 * time.Second
	for i, w := range want {
		wait = nextJoinWait(wait)
		if wait != w {
			t.Fatalf("wait %d: got %s, want %s", i+1, wait, w)
		}
	}
}
