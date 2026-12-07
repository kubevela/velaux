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
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// fakeTags is a registry's repositories and their tags; listing one records
// the reference and credentials it was asked with.
type fakeTags struct {
	mu    sync.Mutex
	tags  map[string][]string
	err   error
	asked []string
}

func (f *fakeTags) list(_ context.Context, conn *ArtifactRegistryConnection, repo string) ([]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.asked = append(f.asked, repo+" as "+conn.Username)
	if f.err != nil {
		return nil, f.err
	}
	return f.tags[repo], nil
}

type watchFixture struct {
	svc      *releaseWatchServiceImpl
	releases *releaseServiceImpl
	hubs     *releaseHubs
	tags     *fakeTags
	now      time.Time
}

func watches(t *testing.T) *watchFixture {
	t.Helper()
	ctx := context.Background()
	f := &watchFixture{hubs: newReleaseHubs(), tags: &fakeTags{tags: map[string][]string{}}, now: time.Date(2026, 11, 25, 9, 0, 0, 0, time.UTC)}
	f.hubs.path = f.hubs.path[:1]
	f.hubs.set("dev1", created)
	h, cli := hubs(t)
	f.releases = &releaseServiceImpl{Store: h.Store, HubService: f.hubs}
	registries := &artifactRegistryServiceImpl{Store: h.Store, KubeClient: cli, Namespace: "velaux-portal"}
	_, err := registries.CreateArtifactRegistry(ctx, apisv1.CreateArtifactRegistryRequest{Name: "ghcr", URL: "oci://ghcr.io/acme", Username: "bot", Password: "s3cret"})
	require.NoError(t, err)
	require.NoError(t, h.Store.Add(ctx, &model.User{Name: "watcher", Service: true}))
	require.NoError(t, h.Store.Add(ctx, &model.User{Name: "gormlaith"}))
	sys := systemInfoServiceImpl{Store: h.Store}
	withRollouts(t, true)
	_, err = sys.SetExperimentalFeature(ctx, ExperimentalReleases, true)
	require.NoError(t, err)
	f.svc = &releaseWatchServiceImpl{Store: h.Store, Registries: registries, Releases: f.releases, SysService: sys, listTags: f.tags.list, clock: func() time.Time { return f.now }}
	return f
}

func fooWatch() apisv1.CreateReleaseWatchRequest {
	return apisv1.CreateReleaseWatchRequest{
		Name: "foo", Registry: "ghcr", Kind: "addon", Artifact: "foo", HubRegistry: "acme", RunAs: "watcher",
	}
}

func TestAWatchStagesEachNewVersionOnce(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.4.0", "latest", "1.5.0-rc.1", "1.3.9"}

	w, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	assert.Equal(t, 5*time.Minute, time.Duration(w.IntervalSeconds)*time.Second, "every five minutes unless set")
	assert.Equal(t, "foo", w.Repository, "the artifact's own repository unless set")

	w, err = f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Equal(t, []string{"acme/foo as bot"}, f.tags.asked, "read below the registry's path, with its credentials")
	assert.Equal(t, "1.4.0", w.LastVersion, "the newest release, not a prerelease or a tag that is not semver")
	require.NotEmpty(t, w.LastRelease)
	r, err := f.releases.GetRelease(ctx, w.LastRelease)
	require.NoError(t, err)
	assert.Equal(t, "addon", r.Kind)
	assert.Equal(t, "1.4.0", r.Version)
	assert.Equal(t, "watcher", r.StagedBy, "staged as the watch's service account")
	assert.Equal(t, "foo", r.Watch)
	assert.Equal(t, []string{"check dev1 PUT /api/v1/release_installs/addon/foo as watcher"}, f.hubs.take())

	w, err = f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Equal(t, "1.4.0", w.LastVersion)
	assert.Empty(t, f.hubs.take(), "nothing new, nothing staged")

	f.tags.tags["acme/foo"] = append(f.tags.tags["acme/foo"], "1.5.0", "1.4.1", "1.6.0")
	w, err = f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Equal(t, "1.6.0", w.LastVersion, "a burst of tags is one release, of the newest")
	list, err := f.releases.ListReleases(ctx)
	require.NoError(t, err)
	assert.Len(t, list.Releases, 2)
}

func TestAWatchKeepsToItsRange(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.4.0", "1.9.2", "2.0.0", "2.1.0-rc.1"}
	req := fooWatch()
	req.Range = "^1.4"
	_, err := f.svc.CreateReleaseWatch(ctx, req)
	require.NoError(t, err)
	w, err := f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Equal(t, "1.9.2", w.LastVersion)

	req.Range = "not a range"
	req.Name = "bad"
	_, err = f.svc.CreateReleaseWatch(ctx, req)
	assert.Equal(t, bcode.ErrReleaseWatchInvalid, err)
}

