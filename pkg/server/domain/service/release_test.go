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
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// releaseHubs is hubs on a release path; each answers an apply with what
// answer says for it, and every call is recorded.
type releaseHubs struct {
	HubService
	labels map[string]map[string]string
	// versions is each hub's KubeVela version, as its health check last read
	// it; a hub missing has not answered yet.
	versions map[string]string
	path     []apisv1.ReleaseStep
	mu       sync.Mutex
	answer   map[string]func(dryRun bool) (*apisv1.ApplyDefinitionResponse, error)
	calls    []string
}

func (h *releaseHubs) ListHubs(context.Context) (*apisv1.ListHubsResponse, error) {
	out := &apisv1.ListHubsResponse{}
	for name, l := range h.labels {
		hub := apisv1.HubBase{Name: name, Labels: l}
		if v, ok := h.versions[name]; ok {
			hub.Health = &apisv1.HubHealth{Reachable: true, KubeVelaVersion: v}
		}
		out.Hubs = append(out.Hubs, hub)
	}
	sort.Slice(out.Hubs, func(i, j int) bool { return out.Hubs[i].Name < out.Hubs[j].Name })
	return out, nil
}

func (h *releaseHubs) GetHubSettings(context.Context) (*apisv1.HubSettings, error) {
	return &apisv1.HubSettings{ReleasePath: h.path}, nil
}

func (h *releaseHubs) CallAs(_ context.Context, hub, method, path, user string, body, out interface{}) error {
	dryRun := strings.HasSuffix(path, "?dryRun=true")
	h.mu.Lock()
	kind := "apply"
	if dryRun {
		kind = "check"
	}
	h.calls = append(h.calls, fmt.Sprintf("%s %s %s %s as %s", kind, hub, method, strings.TrimSuffix(path, "?dryRun=true"), user))
	answer := h.answer[hub]
	h.mu.Unlock()
	switch req := body.(type) {
	case apisv1.ApplyDefinitionRequest:
		if req.Type != "trait" || string(req.Spec) != `{"appliesToWorkloads":["deployments.apps"]}` || req.Release == "" {
			return fmt.Errorf("unexpected apply %+v", req)
		}
	case apisv1.ApplyInstallRequest:
		if req.Version == "" || req.Registry != "acme" || req.Release == "" {
			return fmt.Errorf("unexpected install %+v", req)
		}
	default:
		return fmt.Errorf("unexpected body %T", body)
	}
	if answer == nil {
		return errors.New("unexpected hub " + hub)
	}
	res, err := answer(dryRun)
	if err != nil {
		return err
	}
	*(out.(*apisv1.ApplyDefinitionResponse)) = *res
	return nil
}

func (h *releaseHubs) take() []string {
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.calls
	h.calls = nil
	sort.Strings(out)
	return out
}

func (h *releaseHubs) set(hub string, answer func(dryRun bool) (*apisv1.ApplyDefinitionResponse, error)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.answer[hub] = answer
}

func created(bool) (*apisv1.ApplyDefinitionResponse, error) {
	return &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionCreated}, nil
}

func newReleaseHubs() *releaseHubs {
	return &releaseHubs{
		labels: map[string]map[string]string{
			"dev1": {"env": "dev"}, "stg1": {"env": "staging"}, "prod1": {"env": "prod"}, "prod2": {"env": "prod"}, "lab": {"env": "lab"},
		},
		versions: map[string]string{"dev1": "v1.12.0-alpha.2", "stg1": "v1.12.0", "prod1": "v1.12.1", "prod2": "v1.13.0", "lab": "v1.12.0"},
		path: []apisv1.ReleaseStep{
			{Name: "dev", Labels: []string{"env=dev"}},
			{Name: "staging", Labels: []string{"env=staging"}},
			{Name: "prod", Labels: []string{"env=prod"}},
		},
		answer: map[string]func(bool) (*apisv1.ApplyDefinitionResponse, error){
			"dev1": created, "stg1": created, "prod1": created, "prod2": created,
		},
	}
}

const scalerObject = `{"apiVersion":"core.oam.dev/v1beta1","kind":"TraitDefinition","metadata":{"name":"scaler","namespace":"vela-system"},"spec":{"appliesToWorkloads":["deployments.apps"]}}`

func releases(t *testing.T, hubs *releaseHubs) *releaseServiceImpl {
	_, store := serviceKeys(t)
	return &releaseServiceImpl{Store: store, HubService: hubs}
}

