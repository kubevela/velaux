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
	"net/http"
	"net/url"
	"sort"
	"strings"
	"sync"
	"time"

	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// ReleaseService stages changes sent to a portal and takes them along the
// portal's release path: deployed to the first step, then promoted a step at
// a time. Each step is applied in the request that asks for it, as the user
// asking, so the portal never keeps a way to act for anyone.
type ReleaseService interface {
	// StageRelease keeps a change and checks it against every hub on the
	// path, applying nothing.
	StageRelease(ctx context.Context, user string, req apisv1.StageReleaseRequest) (*apisv1.Release, error)
	// StageWatchedRelease stages req as StageRelease does, as from watch.
	StageWatchedRelease(ctx context.Context, user, watch string, req apisv1.StageReleaseRequest) (*apisv1.Release, error)
	// DeployRelease applies a staged release to the path's first step.
	DeployRelease(ctx context.Context, user, id string) (*apisv1.Release, error)
	// PromoteRelease applies a deployed release to the next step, or again
	// to the step that failed.
	PromoteRelease(ctx context.Context, user, id string) (*apisv1.Release, error)
	// StopRelease ends a release where it is.
	StopRelease(ctx context.Context, user, id string) (*apisv1.Release, error)
	// AcknowledgeConflict lets a release past one of its conflicts.
	AcknowledgeConflict(ctx context.Context, user, id, conflict string) (*apisv1.Release, error)
	GetRelease(ctx context.Context, id string) (*apisv1.Release, error)
	ListReleases(ctx context.Context) (*apisv1.ListReleasesResponse, error)
}

type releaseServiceImpl struct {
	Store      datastore.DataStore `inject:"datastore"`
	HubService HubService          `inject:""`

	// running holds each release while a step of it is applied, so two
	// requests never move the same release at once.
	running sync.Map
}

// NewReleaseService stages releases and takes them along a portal's release path.
func NewReleaseService() ReleaseService {
	return &releaseServiceImpl{}
}

// definitionTypes is each definition kind's type, and the field of a listed
// definition of that type holding its spec.
var definitionTypes = map[string]struct{ typ, field string }{
	"ComponentDefinition":    {componentKind, "component"},
	"TraitDefinition":        {traitKind, "trait"},
	"PolicyDefinition":       {definitionTypePolicy, "policy"},
	"WorkflowStepDefinition": {surfaceWorkflowStep, "workflowStep"},
}

// releaseHubsAtOnce bounds the hubs one step is checked or applied on at a time.
const releaseHubsAtOnce = 8

func (r *releaseServiceImpl) StageRelease(ctx context.Context, user string, req apisv1.StageReleaseRequest) (*apisv1.Release, error) {
	return r.StageWatchedRelease(ctx, user, "", req)
}

func (r *releaseServiceImpl) StageWatchedRelease(ctx context.Context, user, watch string, req apisv1.StageReleaseRequest) (*apisv1.Release, error) {
	release, err := releaseOf(req)
	if err != nil {
		return nil, err
	}
	release.State, release.Step, release.StagedBy, release.Watch = apisv1.ReleaseStaged, -1, user, watch
	settings, err := r.HubService.GetHubSettings(ctx)
	if err != nil {
		return nil, err
	}
	if len(settings.ReleasePath) == 0 {
		return nil, bcode.ErrReleasePathMissing
	}
	if release.ID, err = randomHex(6); err != nil {
		return nil, err
	}
	hubs, err := r.HubService.ListHubs(ctx)
	if err != nil {
		return nil, err
	}
	for _, step := range settings.ReleasePath {
		release.Steps = append(release.Steps, model.ReleaseStepStatus{Name: step.Name, Labels: step.Labels, Hubs: []model.ReleaseHub{}})
	}
	for _, h := range hubs.Hubs {
		if i := stepOf(settings.ReleasePath, h.Labels); i >= 0 {
			release.Steps[i].Hubs = append(release.Steps[i].Hubs, model.ReleaseHub{Hub: h.Name, Skipped: releaseSkip(h)})
		}
	}
	conflicts, err := r.inFlight(ctx, release)
	if err != nil {
		return nil, err
	}
	for i := range release.Steps {
		conflicts = append(conflicts, r.applyStep(ctx, user, release, i, true)...)
	}
	release.Conflicts = conflicts
	if err := r.Store.Add(ctx, release); err != nil {
		return nil, err
	}
	klog.Infof("release %s of %s %s at %s staged by %q with %d conflicts", release.ID, release.Type, release.Name, release.Version, user, len(conflicts))
	return releaseDTO(release), nil
}

