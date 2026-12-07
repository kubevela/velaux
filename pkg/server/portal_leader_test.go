/*
Copyright 2021 The KubeVela Authors.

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
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/kubernetes/fake"
	"k8s.io/client-go/tools/leaderelection/resourcelock"
)

// replicas is how many portal replicas are polling at once, and the most there ever were.
type replicas struct {
	mu            sync.Mutex
	polling, most int
	who           string
}

func (r *replicas) run(id string) func(context.Context) {
	return func(ctx context.Context) {
		r.mu.Lock()
		r.polling++
		r.who = id
		if r.polling > r.most {
			r.most = r.polling
		}
		r.mu.Unlock()
		<-ctx.Done()
		r.mu.Lock()
		r.polling--
		r.mu.Unlock()
	}
}

func (r *replicas) state() (int, int, string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.polling, r.most, r.who
}

func TestOnlyOnePortalReplicaPollsReleaseWatches(t *testing.T) {
	cs := fake.NewSimpleClientset()
	lock := func(id string) resourcelock.Interface {
		return &resourcelock.LeaseLock{
			LeaseMeta:  metav1.ObjectMeta{Namespace: "vela-system", Name: "apiserver-lock-release-watches"},
			Client:     cs.CoordinationV1(),
			LockConfig: resourcelock.ResourceLockConfig{Identity: id},
		}
	}
	timing := leaseTiming{Lease: time.Second, Renew: 500 * time.Millisecond, Retry: 100 * time.Millisecond}
	r := &replicas{}
	ctxA, stopA := context.WithCancel(context.Background())
	ctxB, stopB := context.WithCancel(context.Background())
	defer stopA()
	defer stopB()
	var ended atomic.Int32
	for _, c := range []struct {
		ctx context.Context
		id  string
	}{{ctxA, "a"}, {ctxB, "b"}} {
		go func(ctx context.Context, id string) {
			leadReleaseWatches(ctx, lock(id), timing, r.run(id))
			ended.Add(1)
		}(c.ctx, c.id)
	}

	require.Eventually(t, func() bool { n, _, _ := r.state(); return n == 1 }, 5*time.Second, 20*time.Millisecond)
	time.Sleep(time.Second)
	n, most, first := r.state()
	assert.Equal(t, 1, n, "one replica polls")
	assert.Equal(t, 1, most, "and never two at once")

	if first == "a" {
		stopA()
	} else {
		stopB()
	}
	require.Eventually(t, func() bool { n, _, who := r.state(); return n == 1 && who != first }, 5*time.Second, 20*time.Millisecond, "the other takes over")
	_, most, _ = r.state()
	assert.Equal(t, 1, most)
	assert.Eventually(t, func() bool { return ended.Load() == 1 }, 2*time.Second, 20*time.Millisecond, "a replica that is stopping stands no more")
}