func stage(t *testing.T, svc *releaseServiceImpl, user string) *apisv1.Release {
	r, err := svc.StageRelease(context.Background(), user, apisv1.StageReleaseRequest{Object: json.RawMessage(scalerObject)})
	require.NoError(t, err)
	return r
}

func hubNames(step apisv1.ReleaseStepStatus) []string {
	var out []string
	for _, h := range step.Hubs {
		out = append(out, h.Hub)
	}
	return out
}

func TestAReleaseIsStagedThenDeployedAndPromotedAlongThePath(t *testing.T) {
	ctx := context.Background()
	hubs := newReleaseHubs()
	svc := releases(t, hubs)

	r := stage(t, svc, "gormlaith")
	assert.Equal(t, apisv1.ReleaseStaged, r.State)
	assert.Equal(t, -1, r.Step, "staged is on no step")
	assert.Equal(t, "trait", r.Type)
	assert.Equal(t, "scaler", r.Name)
	assert.NotEmpty(t, r.Version)
	assert.Empty(t, r.Conflicts)
	require.Len(t, r.Steps, 3)
	assert.Equal(t, []string{"dev1"}, hubNames(r.Steps[0]))
	assert.Equal(t, []string{"prod1", "prod2"}, hubNames(r.Steps[2]), "a hub in no step, lab, is left out")
	assert.Equal(t, apisv1.DefinitionCreated, r.Steps[2].Hubs[0].Result, "staging asks each hub what it would do")
	assert.False(t, r.Steps[2].Hubs[0].Applied)
	assert.Equal(t, []string{
		"check dev1 PUT /api/v1/definitions/scaler as gormlaith", "check prod1 PUT /api/v1/definitions/scaler as gormlaith",
		"check prod2 PUT /api/v1/definitions/scaler as gormlaith", "check stg1 PUT /api/v1/definitions/scaler as gormlaith",
	}, hubs.take(), "staging checks every hub on the path and applies nothing")

	_, err := svc.PromoteRelease(ctx, "iarlaith", r.ID)
	assert.Equal(t, bcode.ErrReleaseNotReady, err, "promote follows a deploy")

	r, err = svc.DeployRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseDeployed, r.State)
	assert.Equal(t, 0, r.Step)
	assert.True(t, r.Steps[0].Hubs[0].Applied)
	assert.Equal(t, "iarlaith", r.Steps[0].Hubs[0].By)
	assert.Equal(t, []string{"apply dev1 PUT /api/v1/definitions/scaler as iarlaith", "check dev1 PUT /api/v1/definitions/scaler as iarlaith"}, hubs.take(),
		"each step is checked again, then applied, as whoever pressed the button")
	_, err = svc.DeployRelease(ctx, "iarlaith", r.ID)
	assert.Equal(t, bcode.ErrReleaseNotReady, err, "a release is deployed once")

	r, err = svc.PromoteRelease(ctx, "dearbhail", r.ID)
	require.NoError(t, err)
	assert.Equal(t, 1, r.Step)
	r, err = svc.PromoteRelease(ctx, "dearbhail", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseDone, r.State, "applied to the last step is done")
	assert.Equal(t, 2, r.Step)
	_, err = svc.PromoteRelease(ctx, "dearbhail", r.ID)
	assert.Equal(t, bcode.ErrReleaseNotReady, err)

	list, err := svc.ListReleases(ctx)
	require.NoError(t, err)
	require.Len(t, list.Releases, 1)
	assert.Equal(t, "gormlaith", list.Releases[0].StagedBy)
}