// releaseDefinition is the kind of a release of a definition.
const releaseDefinition = "definition"

// installKindsReleased is the kinds of install a release pins on each hub.
var installKindsReleased = map[string]bool{installAddon: true, installCrate: true}

// releaseOf is the release req stages: a definition, its version a digest of
// its spec, or an addon or crate, its version the tag.
func releaseOf(req apisv1.StageReleaseRequest) (*model.Release, error) {
	if in := req.Install; in != nil {
		if len(req.Object) > 0 || !installKindsReleased[in.Kind] || len(validation.IsDNS1123Label(in.Name)) > 0 || in.Version == "" || in.Registry == "" {
			return nil, bcode.ErrReleaseInvalid
		}
		spec, err := json.Marshal(apisv1.ApplyInstallRequest{Version: in.Version, Registry: in.Registry, Properties: in.Properties})
		if err != nil {
			return nil, err
		}
		return &model.Release{Kind: in.Kind, Type: in.Kind, Name: in.Name, Version: in.Version, Spec: spec}, nil
	}
	var obj struct {
		Kind     string `json:"kind"`
		Metadata struct {
			Name string `json:"name"`
		} `json:"metadata"`
		Spec json.RawMessage `json:"spec"`
	}
	if json.Unmarshal(req.Object, &obj) != nil {
		return nil, bcode.ErrReleaseInvalid
	}
	var spec map[string]interface{}
	def, ok := definitionTypes[obj.Kind]
	if !ok || obj.Metadata.Name == "" || json.Unmarshal(obj.Spec, &spec) != nil || spec == nil {
		return nil, bcode.ErrReleaseInvalid
	}
	item, _ := json.Marshal(map[string]json.RawMessage{"name": json.RawMessage(`"` + obj.Metadata.Name + `"`), def.field: obj.Spec})
	return &model.Release{
		Kind: releaseDefinition, Type: def.typ, Name: obj.Metadata.Name, Spec: obj.Spec,
		Version: allHubsLists["definitions"].versionBy.of(item).id,
	}, nil
}

// hubCall is the path on a hub that applies release, and what it is sent.
func hubCall(release *model.Release) (string, interface{}) {
	if release.Kind == releaseDefinition {
		return "/api/v1/definitions/" + url.PathEscape(release.Name), apisv1.ApplyDefinitionRequest{Type: release.Type, Spec: release.Spec, Release: release.ID}
	}
	var body apisv1.ApplyInstallRequest
	_ = json.Unmarshal(release.Spec, &body)
	body.Release = release.ID
	return "/api/v1/release_installs/" + release.Kind + "/" + url.PathEscape(release.Name), body
}

// inFlight is a conflict for each other release of the same thing that is
// neither done nor stopped.
func (r *releaseServiceImpl) inFlight(ctx context.Context, release *model.Release) ([]model.ReleaseConflict, error) {
	others, err := r.Store.List(ctx, &model.Release{Name: release.Name, Type: release.Type}, nil)
	if err != nil {
		return nil, err
	}
	out := []model.ReleaseConflict{}
	for _, e := range others {
		o := e.(*model.Release)
		if o.ID == release.ID || o.Kind != release.Kind || o.State == apisv1.ReleaseDone || o.State == apisv1.ReleaseStopped {
			continue
		}
		out = append(out, model.ReleaseConflict{ID: apisv1.ConflictInFlight + "/" + o.ID, Kind: apisv1.ConflictInFlight, Step: -1, Detail: o.ID})
	}
	sort.Slice(out, func(i, j int) bool { return out[i].ID < out[j].ID })
	return out, nil
}

