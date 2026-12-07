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

package sync

import (
	"errors"
	"fmt"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/client-go/util/workqueue"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"

	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// fastQueue retries almost at once, so a test sees each requeue without waiting.
func fastQueue() workqueue.TypedRateLimitingInterface[*v1beta1.Application] {
	return workqueue.NewTypedRateLimitingQueue(
		workqueue.NewTypedItemExponentialFailureRateLimiter[*v1beta1.Application](time.Millisecond, time.Millisecond))
}

// failSync pops the application and reports a failed sync with err, as the worker does.
func failSync(t *testing.T, q workqueue.TypedRateLimitingInterface[*v1beta1.Application], err error) (requeued bool) {
	t.Helper()
	got := make(chan *v1beta1.Application, 1)
	go func() {
		item, shutdown := q.Get()
		if !shutdown {
			got <- item
		}
	}()
	select {
	case app := <-got:
		requeueFailed(q, app, err)
		q.Done(app)
		return true
	case <-time.After(2 * time.Second):
		return false
	}
}

func TestRequeueFailedWaitsForAdmin(t *testing.T) {
	defer func(d time.Duration) { waitForAdminInterval = d }(waitForAdminInterval)
	waitForAdminInterval = time.Millisecond

	q := fastQueue()
	defer q.ShutDown()
	app := &v1beta1.Application{ObjectMeta: metav1.ObjectMeta{Name: "hello-world", Namespace: "default"}}
	q.Add(app)

	// Until the platform has an admin, the application keeps coming back,
	// however long that takes.
	for i := 0; i < maxSyncRetries*3; i++ {
		if !failSync(t, q, bcode.ErrNoAdminUser) {
			t.Fatalf("application dropped after %d syncs without an admin user", i)
		}
	}
	if n := q.NumRequeues(app); n != 0 {
		t.Errorf("waiting for the admin counted as %d retries, want 0", n)
	}
	// Wrapped, it is still the same wait.
	if !failSync(t, q, fmt.Errorf("get or create project: %w", bcode.ErrNoAdminUser)) {
		t.Fatal("application dropped on a wrapped admin error")
	}
}

func TestRequeueFailedGivesUpOnOtherErrors(t *testing.T) {
	q := fastQueue()
	defer q.ShutDown()
	app := &v1beta1.Application{ObjectMeta: metav1.ObjectMeta{Name: "broken", Namespace: "default"}}
	q.Add(app)

	syncs := 0
	for failSync(t, q, errors.New("datastore unavailable")) {
		syncs++
		if syncs > maxSyncRetries+1 {
			break
		}
	}
	if syncs != maxSyncRetries+1 {
		t.Errorf("application synced %d times before being dropped, want %d", syncs, maxSyncRetries+1)
	}
}
