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

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/crate"
	crateservice "github.com/oam-dev/kubevela/pkg/crate/service"
	"github.com/oam-dev/kubevela/pkg/features"
	"github.com/oam-dev/kubevela/pkg/oam"
	"github.com/oam-dev/kubevela/pkg/registry/component"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/util/validation"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// ReleaseInstallService installs addons and modules on a hub as a portal
// release asks: one Application per addon or module, holding KubeVela's addon
// or module component pinned to a version.
type ReleaseInstallService interface {
	// ApplyInstall pins kind (addon or crate) name to req's version, making
	// its Application where there is none. On a dry run it only says what it
	// would do, as the hub's API server and admission webhooks answer a
	// server-side dry run, and how the install had drifted from what releases
	// put there.
	ApplyInstall(ctx context.Context, kind, name string, req apisv1.ApplyInstallRequest, dryRun bool) (*apisv1.ApplyDefinitionResponse, error)
}

type releaseInstallServiceImpl struct {
	KubeClient client.Client `inject:"kubeClient"`
	// fetchVersion reads kind name at version from the hub's registry, or
	// says why it cannot; nil reads it as KubeVela's component would.
	fetchVersion func(ctx context.Context, cli client.Client, kind, registry, name, version string) error
}

// NewReleaseInstallService installs released addons and crates on this hub.
func NewReleaseInstallService() ReleaseInstallService {
	return &releaseInstallServiceImpl{}
}

// installKinds is each kind a release installs, and the registries it names one of.
var installKinds = map[string]func(client.Client) component.RegistryDataStore{
	"addon": component.NewRegistryDataStore,
	"crate": crate.NewStore,
}

// fetchInstallVersion reads kind name at version from the hub's registry the
// way KubeVela's addon or crate component does, through the same cache.
func fetchInstallVersion(ctx context.Context, cli client.Client, kind, registry, name, version string) error {
	if kind == "crate" {
		_, err := crateservice.NewService(crate.NewStore(cli)).FetchCrate(ctx, registry, name, version)
		return err
	}
	_, err := pkgaddon.GetAddonInstallPackageFromRegistry(ctx, cli, registry, name, version)
	return err
}

// installAppName is the Application a release installs kind name with.
func installAppName(kind, name string) string {
	return "portal-" + kind + "-" + name
}