func TestAWatchThatCannotReadItsRegistrySaysWhy(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	f.tags.err = errors.New("401 Unauthorized")
	w, err := f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Contains(t, w.LastError, "401 Unauthorized")
	assert.Empty(t, w.LastVersion)
	assert.Equal(t, f.now, w.LastChecked.UTC())

	f.tags.err = nil
	f.tags.tags["acme/foo"] = []string{"1.0.0"}
	w, err = f.svc.CheckReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Empty(t, w.LastError, "cleared once it reads again")
	assert.Equal(t, "1.0.0", w.LastVersion)
}

func TestAWatchIsCheckedWhenItsIntervalIsUp(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.0.0"}
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)

	f.svc.checkDue(ctx)
	assert.Len(t, f.tags.asked, 1, "a new watch is due at once")
	f.now = f.now.Add(4 * time.Minute)
	f.svc.checkDue(ctx)
	assert.Len(t, f.tags.asked, 1)
	f.now = f.now.Add(time.Minute)
	f.svc.checkDue(ctx)
	assert.Len(t, f.tags.asked, 2)
}

func TestAWatchIsCheckedForWhatItNeeds(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	for _, bad := range []func(*apisv1.CreateReleaseWatchRequest){
		func(r *apisv1.CreateReleaseWatchRequest) { r.Name = "Foo" },
		func(r *apisv1.CreateReleaseWatchRequest) { r.Kind = "chart" },
		func(r *apisv1.CreateReleaseWatchRequest) { r.Artifact = "" },
		func(r *apisv1.CreateReleaseWatchRequest) { r.HubRegistry = "" },
		func(r *apisv1.CreateReleaseWatchRequest) { r.IntervalSeconds = 30 },
		func(r *apisv1.CreateReleaseWatchRequest) { r.Repository = "../foo" },
	} {
		req := fooWatch()
		bad(&req)
		_, err := f.svc.CreateReleaseWatch(ctx, req)
		assert.Equal(t, bcode.ErrReleaseWatchInvalid, err, "%+v", req)
	}
	req := fooWatch()
	req.Registry = "nope"
	_, err := f.svc.CreateReleaseWatch(ctx, req)
	assert.Equal(t, bcode.ErrArtifactRegistryNotFound, err)
	req = fooWatch()
	req.RunAs = "gormlaith"
	_, err = f.svc.CreateReleaseWatch(ctx, req)
	assert.Equal(t, bcode.ErrReleaseWatchRunAs, err, "a watch runs as a service account, never a person")

	_, err = f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	_, err = f.svc.CreateReleaseWatch(ctx, fooWatch())
	assert.Equal(t, bcode.ErrReleaseWatchExists, err)
	assert.Equal(t, bcode.ErrArtifactRegistryInUse, f.svc.Registries.DeleteArtifactRegistry(ctx, "ghcr"), "a registry in use stays")
	require.NoError(t, f.svc.DeleteReleaseWatch(ctx, "foo"))
	require.NoError(t, f.svc.Registries.DeleteArtifactRegistry(ctx, "ghcr"))
}

func TestAPersonStagesAWatchedVersionByHand(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.0.0", "1.1.0"}
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)

	r, err := f.svc.StageWatchedVersion(ctx, "gormlaith", "foo", "1.0.0")
	require.NoError(t, err)
	assert.Equal(t, "1.0.0", r.Version)
	assert.Equal(t, "gormlaith", r.StagedBy, "staged as whoever asked")
	assert.Equal(t, "foo", r.Watch)
	w, err := f.svc.GetReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Empty(t, w.LastVersion, "an older version by hand does not move the watch")

	_, err = f.svc.StageWatchedVersion(ctx, "gormlaith", "foo", "9.9.9")
	assert.Equal(t, bcode.ErrReleaseWatchVersionNotFound, err)
}

func TestWatchesPauseWhileReleasesAreSwitchedOff(t *testing.T) {
	ctx := context.Background()
	f := watches(t)
	f.tags.tags["acme/foo"] = []string{"1.0.0"}
	_, err := f.svc.CreateReleaseWatch(ctx, fooWatch())
	require.NoError(t, err)
	_, err = f.svc.SysService.SetExperimentalFeature(ctx, ExperimentalReleases, false)
	require.NoError(t, err)

	f.svc.checkDue(ctx)
	assert.Empty(t, f.tags.asked, "no registry is read while releases are off")
	w, err := f.svc.GetReleaseWatch(ctx, "foo")
	require.NoError(t, err)
	assert.Nil(t, w.LastChecked, "and the watch is kept as it was")
}
