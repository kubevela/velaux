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

	wfTypesv1alpha1 "github.com/kubevela/pkg/apis/oam/v1alpha1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/oam"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	appsv1 "k8s.io/api/apps/v1"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	clientgoscheme "k8s.io/client-go/kubernetes/scheme"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// velaCore is the vela-core Deployment as its chart installs it, running image.
func velaCoreDeployment(image string, labelled bool) *appsv1.Deployment {
	d := &appsv1.Deployment{
		ObjectMeta: metav1.ObjectMeta{Name: types.KubeVelaControllerDeployment, Namespace: types.DefaultKubeVelaNS},
		Spec: appsv1.DeploymentSpec{Template: corev1.PodTemplateSpec{Spec: corev1.PodSpec{
			Containers: []corev1.Container{{Name: types.DefaultKubeVelaReleaseName, Image: image}},
		}}},
	}
	if labelled {
		d.Labels = map[string]string{oam.LabelControllerName: oam.ApplicationControllerName}
	}
	return d
}

// labelledVersion is d with its chart's version label set to v.
func labelledVersion(d *appsv1.Deployment, v string) *appsv1.Deployment {
	d.Labels["app.kubernetes.io/version"] = v
	return d
}

func capabilitiesOf(t *testing.T, objs ...client.Object) apisv1.ControllerCapabilities {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(objs...).Build()
	return controllerCapabilities(context.Background(), cli)
}

func TestControllerCapabilities(t *testing.T) {
	// has is a version's capabilities: resync interval, workflow restart,
	// workflow loops, global shared workflows.
	type has struct{ resync, restart, loops, global bool }
	none, reconciliation, all := has{}, has{true, true, false, false}, has{true, true, true, true}
	for _, tc := range []struct {
		name    string
		objs    []client.Object
		version string
		want    has
	}{
		{"1.10 has none", []client.Object{velaCoreDeployment("oamdev/vela-core:v1.10.10", true)}, "1.10.10", none},
		{"1.11 has reconciliation", []client.Object{velaCoreDeployment("oamdev/vela-core:v1.11.2", true)}, "1.11.2", reconciliation},
		{"1.12 prereleases have all", []client.Object{velaCoreDeployment("oamdev/vela-core:v1.12.0-alpha.1", true)}, "1.12.0-alpha.1", all},
		{"1.12 has all", []client.Object{velaCoreDeployment("oamdev/vela-core:v1.12.0", true)}, "1.12.0", all},
		{"a tag without a v", []client.Object{velaCoreDeployment("registry.local:5000/vela-core:1.10.6", true)}, "1.10.6", none},
		{"an unlabelled Deployment is found by name", []client.Object{velaCoreDeployment("oamdev/vela-core:v1.10.10", false)}, "1.10.10", none},
		{"a build of a branch is assumed to have all", []client.Object{velaCoreDeployment("oamdev/vela-core:main-3f2a1c", true)}, "main-3f2a1c", all},
		{"an image by digest is assumed to have all", []client.Object{velaCoreDeployment("oamdev/vela-core@sha256:abc", true)}, "", all},
		{"the chart's version label over the image tag", []client.Object{labelledVersion(velaCoreDeployment("oamdev/vela-core:main-3f2a1c", true), "1.10.10")}, "1.10.10", none},
		{"no controller found is assumed to have all", nil, "", all},
		{"a development chart's 0.1.0 is assumed to have all", []client.Object{labelledVersion(velaCoreDeployment("vela-core-test:3f2a1c", true), "0.1.0")}, "0.1.0", all},
		{"the published version over a development chart's label", []client.Object{labelledVersion(velaCoreDeployment("vela-core-test:3f2a1c", true), "0.1.0"), featureGates("v1.10.10")}, "1.10.10", none},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := capabilitiesOf(t, tc.objs...)
			assert.Equal(t, tc.version, got.VelaCoreVersion)
			assert.Equal(t, tc.want, has{got.ReconcileInterval, got.WorkflowRestart, got.WorkflowLoops, got.GlobalSharedWorkflows})
		})
	}
}

func TestReconciliationNeedsTheController(t *testing.T) {
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(clientgoscheme.Scheme).WithObjects(velaCoreDeployment("oamdev/vela-core:v1.10.10", true)).Build()
	svc := &applicationServiceImpl{KubeClient: cli}

	needsNewer := func(err error) {
		t.Helper()
		var b *bcode.Bcode
		require.True(t, errors.As(err, &b), "a bcode: %v", err)
		assert.Equal(t, bcode.ErrNeedsNewerKubeVela.BusinessCode, b.BusinessCode)
		assert.Equal(t, int32(400), b.HTTPCode)
		assert.Contains(t, b.Message, "v1.11.0", "the error names the version needed")
		assert.Contains(t, b.Message, "runs 1.10.10", "and the version running")
	}
	needsNewer(svc.SetReconcileInterval(ctx, nil, "dev", "5m"))
	needsNewer(svc.RestartWorkflow(ctx, nil, "dev", ""))
}