func (s *releaseInstallServiceImpl) ApplyInstall(ctx context.Context, kind, name string, req apisv1.ApplyInstallRequest, dryRun bool) (*apisv1.ApplyDefinitionResponse, error) {
	registries, ok := installKinds[kind]
	if !ok || len(validation.IsDNS1123Label(name)) > 0 || req.Version == "" || req.Registry == "" {
		return nil, bcode.ErrInstallInvalid
	}
	props := map[string]interface{}{kind: name, "version": req.Version, "registry": req.Registry}
	if kind == "addon" && len(req.Properties) > 0 {
		var p map[string]interface{}
		if json.Unmarshal(req.Properties, &p) != nil {
			return nil, bcode.ErrInstallInvalid
		}
		props["properties"] = p
	}
	if err := s.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: kind}, &v1beta1.ComponentDefinition{}); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, bcode.ErrInstallUnsupported.SetMessage(fmt.Sprintf("this hub has no %s component definition; installing one needs KubeVela v1.12.0-alpha.3 or later with EnableAddonComponent or EnableCrateComponent", kind))
		}
		return nil, err
	}
	if !componentGateOn(kind) {
		gate := features.EnableAddonComponent
		if kind == "crate" {
			gate = features.EnableCrateComponent
		}
		return nil, bcode.ErrInstallUnsupported.SetMessage(fmt.Sprintf("this hub's KubeVela has the %s feature gate off, so it would not install the %s", gate, kind))
	}
	if _, err := registries(s.KubeClient).GetRegistry(ctx, req.Registry); err != nil {
		if apierrors.IsNotFound(err) {
			return nil, bcode.ErrInstallRegistryMissing
		}
		return nil, err
	}
	fetch := s.fetchVersion
	if fetch == nil {
		fetch = fetchInstallVersion
	}
	if err := fetch(ctx, s.KubeClient, kind, req.Registry, name, req.Version); err != nil {
		return nil, bcode.ErrInstallVersionUnavailable.SetMessage(bcode.ErrInstallVersionUnavailable.Message + ": " + err.Error())
	}
	raw, err := json.Marshal(props)
	if err != nil {
		return nil, err
	}
	// A dry run is the API server's: the hub's KubeVela admission webhook says
	// whether it would take the Application, with a feature gate off for one.
	// It does not read the registry, so the version is fetched above.
	var create []client.CreateOption
	var update []client.UpdateOption
	if dryRun {
		create, update = []client.CreateOption{client.DryRunAll}, []client.UpdateOption{client.DryRunAll}
	}
	appName := installAppName(kind, name)
	app := &v1beta1.Application{}
	err = s.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: appName}, app)
	switch {
	case apierrors.IsNotFound(err):
		res := &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionCreated}
		if req.Release != "" {
			if res.Drift, err = s.installedElsewhere(ctx, kind, name, appName); err != nil {
				return nil, err
			}
		}
		app = &v1beta1.Application{
			ObjectMeta: metav1.ObjectMeta{Name: appName, Namespace: types.DefaultKubeVelaNS},
			Spec: v1beta1.ApplicationSpec{
				Components: []common.ApplicationComponent{{Name: name, Type: kind, Properties: &runtime.RawExtension{Raw: raw}}},
				// The owned addon or crate Application may already be there,
				// installed some other way: the release takes it over, once
				// that drift is acknowledged on the portal.
				Policies: []v1beta1.AppPolicy{{Name: "take-over", Type: "take-over",
					Properties: &runtime.RawExtension{Raw: []byte(`{"rules":[{"selector":{"resourceTypes":["Application"]}}]}`)}}},
			},
		}
		stampInstall(app, req.Release, props)
		if err := s.KubeClient.Create(ctx, app, create...); err != nil {
			return nil, err
		}
		if !dryRun {
			klog.Infof("%s %s installed at %s", kind, name, req.Version)
		}
		return res, nil
	case err != nil:
		return nil, err
	}
	var held map[string]interface{}
	if len(app.Spec.Components) > 0 && app.Spec.Components[0].Properties != nil {
		_ = json.Unmarshal(app.Spec.Components[0].Properties.Raw, &held)
	}
	var want map[string]interface{}
	_ = json.Unmarshal(raw, &want)
	res := &apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionUnchanged, HeldRelease: app.Annotations[DefinitionReleaseAnnotation]}
	res.Differs = differingPaths(pruneZero(held), pruneZero(want), "")
	if len(res.Differs) > 0 {
		res.Result = apisv1.DefinitionChanged
		if req.Release != "" {
			switch {
			case res.HeldRelease == "":
				res.Drift = apisv1.DefinitionDriftUnreleased
			case app.Annotations[DefinitionReleaseDigestAnnotation] != specDigest(held):
				res.Drift = apisv1.DefinitionDriftChanged
			}
		}
	}
	if len(res.Differs) == 0 && (dryRun || res.HeldRelease == req.Release) {
		return res, nil
	}
	if len(app.Spec.Components) == 0 {
		app.Spec.Components = []common.ApplicationComponent{{Name: name, Type: kind}}
	}
	app.Spec.Components[0].Properties = &runtime.RawExtension{Raw: raw}
	stampInstall(app, req.Release, want)
	if err := s.KubeClient.Update(ctx, app, update...); err != nil {
		return nil, err
	}
	if !dryRun {
		klog.Infof("%s %s pinned to %s, changing %v", kind, name, req.Version, res.Differs)
	}
	return res, nil
}

// installedElsewhere is drift where kind name's own Application is on the hub
// and appName did not put it there.
func (s *releaseInstallServiceImpl) installedElsewhere(ctx context.Context, kind, name, appName string) (string, error) {
	owned := &v1beta1.Application{}
	err := s.KubeClient.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: kind + "-" + name}, owned)
	switch {
	case apierrors.IsNotFound(err):
		return "", nil
	case err != nil:
		return "", err
	}
	if owned.Labels[oam.LabelAppName] == appName && owned.Labels[oam.LabelAppNamespace] == types.DefaultKubeVelaNS {
		return "", nil
	}
	return apisv1.DefinitionDriftUnreleased, nil
}

// stampInstall marks app as release's, with a digest of the properties it pins.
func stampInstall(app *v1beta1.Application, release string, props interface{}) {
	if release == "" {
		return
	}
	if app.Annotations == nil {
		app.Annotations = map[string]string{}
	}
	var generic interface{}
	b, _ := json.Marshal(props)
	_ = json.Unmarshal(b, &generic)
	app.Annotations[DefinitionReleaseAnnotation] = release
	app.Annotations[DefinitionReleaseDigestAnnotation] = specDigest(generic)
}
