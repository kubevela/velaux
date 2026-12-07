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
	"testing"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/pkg/crate"
	"github.com/oam-dev/kubevela/pkg/features"
	"github.com/oam-dev/kubevela/pkg/oam"
	"github.com/oam-dev/kubevela/pkg/registry/component"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	featuregatetesting "k8s.io/component-base/featuregate/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func installHub(t *testing.T, objs ...client.Object) (*releaseInstallServiceImpl, client.Client) {
	t.Helper()
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableAddonComponent, true)
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableCrateComponent, true)
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(objs...).Build()
	return &releaseInstallServiceImpl{KubeClient: cli, fetchVersion: servesEveryVersion}, cli
}

// servesEveryVersion stands in for a registry that holds whatever is asked of it.
func servesEveryVersion(context.Context, client.Client, string, string, string, string) error {
	return nil
}

func componentDef(name string) *v1beta1.ComponentDefinition {
	return &v1beta1.ComponentDefinition{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "vela-system"}}
}

func install(version string, release string) apisv1.ApplyInstallRequest {
	return apisv1.ApplyInstallRequest{Version: version, Registry: "acme", Properties: json.RawMessage(`{"replicas":2}`), Release: release}
}

func installed(t *testing.T, cli client.Client, name string) *v1beta1.Application {
	t.Helper()
	app := &v1beta1.Application{}
	require.NoError(t, cli.Get(context.Background(), client.ObjectKey{Namespace: "vela-system", Name: name}, app))
	return app
}

func TestAHubInstallsAReleasedAddonAsAnApplication(t *testing.T) {
	ctx := context.Background()
	svc, cli := installHub(t)

	_, err := svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r1"), true)
	assertUnsupported(t, err, "addon")

	require.NoError(t, cli.Create(ctx, componentDef("addon")))
	_, err = svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r1"), true)
	assert.Equal(t, bcode.ErrInstallRegistryMissing, err, "the registry is the hub's own, by name")

	require.NoError(t, cli.Create(ctx, componentDef("crate")))
	require.NoError(t, component.NewRegistryDataStore(cli).AddRegistry(ctx, component.Registry{Name: "acme", Helm: &component.HelmSource{URL: "oci://ghcr.io/acme"}}))
	elsewhere := install("1.5.0", "r1")
	elsewhere.Registry = "nowhere"
	_, err = svc.ApplyInstall(ctx, "crate", "foo", elsewhere, true)
	assert.Equal(t, bcode.ErrInstallRegistryMissing, err, "a crate's registry is one the hub has")
	_, err = svc.ApplyInstall(ctx, "crate", "foo", install("1.5.0", "r1"), true)
	assert.NoError(t, err, "a crate is read from an addon registry when no crate registry has the name, as KubeVela reads it")

	res, err := svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r1"), true)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionCreated, res.Result)
	assert.Empty(t, res.Drift)
	err = cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: "portal-addon-foo"}, &v1beta1.Application{})
	assert.Error(t, err, "a dry run writes nothing")

	res, err = svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r1"), false)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionCreated, res.Result)
	app := installed(t, cli, "portal-addon-foo")
	require.Len(t, app.Spec.Components, 1)
	c := app.Spec.Components[0]
	assert.Equal(t, "foo", c.Name)
	assert.Equal(t, "addon", c.Type)
	assert.JSONEq(t, `{"addon":"foo","version":"1.5.0","registry":"acme","properties":{"replicas":2}}`, string(c.Properties.Raw))
	require.Len(t, app.Spec.Policies, 1)
	assert.Equal(t, "take-over", app.Spec.Policies[0].Type, "it takes over an install made some other way, once that drift is acknowledged")
	assert.Equal(t, "r1", app.Annotations[DefinitionReleaseAnnotation])

	res, err = svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r2"), true)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionUnchanged, res.Result)
	assert.Equal(t, "r1", res.HeldRelease)

	app.Spec.Components[0].Properties = &runtime.RawExtension{Raw: []byte(`{"addon":"foo","version":"1.4.0","registry":"acme","properties":{"replicas":2}}`)}
	require.NoError(t, cli.Update(ctx, app))
	res, err = svc.ApplyInstall(ctx, "addon", "foo", install("1.6.0", "r2"), true)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionChanged, res.Result)
	assert.Equal(t, []string{"version"}, res.Differs)
	assert.Equal(t, apisv1.DefinitionDriftChanged, res.Drift, "pinned by hand since r1")

	res, err = svc.ApplyInstall(ctx, "addon", "foo", install("1.6.0", "r2"), false)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionChanged, res.Result)
	app = installed(t, cli, "portal-addon-foo")
	assert.Contains(t, string(app.Spec.Components[0].Properties.Raw), `"version":"1.6.0"`)
	assert.Equal(t, "r2", app.Annotations[DefinitionReleaseAnnotation])
}