func TestWithNoClusterToAskEveryCapabilityIsAssumed(t *testing.T) {
	caps := controllerCapabilities(context.Background(), nil)
	assert.Equal(t, apisv1.ControllerCapabilities{ReconcileInterval: true, WorkflowRestart: true, WorkflowLoops: true, GlobalSharedWorkflows: true}, caps)
}

// needsNewerKubeVela asserts err refuses for the controller's version, naming
// the version needed.
func needsNewerKubeVela(t *testing.T, err error, since string) {
	t.Helper()
	var b *bcode.Bcode
	require.True(t, errors.As(err, &b), "a bcode: %v", err)
	assert.Equal(t, bcode.ErrNeedsNewerKubeVela.BusinessCode, b.BusinessCode)
	assert.Contains(t, b.Message, since)
}

func TestWorkflowsNeedTheControllerForLoopsAndGlobalSharedWorkflows(t *testing.T) {
	ctx := context.Background()
	loop := apisv1.WorkflowStep{WorkflowStepBase: apisv1.WorkflowStepBase{Name: "each", Type: "apply-component"}, ForEach: &wfTypesv1alpha1.ForEach{}}
	plain := apisv1.WorkflowStep{WorkflowStepBase: apisv1.WorkflowStepBase{Name: "once", Type: "apply-component"}}
	app := &model.Application{Name: "storefront", Project: "shop"}

	t.Run("1.11 refuses them", func(t *testing.T) {
		s, w, cli := sharedWorkflowFixture(t)
		require.NoError(t, cli.Create(ctx, velaCoreDeployment("oamdev/vela-core:v1.11.2", true)))

		_, err := s.CreateSharedWorkflow(ctx, "shop", "global", apisv1.SharedWorkflowRequest{Name: "everyone"})
		needsNewerKubeVela(t, err, "v1.12.0")
		_, err = s.CreateSharedWorkflow(ctx, "shop", "project", apisv1.SharedWorkflowRequest{Name: "looping", Steps: []apisv1.WorkflowStep{loop}})
		needsNewerKubeVela(t, err, "v1.12.0")
		_, err = s.UpdateSharedWorkflow(ctx, "shop", "project", "release", apisv1.SharedWorkflowRequest{Name: "release", Steps: []apisv1.WorkflowStep{loop}})
		needsNewerKubeVela(t, err, "v1.12.0")
		_, err = s.CreateSharedWorkflow(ctx, "shop", "project", apisv1.SharedWorkflowRequest{Name: "once", Steps: []apisv1.WorkflowStep{plain}})
		assert.NoError(t, err, "a project's shared workflow without a loop")

		_, err = w.CreateOrUpdateWorkflow(ctx, app, apisv1.CreateWorkflowRequest{Name: "storefront-dev", EnvName: "dev", Ref: "standard"})
		needsNewerKubeVela(t, err, "v1.12.0")
		_, err = w.CreateOrUpdateWorkflow(ctx, app, apisv1.CreateWorkflowRequest{Name: "storefront-dev", EnvName: "dev", Steps: []apisv1.WorkflowStep{loop}})
		needsNewerKubeVela(t, err, "v1.12.0")
		_, err = w.CreateOrUpdateWorkflow(ctx, app, apisv1.CreateWorkflowRequest{Name: "storefront-production", EnvName: "production", Ref: "release"})
		assert.NoError(t, err, "a ref to the project's own shared workflow")
	})

	t.Run("1.12 takes them", func(t *testing.T) {
		s, w, cli := sharedWorkflowFixture(t)
		require.NoError(t, cli.Create(ctx, velaCoreDeployment("oamdev/vela-core:v1.12.0-alpha.1", true)))

		_, err := s.CreateSharedWorkflow(ctx, "shop", "global", apisv1.SharedWorkflowRequest{Name: "everyone", Steps: []apisv1.WorkflowStep{loop}})
		assert.NoError(t, err)
		_, err = w.CreateOrUpdateWorkflow(ctx, app, apisv1.CreateWorkflowRequest{Name: "storefront-dev", EnvName: "dev", Ref: "standard"})
		assert.NoError(t, err)
		_, err = w.CreateOrUpdateWorkflow(ctx, app, apisv1.CreateWorkflowRequest{Name: "storefront-loop", EnvName: "dev", Steps: []apisv1.WorkflowStep{loop}})
		assert.NoError(t, err)
	})
}
