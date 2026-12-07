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

package service

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// countingHub answers every list with one item, counting calls and the most in flight at once.
type countingHub struct {
	calls    atomic.Int32
	inFlight atomic.Int32
	maxSeen  atomic.Int32
	delay    time.Duration
	fail     atomic.Bool
	// busyFor answers 429 with this many seconds to wait, while above 0;
	// busyCalls is how many calls it answers so before answering again.
	busyFor   atomic.Int32
	busyCalls atomic.Int32
	// background counts the calls marked as the portal's own.
	background atomic.Int32
}

func (c *countingHub) serve(t *testing.T) *httptest.Server {
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c.calls.Add(1)
		n := c.inFlight.Add(1)
		defer c.inFlight.Add(-1)
		for {
			m := c.maxSeen.Load()
			if n <= m || c.maxSeen.CompareAndSwap(m, n) {
				break
			}
		}
		time.Sleep(c.delay)
		if r.Header.Get(BackgroundHeader) == "true" {
			c.background.Add(1)
		}
		if wait := c.busyFor.Load(); wait > 0 && c.busyCalls.Add(-1) >= 0 {
			w.Header().Set("Retry-After", fmt.Sprint(wait))
			w.WriteHeader(http.StatusTooManyRequests)
			_, _ = w.Write([]byte(`{"BusinessCode":12016,"Message":"too many calls; try again shortly"}`))
			return
		}
		if c.fail.Load() {
			w.WriteHeader(http.StatusInternalServerError)
			return
		}
		_, _ = w.Write([]byte(`{"projects":[{"name":"p"}],"applications":[{"name":"a"}],"envs":[],"targets":[]}`))
	}))
	t.Cleanup(s.Close)
	return s
}

func addHubs(t *testing.T, svc HubService, url string, names ...string) {
	t.Helper()
	for _, n := range names {
		_, err := svc.CreateHub(context.Background(), apisv1.CreateHubRequest{Name: n, URL: url, Key: euKey})
		require.NoError(t, err)
	}
}

func TestAllHubsReadsOneHub(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	svc := NewAllHubsService(0).(*allHubsServiceImpl)
	svc.HubService = hubSvc
	eu, us := &countingHub{}, &countingHub{}
	addHubs(t, hubSvc, eu.serve(t).URL, "eu")
	addHubs(t, hubSvc, us.serve(t).URL, "us")

	resp, err := svc.List(ctx, "fionnuala", "projects", nil, HubRead{Hub: "eu"})
	require.NoError(t, err)
	require.Len(t, resp.Hubs, 1)
	assert.Equal(t, "eu", resp.Hubs[0].Name)
	assert.Len(t, resp.Items, 1)
	assert.Zero(t, us.calls.Load(), "a read of one hub calls no other")

	apps, err := svc.AllHubsApplications(ctx, "fionnuala", HubRead{Hub: "us"})
	require.NoError(t, err)
	require.Len(t, apps.Hubs, 1)
	assert.Equal(t, "us", apps.Hubs[0].Name)

	_, err = svc.List(ctx, "fionnuala", "projects", nil, HubRead{Hub: "ap"})
	assert.Equal(t, bcode.ErrHubNotFound, err, "a hub the portal does not serve")
	_, err = svc.AllHubsApplications(ctx, "fionnuala", HubRead{Hub: "ap"})
	assert.Equal(t, bcode.ErrHubNotFound, err)
}

func TestAllHubsBoundsItsReads(t *testing.T) {
	hubSvc, _ := hubs(t)
	svc := NewAllHubsService(0).(*allHubsServiceImpl)
	svc.HubService = hubSvc
	hub := &countingHub{delay: 40 * time.Millisecond}
	url := hub.serve(t).URL
	var names []string
	for i := 0; i < 25; i++ {
		names = append(names, fmt.Sprintf("hub-%02d", i))
	}
	addHubs(t, hubSvc, url, names...)

	resp, err := svc.List(context.Background(), "fionnuala", "projects", nil, HubRead{})
	require.NoError(t, err)
	assert.Len(t, resp.Items, 25, "every hub is read")
	assert.LessOrEqual(t, hub.maxSeen.Load(), int32(maxHubReads), "no more than maxHubReads hubs at once")
}

// cachedSvc is an All Hubs service over one counting hub, with a clock the test moves.
func cachedSvc(t *testing.T) (*allHubsServiceImpl, *countingHub, func(time.Duration)) {
	hubSvc, _ := hubs(t)
	svc := NewAllHubsService(0).(*allHubsServiceImpl)
	svc.HubService = hubSvc
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	svc.cache.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	hub := &countingHub{}
	addHubs(t, hubSvc, hub.serve(t).URL, "eu")
	return svc, hub, func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }
}

func list(t *testing.T, svc *allHubsServiceImpl, user string, r HubRead) apisv1.HubPart {
	t.Helper()
	resp, err := svc.List(context.Background(), user, "projects", nil, r)
	require.NoError(t, err)
	require.Len(t, resp.Hubs, 1)
	return resp.Hubs[0]
}