// assertUnsupported checks err refuses an install of kind for want of its component definition.
func assertUnsupported(t *testing.T, err error, kind string) {
	t.Helper()
	var bc *bcode.Bcode
	require.ErrorAs(t, err, &bc)
	assert.Equal(t, bcode.ErrInstallUnsupported.BusinessCode, bc.BusinessCode)
	assert.Contains(t, bc.Message, "this hub has no "+kind+" component definition")
}

func TestACrateInstallNeedsTheCrateComponent(t *testing.T) {
	ctx := context.Background()
	// A KubeVela v1.12.0-alpha.2 hub calls a crate a module.
	svc, _ := installHub(t, componentDef("module"))
	_, err := svc.ApplyInstall(ctx, "crate", "foo", install("1.5.0", "r1"), true)
	assertUnsupported(t, err, "crate")
	_, err = svc.ApplyInstall(ctx, "module", "foo", install("1.5.0", "r1"), true)
	assert.Equal(t, bcode.ErrInstallInvalid, err, "module is not a kind")
}

func TestAnInstallNeedsItsComponentGateOn(t *testing.T) {
	ctx := context.Background()
	svc, _ := installHub(t, componentDef("crate"), componentDef("addon"))
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableCrateComponent, false)
	_, err := svc.ApplyInstall(ctx, "crate", "foo", install("1.5.0", "r1"), true)
	var bc *bcode.Bcode
	require.ErrorAs(t, err, &bc)
	assert.Equal(t, bcode.ErrInstallUnsupported.BusinessCode, bc.BusinessCode)
	assert.Contains(t, bc.Message, "EnableCrateComponent", "KubeVela ships the crate component with its gate off")
	_, err = svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r1"), true)
	assert.Equal(t, bcode.ErrInstallRegistryMissing, err, "the addon gate is its own")
}

func TestAnInstallMadeOutsideReleasesIsDrift(t *testing.T) {
	ctx := context.Background()
	byHand := &v1beta1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "crate-bar", Namespace: "vela-system"},
		Spec:       v1beta1.ApplicationSpec{Components: []common.ApplicationComponent{{Name: "bar", Type: "k8s-objects"}}},
	}
	svc, cli := installHub(t, componentDef("crate"), byHand)
	require.NoError(t, crate.NewStore(cli).AddRegistry(ctx, component.Registry{Name: "acme", Helm: &component.HelmSource{URL: "oci://ghcr.io/acme"}}))

	res, err := svc.ApplyInstall(ctx, "crate", "bar", install("2.0.0", "r1"), true)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionCreated, res.Result)
	assert.Equal(t, apisv1.DefinitionDriftUnreleased, res.Drift, "installed by hand, with vela crate install")

	byHand.Labels = map[string]string{oam.LabelAppName: "portal-crate-bar", oam.LabelAppNamespace: "vela-system"}
	require.NoError(t, cli.Update(ctx, byHand))
	res, err = svc.ApplyInstall(ctx, "crate", "bar", install("2.0.0", "r1"), true)
	require.NoError(t, err)
	assert.Empty(t, res.Drift, "the release's own Application put it there")

	_, err = svc.ApplyInstall(ctx, "chart", "bar", install("2.0.0", "r1"), true)
	assert.Equal(t, bcode.ErrInstallInvalid, err)
	_, err = svc.ApplyInstall(ctx, "crate", "bar", apisv1.ApplyInstallRequest{Registry: "acme"}, true)
	assert.Equal(t, bcode.ErrInstallInvalid, err, "a version is required")
}

