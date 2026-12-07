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
	"crypto/tls"
	"errors"
	"net/http"
	"path"
	"regexp"
	"slices"
	"time"

	"github.com/Masterminds/semver/v3"
	"github.com/google/go-containerregistry/pkg/authn"
	"github.com/google/go-containerregistry/pkg/name"
	"github.com/google/go-containerregistry/pkg/v1/remote"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// ReleaseWatchService watches OCI repositories on the portal's registries and
// stages a release of each new version of an addon or crate, as the service
// account each watch names. Deploying and promoting stay with people.
type ReleaseWatchService interface {
	ListReleaseWatches(ctx context.Context) (*apisv1.ListReleaseWatchesResponse, error)
	GetReleaseWatch(ctx context.Context, name string) (*apisv1.ReleaseWatch, error)
	CreateReleaseWatch(ctx context.Context, req apisv1.CreateReleaseWatchRequest) (*apisv1.ReleaseWatch, error)
	UpdateReleaseWatch(ctx context.Context, name string, req apisv1.CreateReleaseWatchRequest) (*apisv1.ReleaseWatch, error)
	DeleteReleaseWatch(ctx context.Context, name string) error
	// CheckReleaseWatch reads the watched repository now, staging its newest version if new.
	CheckReleaseWatch(ctx context.Context, name string) (*apisv1.ReleaseWatch, error)
	// StageWatchedVersion stages one version the watched repository holds, as user.
	StageWatchedVersion(ctx context.Context, user, name, version string) (*apisv1.Release, error)
	// RunReleaseWatches checks each watch whose interval is up, every tick, until ctx ends.
	RunReleaseWatches(ctx context.Context, tick time.Duration)
}

type releaseWatchServiceImpl struct {
	Store      datastore.DataStore     `inject:"datastore"`
	Registries ArtifactRegistryService `inject:""`
	Releases   ReleaseService          `inject:""`
	SysService SystemInfoService       `inject:""`

	// listTags is the tags of repo on a registry.
	listTags func(ctx context.Context, conn *ArtifactRegistryConnection, repo string) ([]string, error)
	clock    func() time.Time
}

// NewReleaseWatchService watches registries for new addon and crate versions.
func NewReleaseWatchService() ReleaseWatchService {
	return &releaseWatchServiceImpl{listTags: listOCITags, clock: time.Now}
}

const (
	defaultWatchInterval = 5 * time.Minute
	minWatchInterval     = time.Minute
)

// watchRepository is a repository path below a registry's: lower-case
// segments, with no '..'.
var watchRepository = regexp.MustCompile(`^[a-z0-9]+(?:[._-][a-z0-9]+)*(?:/[a-z0-9]+(?:[._-][a-z0-9]+)*)*$`)

// listOCITags is the tags of repo on the registry conn reaches.
func listOCITags(ctx context.Context, conn *ArtifactRegistryConnection, repo string) ([]string, error) {
	var opts []name.Option
	if conn.PlainHTTP {
		opts = append(opts, name.Insecure)
	}
	ref, err := name.NewRepository(conn.Host+"/"+repo, opts...)
	if err != nil {
		return nil, err
	}
	ropts := []remote.Option{remote.WithContext(ctx)}
	if conn.Username != "" || conn.Password != "" {
		ropts = append(ropts, remote.WithAuth(&authn.Basic{Username: conn.Username, Password: conn.Password}))
	}
	if conn.Insecure {
		t := http.DefaultTransport.(*http.Transport).Clone()
		// #nosec G402 -- the registry's admin chose to skip verification.
		t.TLSClientConfig = &tls.Config{InsecureSkipVerify: true}
		ropts = append(ropts, remote.WithTransport(t))
	}
	return remote.List(ref, ropts...)
}

// newestTag is the newest tag that is semver, within constraint where there
// is one, and newer than after where that is set; "" where there is none.
// Prereleases count only where the constraint asks for them.
func newestTag(tags []string, constraint *semver.Constraints, after string) string {
	var floor *semver.Version
	if after != "" {
		floor, _ = semver.NewVersion(after)
	}
	var best *semver.Version
	bestTag := ""
	for _, tag := range tags {
		v, err := semver.NewVersion(tag)
		if err != nil {
			continue
		}
		if constraint == nil && v.Prerelease() != "" {
			continue
		}
		if constraint != nil && !constraint.Check(v) {
			continue
		}
		if floor != nil && !v.GreaterThan(floor) {
			continue
		}
		if best == nil || v.GreaterThan(best) {
			best, bestTag = v, tag
		}
	}
	return bestTag
}