func TestAllHubsCachesEachUsersRead(t *testing.T) {
	svc, hub, wait := cachedSvc(t)

	first := list(t, svc, "fionnuala", HubRead{})
	list(t, svc, "fionnuala", HubRead{})
	list(t, svc, "fionnuala", HubRead{Hub: "eu"})
	assert.Equal(t, int32(1), hub.calls.Load(), "the same user's read of the same list is answered from the cache")
	require.NotNil(t, first.ReadAt, "each part says when the hub gave it")

	list(t, svc, "brian", HubRead{})
	assert.Equal(t, int32(2), hub.calls.Load(), "each user's read is their own: a hub answers each as itself")

	wait(hubFreshEvery)
	list(t, svc, "fionnuala", HubRead{Fresh: true})
	assert.Equal(t, int32(3), hub.calls.Load(), "a fresh read skips the cache")
}

func TestAllHubsServesStaleAndRefreshes(t *testing.T) {
	svc, hub, advance := cachedSvc(t)
	first := list(t, svc, "fionnuala", HubRead{})

	advance(hubReadFreshFor + time.Second)
	stale := list(t, svc, "fionnuala", HubRead{})
	assert.Equal(t, first.ReadAt, stale.ReadAt, "an answer past hubReadFreshFor is served at once, as it was")
	assert.Eventually(t, func() bool { return hub.calls.Load() == 2 }, 5*time.Second, 10*time.Millisecond, "and read again in the background")
	assert.Eventually(t, func() bool {
		return list(t, svc, "fionnuala", HubRead{}).ReadAt.After(*first.ReadAt)
	}, 5*time.Second, 10*time.Millisecond, "the next read gets the refreshed answer")
	assert.Equal(t, int32(2), hub.calls.Load())

	advance(hubReadStaleFor + time.Second)
	again := list(t, svc, "fionnuala", HubRead{})
	assert.Equal(t, int32(3), hub.calls.Load(), "an answer past hubReadStaleFor is read again before answering")
	assert.True(t, again.ReadAt.After(*first.ReadAt))
}

func TestAllHubsCachesFailuresBriefly(t *testing.T) {
	svc, hub, advance := cachedSvc(t)
	hub.fail.Store(true)

	assert.NotEmpty(t, list(t, svc, "fionnuala", HubRead{}).Error)
	assert.NotEmpty(t, list(t, svc, "fionnuala", HubRead{}).Error)
	assert.Equal(t, int32(1), hub.calls.Load(), "a failed read is reused for hubReadFailedFor, so a broken hub holds up no page")

	hub.fail.Store(false)
	advance(hubReadFailedFor + time.Second)
	assert.Empty(t, list(t, svc, "fionnuala", HubRead{}).Error, "then read again")
	assert.Equal(t, int32(2), hub.calls.Load())
}

func TestAllHubsReadsOnceAtATime(t *testing.T) {
	svc, hub, _ := cachedSvc(t)
	hub.delay = 100 * time.Millisecond
	var wg sync.WaitGroup
	for i := 0; i < 5; i++ {
		wg.Add(1)
		go func() { defer wg.Done(); list(t, svc, "fionnuala", HubRead{}) }()
	}
	wg.Wait()
	assert.Equal(t, int32(1), hub.calls.Load(), "reads of the same list by the same user while one is in flight share it")
}

func TestAllHubsStreamsEachHubAsItAnswers(t *testing.T) {
	hubSvc, _ := hubs(t)
	svc := NewAllHubsService(0).(*allHubsServiceImpl)
	svc.HubService = hubSvc
	slow, fast := &countingHub{delay: 300 * time.Millisecond}, &countingHub{}
	addHubs(t, hubSvc, slow.serve(t).URL, "a-slow")
	addHubs(t, hubSvc, fast.serve(t).URL, "b-fast")

	var order []string
	var mu sync.Mutex
	err := svc.StreamList(context.Background(), "fionnuala", "projects", nil, HubRead{}, func(part *apisv1.AllHubsListResponse) {
		mu.Lock()
		defer mu.Unlock()
		require.Len(t, part.Hubs, 1)
		order = append(order, part.Hubs[0].Name)
	})
	require.NoError(t, err)
	assert.Equal(t, []string{"b-fast", "a-slow"}, order, "each hub's part is sent as it answers")

	var apps []string
	err = svc.StreamApplications(context.Background(), "fionnuala", HubRead{}, func(part *apisv1.AllHubsApplicationsResponse) {
		mu.Lock()
		defer mu.Unlock()
		apps = append(apps, part.Hubs[0].Name)
	})
	require.NoError(t, err)
	assert.ElementsMatch(t, []string{"a-slow", "b-fast"}, apps)
}