func TestADryRunInstallIsCheckedByTheHubsWebhook(t *testing.T) {
	ctx := context.Background()
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableAddonComponent, true)
	var dryRuns []string
	refuse := func(obj client.Object, dryRun bool) error {
		if _, ok := obj.(*v1beta1.Application); !ok {
			return nil
		}
		if dryRun {
			dryRuns = append(dryRuns, obj.GetName())
		}
		return errors.New("admission webhook denied the request: addon-as-component is disabled")
	}
	isDryRun := func(opts []string) bool { return len(opts) == 1 && opts[0] == metav1.DryRunAll }
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(componentDef("addon")).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			o := &client.CreateOptions{}
			o.ApplyOptions(opts)
			if err := refuse(obj, isDryRun(o.DryRun)); err != nil {
				return err
			}
			return c.Create(ctx, obj, opts...)
		},
		Update: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.UpdateOption) error {
			o := &client.UpdateOptions{}
			o.ApplyOptions(opts)
			if err := refuse(obj, isDryRun(o.DryRun)); err != nil {
				return err
			}
			return c.Update(ctx, obj, opts...)
		},
	}).Build()
	require.NoError(t, component.NewRegistryDataStore(cli).AddRegistry(ctx, component.Registry{Name: "acme", Helm: &component.HelmSource{URL: "oci://ghcr.io/acme"}}))
	svc := &releaseInstallServiceImpl{KubeClient: cli, fetchVersion: servesEveryVersion}

	_, err := svc.ApplyInstall(ctx, "addon", "foo", install("1.5.0", "r1"), true)
	assert.ErrorContains(t, err, "addon-as-component is disabled", "what the hub's KubeVela would refuse, staging says")
	assert.Equal(t, []string{"portal-addon-foo"}, dryRuns, "asked as a server-side dry run")
}

func TestAnInstallOfAVersionTheRegistryDoesNotHoldIsRefused(t *testing.T) {
	ctx := context.Background()
	svc, cli := installHub(t, componentDef("addon"), componentDef("crate"))
	require.NoError(t, component.NewRegistryDataStore(cli).AddRegistry(ctx, component.Registry{Name: "acme", Helm: &component.HelmSource{URL: "oci://ghcr.io/acme"}}))
	var asked []string
	svc.fetchVersion = func(_ context.Context, _ client.Client, kind, registry, name, version string) error {
		asked = append(asked, kind+" "+registry+" "+name+" "+version)
		return errors.New(`tag "${VERSION:-0.1.1}" not found`)
	}

	for _, dryRun := range []bool{true, false} {
		_, err := svc.ApplyInstall(ctx, "addon", "foo", install("${VERSION:-0.1.1}", "r1"), dryRun)
		var b *bcode.Bcode
		require.ErrorAs(t, err, &b, "dry run %v", dryRun)
		assert.Equal(t, bcode.ErrInstallVersionUnavailable.BusinessCode, b.BusinessCode)
		assert.Contains(t, b.Message, `tag "${VERSION:-0.1.1}" not found`, "the registry's own reason is kept")
	}
	assert.Equal(t, []string{"addon acme foo ${VERSION:-0.1.1}", "addon acme foo ${VERSION:-0.1.1}"}, asked)
	err := cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: "portal-addon-foo"}, &v1beta1.Application{})
	assert.Error(t, err, "nothing is installed")
}
