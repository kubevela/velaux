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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestThePortalsRefreshesSayTheyAreItsOwn(t *testing.T) {
	ctx := context.Background()
	svc, hub, advance := cachedSvc(t)
	list(t, svc, "fionnuala", HubRead{})
	assert.Zero(t, hub.background.Load(), "a read she asked for is hers")

	advance(hubReadRefreshAfter + time.Second)
	require.Equal(t, 1, svc.cache.refreshDue(ctx))
	assert.Eventually(t, func() bool { return hub.background.Load() == 1 }, 5*time.Second, 10*time.Millisecond,
		"keeping her answer fresh is the portal's doing, not hers")
}

func TestAShortWaitIsWaitedFor(t *testing.T) {
	svc, hub, _ := cachedSvc(t)
	hub.busyFor.Store(1)
	hub.busyCalls.Store(1)
	part := list(t, svc, "fionnuala", HubRead{})
	assert.Empty(t, part.Error, "the hub asked for a second, so the portal waited one")
	assert.Equal(t, int32(2), hub.calls.Load())
}

func TestALongWaitIsSaid(t *testing.T) {
	svc, hub, _ := cachedSvc(t)
	hub.busyFor.Store(30)
	hub.busyCalls.Store(1)
	part := list(t, svc, "fionnuala", HubRead{})
	assert.Equal(t, "this hub is busy; it asks to be called again in 30s", part.Error)
	assert.Equal(t, int32(1), hub.calls.Load(), "nobody is kept waiting half a minute")
}

func TestABusyHubKeepsItsLastAnswer(t *testing.T) {
	ctx := context.Background()
	svc, hub, advance := cachedSvc(t)
	first := list(t, svc, "fionnuala", HubRead{})

	hub.busyFor.Store(60)
	hub.busyCalls.Store(1)
	advance(hubReadRefreshAfter + time.Second)
	require.Equal(t, 1, svc.cache.refreshDue(ctx))
	assert.Eventually(t, func() bool { return hub.calls.Load() == 2 }, 5*time.Second, 10*time.Millisecond)

	again := list(t, svc, "fionnuala", HubRead{})
	assert.Empty(t, again.Error, "a busy hub's last answer is kept")
	assert.Equal(t, first.ReadAt, again.ReadAt, "and says when it was read")
	assert.Zero(t, svc.cache.refreshDue(ctx), "nor is the hub asked again before its wait is up")

	advance(61 * time.Second)
	assert.Equal(t, 1, svc.cache.refreshDue(ctx), "after which it is")
}