func TestAllHubsKeepsWhatIsInUseWarm(t *testing.T) {
	ctx := context.Background()
	svc, hub, advance := cachedSvc(t)
	first := list(t, svc, "fionnuala", HubRead{})

	assert.Zero(t, svc.cache.refreshDue(ctx), "an answer under hubReadRefreshAfter old is left alone")

	advance(hubReadRefreshAfter + time.Second)
	assert.Equal(t, 1, svc.cache.refreshDue(ctx), "an answer in use is read again once it is hubReadRefreshAfter old")
	assert.Eventually(t, func() bool { return hub.calls.Load() == 2 }, 5*time.Second, 10*time.Millisecond)
	assert.Eventually(t, func() bool {
		return list(t, svc, "fionnuala", HubRead{}).ReadAt.After(*first.ReadAt)
	}, 5*time.Second, 10*time.Millisecond, "so the next read is fresh without waiting on the hub")
	assert.Equal(t, int32(2), hub.calls.Load())

	advance(hubReadKeepWarmFor + time.Second)
	assert.Zero(t, svc.cache.refreshDue(ctx), "an answer nobody has asked for in hubReadKeepWarmFor is left to expire")
	list(t, svc, "fionnuala", HubRead{})
	assert.Equal(t, int32(3), hub.calls.Load(), "and past hubReadStaleFor it is read before answering")
}

func TestAllHubsRefreshesWhatIsOnScreenFirst(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	svc := NewAllHubsService(0).(*allHubsServiceImpl)
	svc.HubService = hubSvc
	now := time.Date(2026, 11, 23, 12, 0, 0, 0, time.UTC)
	var mu sync.Mutex
	svc.cache.now = func() time.Time { mu.Lock(); defer mu.Unlock(); return now }
	advance := func(d time.Duration) { mu.Lock(); now = now.Add(d); mu.Unlock() }
	behind, onScreen := &countingHub{}, &countingHub{}
	addHubs(t, hubSvc, behind.serve(t).URL, "behind")
	addHubs(t, hubSvc, onScreen.serve(t).URL, "shown")

	list(t, svc, "fionnuala", HubRead{Hub: "behind"})
	advance(5 * time.Second)
	list(t, svc, "fionnuala", HubRead{Hub: "shown"})
	advance(2 * time.Minute)
	list(t, svc, "fionnuala", HubRead{Hub: "shown"}) // an open page asks again
	time.Sleep(50 * time.Millisecond)
	before := onScreen.calls.Load()

	svc.cache.slots = make(chan struct{}, 1)
	advance(hubReadRefreshAfter)
	require.Equal(t, 1, svc.cache.refreshDue(ctx), "one slot free")
	assert.Eventually(t, func() bool { return onScreen.calls.Load() == before+1 }, 5*time.Second, 10*time.Millisecond,
		"what a page asked for within hubReadOnScreenFor is read first, though older answers are due")
	assert.Equal(t, int32(1), behind.calls.Load())
}

func TestAFreshReadIsNotRepeatedTooSoon(t *testing.T) {
	svc, hub, wait := cachedSvc(t)
	list(t, svc, "fionnuala", HubRead{Fresh: true})
	list(t, svc, "fionnuala", HubRead{Fresh: true})
	assert.Equal(t, int32(1), hub.calls.Load(), "a second fresh read so soon is served the answer just read")

	list(t, svc, "ciara", HubRead{Fresh: true})
	assert.Equal(t, int32(2), hub.calls.Load(), "each user's reads are their own")

	wait(hubFreshEvery)
	list(t, svc, "fionnuala", HubRead{Fresh: true})
	assert.Equal(t, int32(3), hub.calls.Load(), "once it has been a while, fresh reads again")
}

func TestTheCacheKeepsToItsSize(t *testing.T) {
	c := newHubReadCache()
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	c.now = func() time.Time { return now }
	c.maxBytes = 100
	body := func(context.Context) (json.RawMessage, error) { return json.RawMessage(strings.Repeat("x", 40)), nil }
	for _, k := range []string{"a", "b"} {
		c.read(context.Background(), k, false, body)
		now = now.Add(time.Second)
	}
	c.read(context.Background(), "a", false, body)
	now = now.Add(time.Second)
	c.read(context.Background(), "c", false, body)
	_, hasA := c.entries["a"]
	_, hasB := c.entries["b"]
	_, hasC := c.entries["c"]
	assert.True(t, hasA, "used again, so kept")
	assert.False(t, hasB, "the least recently used goes")
	assert.True(t, hasC)
	assert.LessOrEqual(t, c.bytes, int64(100))

	now = now.Add(time.Second)
	c.read(context.Background(), "a", false, body)
	c.keepDerived("a", c.entries["a"].at, 30, "worked out")
	_, hasC = c.entries["c"]
	assert.False(t, hasC, "what is worked out counts too, so the least recently used goes")
	v, ok := c.derived("a", c.entries["a"].at)
	assert.True(t, ok)
	assert.Equal(t, "worked out", v)
	assert.Equal(t, int64(70), c.bytes)
}