func TestAReleaseStopsAtAStepThatFails(t *testing.T) {
	ctx := context.Background()
	hubs := newReleaseHubs()
	svc := releases(t, hubs)
	hubs.path = hubs.path[2:]
	refused := func(dryRun bool) (*apisv1.ApplyDefinitionResponse, error) {
		if dryRun {
			return created(dryRun)
		}
		return nil, errors.New("your roles on this hub do not allow it")
	}
	hubs.set("prod2", refused)

	r := stage(t, svc, "gormlaith")
	r, err := svc.DeployRelease(ctx, "gormlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseFailed, r.State)
	assert.True(t, r.Steps[0].Hubs[0].Applied, "the rest of the step is still applied")
	assert.Contains(t, r.Steps[0].Hubs[1].Error, "do not allow")

	hubs.set("prod2", created)
	r, err = svc.PromoteRelease(ctx, "gormlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseDone, r.State, "after a failure, the next go retries the same step")
	assert.Empty(t, r.Steps[0].Hubs[1].Error)

	r = stage(t, svc, "gormlaith")
	r, err = svc.StopRelease(ctx, "gormlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseStopped, r.State)
	_, err = svc.DeployRelease(ctx, "gormlaith", r.ID)
	assert.Equal(t, bcode.ErrReleaseNotReady, err)
}

func TestConflictsBlockARelease(t *testing.T) {
	ctx := context.Background()
	hubs := newReleaseHubs()
	svc := releases(t, hubs)
	earlier := stage(t, svc, "gormlaith")
	hubs.take()

	hubs.set("stg1", func(bool) (*apisv1.ApplyDefinitionResponse, error) {
		return &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionChanged, Drift: apisv1.DefinitionDriftChanged, HeldRelease: "r0"}, nil
	})
	hubs.set("prod1", func(bool) (*apisv1.ApplyDefinitionResponse, error) {
		return nil, bcode.ErrDefinitionSpecInvalid
	})
	r := stage(t, svc, "gormlaith")
	ids := map[string]apisv1.ReleaseConflict{}
	for _, c := range r.Conflicts {
		ids[c.ID] = c
	}
	require.Len(t, ids, 3, "%+v", r.Conflicts)
	assert.Equal(t, apisv1.ReleaseConflict{ID: "in-flight/" + earlier.ID, Kind: apisv1.ConflictInFlight, Step: -1, Detail: earlier.ID}, ids["in-flight/"+earlier.ID])
	assert.Equal(t, apisv1.ConflictDrift, ids["drift/stg1"].Kind)
	assert.Equal(t, 1, ids["drift/stg1"].Step)
	assert.Equal(t, "stg1", ids["drift/stg1"].Hub)
	assert.Contains(t, ids["drift/stg1"].Detail, "r0")
	assert.Equal(t, apisv1.ConflictWontApply, ids["wont-apply/prod1"].Kind)

	_, err := svc.DeployRelease(ctx, "iarlaith", r.ID)
	assert.Equal(t, bcode.ErrReleaseConflicts, err, "a conflict on every step blocks the first")
	_, err = svc.AcknowledgeConflict(ctx, "iarlaith", r.ID, "drift/nowhere")
	assert.Equal(t, bcode.ErrReleaseConflictNotFound, err)
	r, err = svc.AcknowledgeConflict(ctx, "iarlaith", r.ID, "in-flight/"+earlier.ID)
	require.NoError(t, err)
	for _, c := range r.Conflicts {
		if c.Kind == apisv1.ConflictInFlight {
			assert.Equal(t, "iarlaith", c.AcknowledgedBy)
			assert.NotNil(t, c.AcknowledgedAt)
		}
	}
	r, err = svc.DeployRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err, "a conflict on a later step does not block an earlier one")
	assert.Equal(t, 0, r.Step)

	_, err = svc.PromoteRelease(ctx, "iarlaith", r.ID)
	assert.Equal(t, bcode.ErrReleaseConflicts, err)
	r, err = svc.AcknowledgeConflict(ctx, "iarlaith", r.ID, "drift/stg1")
	require.NoError(t, err)
	r, err = svc.PromoteRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err, "acknowledged drift lets the release overwrite it")
	assert.Equal(t, 1, r.Step)

	hubs.set("prod1", created)
	r, err = svc.PromoteRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err, "a conflict gone by the time its step comes is dropped")
	assert.Equal(t, apisv1.ReleaseDone, r.State)
	for _, c := range r.Conflicts {
		assert.NotEqual(t, "wont-apply/prod1", c.ID)
	}
}

func TestAReleaseNeedsAPathAndADefinition(t *testing.T) {
	ctx := context.Background()
	hubs := newReleaseHubs()
	svc := releases(t, hubs)
	for _, bad := range []string{
		`{"kind":"Deployment","metadata":{"name":"x"},"spec":{}}`,
		`{"kind":"TraitDefinition","metadata":{},"spec":{}}`,
		`{"kind":"TraitDefinition","metadata":{"name":"x"}}`,
		`[1]`,
	} {
		_, err := svc.StageRelease(ctx, "gormlaith", apisv1.StageReleaseRequest{Object: json.RawMessage(bad)})
		assert.Equal(t, bcode.ErrReleaseInvalid, err, bad)
	}
	hubs.path = nil
	_, err := svc.StageRelease(ctx, "gormlaith", apisv1.StageReleaseRequest{Object: json.RawMessage(scalerObject)})
	assert.Equal(t, bcode.ErrReleasePathMissing, err)
	_, err = svc.GetRelease(ctx, "nope")
	assert.Equal(t, bcode.ErrReleaseNotFound, err)
}