func (r *releaseServiceImpl) DeployRelease(ctx context.Context, user, id string) (*apisv1.Release, error) {
	return r.advance(ctx, user, id, true)
}

func (r *releaseServiceImpl) PromoteRelease(ctx context.Context, user, id string) (*apisv1.Release, error) {
	return r.advance(ctx, user, id, false)
}

// advance applies a release to its next step, or again to a step that
// failed, once that step's conflicts, checked again first, are acknowledged.
func (r *releaseServiceImpl) advance(ctx context.Context, user, id string, deploy bool) (*apisv1.Release, error) {
	if _, busy := r.running.LoadOrStore(id, true); busy {
		return nil, bcode.ErrReleaseNotReady
	}
	defer r.running.Delete(id)
	release, err := r.get(ctx, id)
	if err != nil {
		return nil, err
	}
	var target int
	switch {
	case deploy && release.State == apisv1.ReleaseStaged:
		target = 0
	case !deploy && release.State == apisv1.ReleaseDeployed:
		target = release.Step + 1
	case !deploy && release.State == apisv1.ReleaseFailed:
		target = release.Step
	default:
		return nil, bcode.ErrReleaseNotReady
	}
	if err := r.rejoin(ctx, release, target); err != nil {
		return nil, err
	}
	inFlight, err := r.inFlight(ctx, release)
	if err != nil {
		return nil, err
	}
	release.Conflicts = refreshConflicts(release.Conflicts, target, append(inFlight, r.applyStep(ctx, user, release, target, true)...))
	for _, c := range release.Conflicts {
		if c.AcknowledgedBy == "" && (c.Step == target || c.Step == -1) {
			if err := r.Store.Put(ctx, release); err != nil {
				return nil, err
			}
			return nil, bcode.ErrReleaseConflicts
		}
	}
	r.applyStep(ctx, user, release, target, false)
	release.Step = target
	switch {
	case stepFailed(release.Steps[target]):
		release.State = apisv1.ReleaseFailed
	case target == len(release.Steps)-1:
		release.State = apisv1.ReleaseDone
	default:
		release.State = apisv1.ReleaseDeployed
	}
	if err := r.Store.Put(ctx, release); err != nil {
		return nil, err
	}
	klog.Infof("release %s %s at step %s by %q", release.ID, release.State, release.Steps[target].Name, user)
	return releaseDTO(release), nil
}

// releaseSkip is why hub is never released to, or "" where it is: releases
// need KubeVela 1.12 or later, its prereleases among them, as the hub's
// health check last read it.
func releaseSkip(hub apisv1.HubBase) string {
	if hub.Health == nil || hub.Health.KubeVelaVersion == "" {
		return "KubeVela version not known yet: the hub has not answered"
	}
	v := hub.Health.KubeVelaVersion
	var major, minor int
	if _, err := fmt.Sscanf(strings.TrimPrefix(v, "v"), "%d.%d", &major, &minor); err != nil {
		return "KubeVela " + v + " is not a version rollouts can read"
	}
	if major < 1 || (major == 1 && minor < 12) {
		return "KubeVela " + v + "; rollouts need 1.12 or later"
	}
	return ""
}

// rejoin sets step i's hubs to those that belong in it now, as hubs join
// and are relabelled between staging and reaching a step.
func (r *releaseServiceImpl) rejoin(ctx context.Context, release *model.Release, i int) error {
	hubs, err := r.HubService.ListHubs(ctx)
	if err != nil {
		return err
	}
	path := make([]apisv1.ReleaseStep, len(release.Steps))
	for j, s := range release.Steps {
		path[j] = apisv1.ReleaseStep{Name: s.Name, Labels: s.Labels}
	}
	known := map[string]model.ReleaseHub{}
	for _, h := range release.Steps[i].Hubs {
		known[h.Hub] = h
	}
	rejoined := []model.ReleaseHub{}
	for _, h := range hubs.Hubs {
		if stepOf(path, h.Labels) == i {
			k, ok := known[h.Name]
			if !ok {
				k = model.ReleaseHub{Hub: h.Name}
			}
			k.Skipped = releaseSkip(h)
			rejoined = append(rejoined, k)
		}
	}
	release.Steps[i].Hubs = rejoined
	return nil
}