func (s *releaseWatchServiceImpl) ListReleaseWatches(ctx context.Context) (*apisv1.ListReleaseWatchesResponse, error) {
	entities, err := s.Store.List(ctx, &model.ReleaseWatch{}, &datastore.ListOptions{SortBy: []datastore.SortOption{{Key: keyName, Order: datastore.SortOrderAscending}}})
	if err != nil {
		return nil, err
	}
	out := &apisv1.ListReleaseWatchesResponse{Watches: []apisv1.ReleaseWatch{}}
	for _, e := range entities {
		out.Watches = append(out.Watches, watchDTO(e.(*model.ReleaseWatch)))
	}
	return out, nil
}

func (s *releaseWatchServiceImpl) GetReleaseWatch(ctx context.Context, name string) (*apisv1.ReleaseWatch, error) {
	w, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	out := watchDTO(w)
	return &out, nil
}

// fill checks req and sets w from it.
func (s *releaseWatchServiceImpl) fill(ctx context.Context, w *model.ReleaseWatch, req apisv1.CreateReleaseWatchRequest) error {
	repo := req.Repository
	if repo == "" {
		repo = req.Artifact
	}
	interval := time.Duration(req.IntervalSeconds) * time.Second
	if req.IntervalSeconds == 0 {
		interval = defaultWatchInterval
	}
	if len(validation.IsDNS1123Label(req.Name)) > 0 || !installKindsReleased[req.Kind] || len(validation.IsDNS1123Label(req.Artifact)) > 0 ||
		req.HubRegistry == "" || !watchRepository.MatchString(repo) || interval < minWatchInterval {
		return bcode.ErrReleaseWatchInvalid
	}
	if req.Range != "" {
		if _, err := semver.NewConstraint(req.Range); err != nil {
			return bcode.ErrReleaseWatchInvalid
		}
	}
	if _, err := s.Registries.ArtifactRegistryConnection(ctx, req.Registry); err != nil {
		return err
	}
	runAs := &model.User{Name: req.RunAs}
	if err := s.Store.Get(ctx, runAs); err != nil || !runAs.Service {
		return bcode.ErrReleaseWatchRunAs
	}
	w.Registry, w.Repository, w.Kind, w.Artifact, w.Range = req.Registry, repo, req.Kind, req.Artifact, req.Range
	w.HubRegistry, w.Properties, w.RunAs, w.Interval = req.HubRegistry, req.Properties, req.RunAs, interval
	return nil
}

func (s *releaseWatchServiceImpl) CreateReleaseWatch(ctx context.Context, req apisv1.CreateReleaseWatchRequest) (*apisv1.ReleaseWatch, error) {
	w := &model.ReleaseWatch{Name: req.Name}
	if err := s.fill(ctx, w, req); err != nil {
		return nil, err
	}
	if err := s.Store.Add(ctx, w); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil, bcode.ErrReleaseWatchExists
		}
		return nil, err
	}
	out := watchDTO(w)
	return &out, nil
}

func (s *releaseWatchServiceImpl) UpdateReleaseWatch(ctx context.Context, name string, req apisv1.CreateReleaseWatchRequest) (*apisv1.ReleaseWatch, error) {
	w, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	req.Name = name
	if err := s.fill(ctx, w, req); err != nil {
		return nil, err
	}
	if err := s.Store.Put(ctx, w); err != nil {
		return nil, err
	}
	out := watchDTO(w)
	return &out, nil
}

func (s *releaseWatchServiceImpl) DeleteReleaseWatch(ctx context.Context, name string) error {
	w, err := s.get(ctx, name)
	if err != nil {
		return err
	}
	return s.Store.Delete(ctx, w)
}

func (s *releaseWatchServiceImpl) CheckReleaseWatch(ctx context.Context, name string) (*apisv1.ReleaseWatch, error) {
	w, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	if err := s.check(ctx, w); err != nil {
		return nil, err
	}
	out := watchDTO(w)
	return &out, nil
}

// tags is the tags of w's repository.
func (s *releaseWatchServiceImpl) tags(ctx context.Context, w *model.ReleaseWatch) ([]string, error) {
	conn, err := s.Registries.ArtifactRegistryConnection(ctx, w.Registry)
	if err != nil {
		return nil, err
	}
	return s.listTags(ctx, conn, path.Join(conn.Prefix, w.Repository))
}