func TestAnAddonOrCrateIsReleasedByPinningItsVersion(t *testing.T) {
	ctx := context.Background()
	hubs := newReleaseHubs()
	hubs.path = hubs.path[:1]
	svc := releases(t, hubs)

	foo := apisv1.StageInstall{Kind: "addon", Name: "foo", Version: "1.5.0", Registry: "acme", Properties: json.RawMessage(`{"replicas":2}`)}
	r, err := svc.StageRelease(ctx, "watcher", apisv1.StageReleaseRequest{Install: &foo})
	require.NoError(t, err)
	assert.Equal(t, "addon", r.Kind)
	assert.Equal(t, "addon", r.Type)
	assert.Equal(t, "foo", r.Name)
	assert.Equal(t, "1.5.0", r.Version, "the tag is the version")
	assert.Equal(t, []string{"check dev1 PUT /api/v1/release_installs/addon/foo as watcher"}, hubs.take())

	r, err = svc.DeployRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseDone, r.State)
	assert.Equal(t, []string{"apply dev1 PUT /api/v1/release_installs/addon/foo as iarlaith", "check dev1 PUT /api/v1/release_installs/addon/foo as iarlaith"}, hubs.take())

	crate := apisv1.StageInstall{Kind: "crate", Name: "foo", Version: "1.5.0", Registry: "acme", Properties: json.RawMessage(`{"replicas":2}`)}
	r, err = svc.StageRelease(ctx, "watcher", apisv1.StageReleaseRequest{Install: &crate})
	require.NoError(t, err)
	assert.Empty(t, r.Conflicts, "a crate is not the addon of the same name")
	assert.Equal(t, []string{"check dev1 PUT /api/v1/release_installs/crate/foo as watcher"}, hubs.take())

	for _, bad := range []apisv1.StageReleaseRequest{
		{Install: &apisv1.StageInstall{Kind: "chart", Name: "foo", Version: "1.5.0", Registry: "acme"}},
		{Install: &apisv1.StageInstall{Kind: "addon", Name: "Foo!", Version: "1.5.0", Registry: "acme"}},
		{Install: &apisv1.StageInstall{Kind: "addon", Name: "foo", Registry: "acme"}},
		{Install: &apisv1.StageInstall{Kind: "addon", Name: "foo", Version: "1.5.0"}},
		{Install: &foo, Object: json.RawMessage(scalerObject)},
	} {
		_, err := svc.StageRelease(ctx, "watcher", bad)
		assert.Equal(t, bcode.ErrReleaseInvalid, err, "%+v", bad.Install)
	}
}

func TestOnlyKubeVela112HubsAreReleasedTo(t *testing.T) {
	ctx := context.Background()
	hubs := newReleaseHubs()
	hubs.versions["prod2"] = "v1.11.2"
	delete(hubs.versions, "stg1")
	svc := releases(t, hubs)

	r := stage(t, svc, "gormlaith")
	assert.Empty(t, r.Conflicts, "an older hub is left out, not a conflict")
	assert.Equal(t, "KubeVela v1.11.2; rollouts need 1.12 or later", r.Steps[2].Hubs[1].Skipped)
	assert.Equal(t, "KubeVela version not known yet: the hub has not answered", r.Steps[1].Hubs[0].Skipped)
	assert.Empty(t, r.Steps[0].Hubs[0].Skipped, "1.12 prereleases count as 1.12")
	assert.Equal(t, []string{
		"check dev1 PUT /api/v1/definitions/scaler as gormlaith", "check prod1 PUT /api/v1/definitions/scaler as gormlaith",
	}, hubs.take(), "a skipped hub is never asked")

	r, err := svc.DeployRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err)
	hubs.take()
	hubs.versions["stg1"] = "v1.12.0"
	r, err = svc.PromoteRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseDeployed, r.State)
	assert.Empty(t, r.Steps[1].Hubs[0].Skipped, "checked again when its step is reached")
	assert.True(t, r.Steps[1].Hubs[0].Applied)

	r, err = svc.PromoteRelease(ctx, "iarlaith", r.ID)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ReleaseDone, r.State, "a step with a skipped hub still goes ahead")
	assert.False(t, r.Steps[2].Hubs[1].Applied)
	for _, c := range hubs.take() {
		assert.NotContains(t, c, "prod2")
	}
}