// refreshConflicts is conflicts with those for step and every step replaced
// by found, each keeping its acknowledgement if it was found before.
func refreshConflicts(conflicts []model.ReleaseConflict, step int, found []model.ReleaseConflict) []model.ReleaseConflict {
	before := map[string]model.ReleaseConflict{}
	out := []model.ReleaseConflict{}
	for _, c := range conflicts {
		if c.Step == step || c.Step == -1 {
			before[c.ID] = c
		} else {
			out = append(out, c)
		}
	}
	for _, c := range found {
		if b, ok := before[c.ID]; ok {
			c.AcknowledgedBy, c.AcknowledgedAt = b.AcknowledgedBy, b.AcknowledgedAt
		}
		out = append(out, c)
	}
	return out
}

func stepFailed(step model.ReleaseStepStatus) bool {
	for _, h := range step.Hubs {
		if h.Error != "" {
			return true
		}
	}
	return false
}

// applyStep applies the release to each hub of step i as user, some at
// once; on a dry run it only asks. It returns the conflicts the hubs
// answered with: drift, and on a dry run, a refusal. A refusal of a real
// apply is left on the hub.
func (r *releaseServiceImpl) applyStep(ctx context.Context, user string, release *model.Release, i int, dryRun bool) []model.ReleaseConflict {
	path, body := hubCall(release)
	if dryRun {
		path += "?dryRun=true"
	}
	hubs := release.Steps[i].Hubs
	found := make([]*model.ReleaseConflict, len(hubs))
	var wg sync.WaitGroup
	slots := make(chan struct{}, releaseHubsAtOnce)
	for j := range hubs {
		if hubs[j].Skipped != "" {
			continue
		}
		wg.Add(1)
		go func(j int, h *model.ReleaseHub) {
			defer wg.Done()
			slots <- struct{}{}
			defer func() { <-slots }()
			var out apisv1.ApplyDefinitionResponse
			err := r.HubService.CallAs(ctx, h.Hub, http.MethodPut, path, user, body, &out)
			if !dryRun {
				h.By, h.Applied = user, err == nil
			}
			if err != nil {
				h.Error = reason(err)
				if dryRun {
					found[j] = &model.ReleaseConflict{ID: apisv1.ConflictWontApply + "/" + h.Hub, Kind: apisv1.ConflictWontApply, Hub: h.Hub, Step: i, Detail: h.Error}
				}
				return
			}
			h.Result, h.Differs, h.Error = out.Result, out.Differs, ""
			switch out.Drift {
			case apisv1.DefinitionDriftUnreleased:
				detail := "the hub holds a version no release put there"
				if release.Kind != releaseDefinition {
					detail = "installed on the hub outside rollouts; deploying takes it over"
				}
				found[j] = &model.ReleaseConflict{ID: apisv1.ConflictDrift + "/" + h.Hub, Kind: apisv1.ConflictDrift, Hub: h.Hub, Step: i, Detail: detail}
			case apisv1.DefinitionDriftChanged:
				found[j] = &model.ReleaseConflict{ID: apisv1.ConflictDrift + "/" + h.Hub, Kind: apisv1.ConflictDrift, Hub: h.Hub, Step: i,
					Detail: "changed on the hub since release " + out.HeldRelease}
			}
		}(j, &hubs[j])
	}
	wg.Wait()
	out := []model.ReleaseConflict{}
	for _, c := range found {
		if c != nil {
			out = append(out, *c)
		}
	}
	return out
}