// check reads w's repository and stages its newest version if new, keeping
// why where it cannot; w is saved either way.
func (s *releaseWatchServiceImpl) check(ctx context.Context, w *model.ReleaseWatch) error {
	now := s.clock()
	w.LastChecked, w.LastError = &now, ""
	tags, err := s.tags(ctx, w)
	if err != nil {
		w.LastError = "reading the registry: " + err.Error()
		klog.Warningf("release watch %s: %s", w.Name, w.LastError)
		return s.Store.Put(ctx, w)
	}
	var constraint *semver.Constraints
	if w.Range != "" {
		constraint, _ = semver.NewConstraint(w.Range)
	}
	version := newestTag(tags, constraint, w.LastVersion)
	if version == "" {
		return s.Store.Put(ctx, w)
	}
	release, err := s.staged(ctx, w, version)
	if err == nil && release == nil {
		release, err = s.Releases.StageWatchedRelease(ctx, w.RunAs, w.Name, s.stageRequest(w, version))
	}
	if err != nil {
		w.LastError = "staging " + version + ": " + err.Error()
		klog.Warningf("release watch %s: %s", w.Name, w.LastError)
		return s.Store.Put(ctx, w)
	}
	w.LastVersion, w.LastRelease = version, release.ID
	klog.Infof("release watch %s staged %s %s %s as release %s", w.Name, w.Kind, w.Artifact, version, release.ID)
	return s.Store.Put(ctx, w)
}

// staged is the release w already staged of version, if any: another
// portal replica may have checked w at the same time.
func (s *releaseWatchServiceImpl) staged(ctx context.Context, w *model.ReleaseWatch, version string) (*apisv1.Release, error) {
	list, err := s.Store.List(ctx, &model.Release{Watch: w.Name}, nil)
	if err != nil {
		return nil, err
	}
	for _, e := range list {
		if r := e.(*model.Release); r.Version == version && r.Name == w.Artifact && r.Kind == w.Kind {
			return &apisv1.Release{ID: r.ID}, nil
		}
	}
	return nil, nil
}

func (s *releaseWatchServiceImpl) stageRequest(w *model.ReleaseWatch, version string) apisv1.StageReleaseRequest {
	return apisv1.StageReleaseRequest{Install: &apisv1.StageInstall{
		Kind: w.Kind, Name: w.Artifact, Version: version, Registry: w.HubRegistry, Properties: w.Properties,
	}}
}

func (s *releaseWatchServiceImpl) StageWatchedVersion(ctx context.Context, user, name, version string) (*apisv1.Release, error) {
	w, err := s.get(ctx, name)
	if err != nil {
		return nil, err
	}
	tags, err := s.tags(ctx, w)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(tags, version) {
		return nil, bcode.ErrReleaseWatchVersionNotFound
	}
	return s.Releases.StageWatchedRelease(ctx, user, w.Name, s.stageRequest(w, version))
}

// checkDue checks each watch whose interval is up, one at a time, while
// releases are switched on.
func (s *releaseWatchServiceImpl) checkDue(ctx context.Context) {
	if on, err := s.SysService.ExperimentalEnabled(ctx, ExperimentalReleases); err != nil || !on {
		return
	}
	entities, err := s.Store.List(ctx, &model.ReleaseWatch{}, nil)
	if err != nil {
		klog.Warningf("listing release watches: %s", err)
		return
	}
	now := s.clock()
	for _, e := range entities {
		w := e.(*model.ReleaseWatch)
		if w.LastChecked != nil && now.Before(w.LastChecked.Add(w.Interval)) {
			continue
		}
		if err := s.check(ctx, w); err != nil {
			klog.Warningf("release watch %s: %s", w.Name, err)
		}
	}
}

func (s *releaseWatchServiceImpl) RunReleaseWatches(ctx context.Context, tick time.Duration) {
	for {
		s.checkDue(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(tick):
		}
	}
}

func (s *releaseWatchServiceImpl) get(ctx context.Context, name string) (*model.ReleaseWatch, error) {
	w := &model.ReleaseWatch{Name: name}
	if err := s.Store.Get(ctx, w); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil, bcode.ErrReleaseWatchNotFound
		}
		return nil, err
	}
	return w, nil
}

func watchDTO(w *model.ReleaseWatch) apisv1.ReleaseWatch {
	return apisv1.ReleaseWatch{
		Name: w.Name, Registry: w.Registry, Repository: w.Repository, Kind: w.Kind, Artifact: w.Artifact, Range: w.Range,
		HubRegistry: w.HubRegistry, Properties: w.Properties, RunAs: w.RunAs, IntervalSeconds: int(w.Interval / time.Second),
		LastVersion: w.LastVersion, LastRelease: w.LastRelease, LastChecked: w.LastChecked, LastError: w.LastError,
		CreateTime: w.CreateTime, UpdateTime: w.UpdateTime,
	}
}
