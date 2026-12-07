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
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// gapRefusingReleases refuses every release it is asked to stage.
type gapRefusingReleases struct {
	ReleaseService
	asked int
}

func (r *gapRefusingReleases) StageWatchedRelease(context.Context, string, string, apisv1.StageReleaseRequest) (*apisv1.Release, error) {
	r.asked++
	return nil, bcode.ErrReleaseInvalid
}

func TestAnUnknownWatchIsNotFoundForEveryAction(t *testing.T) {
	ctx := context.Background()
	f := watches(t)

	_, err := f.svc.GetReleaseWatch(ctx, "ghost")
	assert.Equal(t, bcode.ErrReleaseWatchNotFound, err)
	_, err = f.svc.UpdateReleaseWatch(ctx, "ghost", fooWatch())
	assert.Equal(t, bcode.ErrReleaseWatchNotFound, err)
	assert.Equal(t, bcode.ErrReleaseWatchNotFound, f.svc.DeleteReleaseWatch(ctx, "ghost"))
	_, err = f.svc.CheckReleaseWatch(ctx, "ghost")
	assert.Equal(t, bcode.ErrReleaseWatchNotFound, err)
	_, err = f.svc.StageWatchedVersion(ctx, "gormlaith", "ghost", "1.0.0")
	assert.Equal(t, bcode.ErrReleaseWatchNotFound, err)
	assert.Empty(t, f.tags.asked, "no registry is read for a watch that does not exist")
}

func TestAWatchCannotBeMovedOntoAPersonOrAnUnknownAccount(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)

	for _, runAs := range []string{"gormlaith", "nobody", ""} {
		req := fooWatch()
		req.RunAs = runAs
		_, err = f.svc.UpdateReleaseWatch(ctx, "foo", req)
		assert.Equal(t, bcode.ErrReleaseWatchRunAs, err, runAs)
	}
	w, err := f.svc.GetReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Equal(t, "watcher", w.RunAs, "a refused update leaves the watch as it was")
}

func TestAnUpdatedWatchKeepsItsNameAndHistory(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.0.0"}
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	_, err = f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)

	req := fooWatch()
	req.Name = "renamed"
	req.Range = "^2"
	req.IntervalSeconds = 600
	w, err := f.svc.UpdateReleaseWatch(ctx, "foo", req)
	require.NoError(t, err)
	assert.Equal(t, "foo", w.Name, "the path names the watch, not the body")
	assert.Equal(t, "^2", w.Range)
	assert.Equal(t, 600, w.IntervalSeconds)
	assert.Equal(t, "1.0.0", w.LastVersion, "a watch does not stage again what it already staged")

	_, err = f.svc.GetReleaseWatch(ctx, "renamed")
	assert.Equal(t, bcode.ErrReleaseWatchNotFound, err)
}

func TestWatchesAreListedEvenWhenThereAreNone(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	list, err := f.svc.ListReleaseWatches(ctx)
	require.NoError(t, err)
	assert.NotNil(t, list.Watches, "an empty list, not null")
	assert.Empty(t, list.Watches)

	for _, name := range []string{"zeta", "alpha"} {
		req := fooWatch()
		req.Name = name
		_, err = f.svc.CreateReleaseWatch(ctx, req)
		require.NoError(t, err)
	}
	list, err = f.svc.ListReleaseWatches(ctx)
	require.NoError(t, err)
	require.Len(t, list.Watches, 2)
	assert.ElementsMatch(t, []string{"alpha", "zeta"}, []string{list.Watches[0].Name, list.Watches[1].Name})
}

func TestWatchesAreListedInNameOrder(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	for _, name := range []string{"zeta", "alpha"} {
		req := fooWatch()
		req.Name = name
		_, err := f.svc.CreateReleaseWatch(ctx, req)
		require.NoError(t, err)
	}
	list, err := f.svc.ListReleaseWatches(ctx)
	require.NoError(t, err)
	require.Len(t, list.Watches, 2)
	assert.Equal(t, "alpha", list.Watches[0].Name)
	assert.Equal(t, "zeta", list.Watches[1].Name)
}

func TestAWatchThatCannotStageSaysWhyAndTriesAgain(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.0.0"}
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	refusing := &gapRefusingReleases{}
	f.svc.Releases = refusing

	w, err := f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Contains(t, w.LastError, "staging 1.0.0")
	assert.Empty(t, w.LastVersion, "not marked staged, so the next check tries again")
	assert.Empty(t, w.LastRelease)

	_, err = f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Equal(t, 2, refusing.asked)
}

func TestAWatchedVersionIsNotStagedByHandWhenTheRegistryCannotBeRead(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	refusing := &gapRefusingReleases{}
	f.svc.Releases = refusing
	f.tags.err = errors.New("401 Unauthorized")

	_, err = f.svc.StageWatchedVersion(ctx, "gormlaith", "foo", "1.0.0")
	assert.ErrorContains(t, err, "401 Unauthorized")
	assert.Zero(t, refusing.asked, "a version the registry was not seen to hold is never staged")
}

func TestAWatchWhoseRegistryIsGoneSaysSo(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	require.NoError(t, f.svc.Store.Add(ctx, &model.ReleaseWatch{Name: "orphan", Registry: "gone", Repository: "foo", Kind: "addon", Artifact: "foo", RunAs: "watcher", Interval: time.Minute}))

	w, err := f.svc.CheckReleaseWatch(ctx, "orphan")
	require.NoError(t, err)
	assert.Contains(t, w.LastError, "reading the registry")
	assert.Empty(t, f.tags.asked)

	_, err = f.svc.StageWatchedVersion(ctx, "gormlaith", "orphan", "1.0.0")
	assert.Equal(t, bcode.ErrArtifactRegistryNotFound, err)
}

func TestWatchesStopWithTheirContext(t *testing.T) {
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.0.0"}
	_, err := f.svc.CreateReleaseWatch(context.Background(), fooWatch())
	require.NoError(t, err)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	done := make(chan struct{})
	go func() {
		f.svc.RunReleaseWatches(ctx, time.Hour)
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(10 * time.Second):
		t.Fatal("RunReleaseWatches kept running after its context ended")
	}
	assert.Len(t, f.tags.asked, 1, "each due watch is checked once before the first tick")
}