func (r *releaseServiceImpl) StopRelease(ctx context.Context, user, id string) (*apisv1.Release, error) {
	if _, busy := r.running.LoadOrStore(id, true); busy {
		return nil, bcode.ErrReleaseNotReady
	}
	defer r.running.Delete(id)
	release, err := r.get(ctx, id)
	if err != nil {
		return nil, err
	}
	if release.State == apisv1.ReleaseDone || release.State == apisv1.ReleaseStopped {
		return nil, bcode.ErrReleaseNotReady
	}
	release.State = apisv1.ReleaseStopped
	if err := r.Store.Put(ctx, release); err != nil {
		return nil, err
	}
	klog.Infof("release %s stopped by %q", id, user)
	return releaseDTO(release), nil
}

func (r *releaseServiceImpl) AcknowledgeConflict(ctx context.Context, user, id, conflict string) (*apisv1.Release, error) {
	if _, busy := r.running.LoadOrStore(id, true); busy {
		return nil, bcode.ErrReleaseNotReady
	}
	defer r.running.Delete(id)
	release, err := r.get(ctx, id)
	if err != nil {
		return nil, err
	}
	for i := range release.Conflicts {
		c := &release.Conflicts[i]
		if c.ID != conflict {
			continue
		}
		if c.AcknowledgedBy == "" {
			now := time.Now()
			c.AcknowledgedBy, c.AcknowledgedAt = user, &now
			if err := r.Store.Put(ctx, release); err != nil {
				return nil, err
			}
			klog.Infof("release %s conflict %s acknowledged by %q", id, conflict, user)
		}
		return releaseDTO(release), nil
	}
	return nil, bcode.ErrReleaseConflictNotFound
}

func (r *releaseServiceImpl) get(ctx context.Context, id string) (*model.Release, error) {
	release := &model.Release{ID: id}
	if err := r.Store.Get(ctx, release); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrReleaseNotFound
		}
		return nil, err
	}
	return release, nil
}

func (r *releaseServiceImpl) GetRelease(ctx context.Context, id string) (*apisv1.Release, error) {
	release, err := r.get(ctx, id)
	if err != nil {
		return nil, err
	}
	return releaseDTO(release), nil
}

func (r *releaseServiceImpl) ListReleases(ctx context.Context) (*apisv1.ListReleasesResponse, error) {
	entities, err := r.Store.List(ctx, &model.Release{}, nil)
	if err != nil {
		return nil, err
	}
	out := &apisv1.ListReleasesResponse{Releases: []apisv1.Release{}}
	for _, e := range entities {
		d := releaseDTO(e.(*model.Release))
		d.Spec = nil
		out.Releases = append(out.Releases, *d)
	}
	sort.Slice(out.Releases, func(i, j int) bool { return out.Releases[i].CreateTime.After(out.Releases[j].CreateTime) })
	return out, nil
}

func releaseDTO(r *model.Release) *apisv1.Release {
	out := &apisv1.Release{ID: r.ID, Kind: r.Kind, Type: r.Type, Name: r.Name, Version: r.Version, Spec: r.Spec, State: r.State, Step: r.Step,
		StagedBy: r.StagedBy, Watch: r.Watch, CreateTime: r.CreateTime, UpdateTime: r.UpdateTime, Steps: []apisv1.ReleaseStepStatus{}, Conflicts: []apisv1.ReleaseConflict{}}
	for _, s := range r.Steps {
		step := apisv1.ReleaseStepStatus{Name: s.Name, Labels: s.Labels, Hubs: []apisv1.ReleaseHub{}}
		for _, h := range s.Hubs {
			step.Hubs = append(step.Hubs, apisv1.ReleaseHub{Hub: h.Hub, Result: h.Result, Differs: h.Differs, Error: h.Error, Applied: h.Applied, By: h.By, Skipped: h.Skipped})
		}
		out.Steps = append(out.Steps, step)
	}
	for _, c := range r.Conflicts {
		out.Conflicts = append(out.Conflicts, apisv1.ReleaseConflict{ID: c.ID, Kind: c.Kind, Hub: c.Hub, Step: c.Step, Detail: c.Detail,
			AcknowledgedBy: c.AcknowledgedBy, AcknowledgedAt: c.AcknowledgedAt})
	}
	return out
}
