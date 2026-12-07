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
	"testing"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	k8stypes "k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestADefinitionSpecIsAppliedAsAWhole(t *testing.T) {
	ctx := context.Background()
	held := &v1beta1.TraitDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "scaler", Namespace: "vela-system", Labels: map[string]string{"team": "platform"}},
		Spec:       v1beta1.TraitDefinitionSpec{AppliesToWorkloads: []string{"deployments.apps"}, PodDisruptive: true},
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithRESTMapper(meta.NewDefaultRESTMapper(nil)).WithObjects(held).Build()
	svc := &definitionServiceImpl{KubeClient: cli}
	spec := func(s string) json.RawMessage { return json.RawMessage(s) }
	get := func() *v1beta1.TraitDefinition {
		got := &v1beta1.TraitDefinition{}
		require.NoError(t, cli.Get(ctx, k8stypes.NamespacedName{Namespace: "vela-system", Name: "scaler"}, got))
		return got
	}

	res, err := svc.ApplyDefinition(ctx, "scaler", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: spec(`{"appliesToWorkloads":["deployments.apps"],"podDisruptive":true}`)}, false)
	require.NoError(t, err)
	assert.Equal(t, apisv1.ApplyDefinitionResponse{Result: apisv1.DefinitionUnchanged}, *res)

	newer := spec(`{"appliesToWorkloads":["deployments.apps","statefulsets.apps"],"podDisruptive":true}`)
	res, err = svc.ApplyDefinition(ctx, "scaler", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: newer}, true)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionChanged, res.Result)
	assert.Equal(t, []string{"appliesToWorkloads"}, res.Differs)
	assert.Len(t, get().Spec.AppliesToWorkloads, 1, "a dry run writes nothing")

	res, err = svc.ApplyDefinition(ctx, "scaler", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: spec(`{"appliesToWorkloads":["deployments.apps"]}`)}, false)
	require.NoError(t, err)
	assert.Equal(t, []string{"podDisruptive"}, res.Differs, "a field the new spec leaves out goes")
	got := get()
	assert.False(t, got.Spec.PodDisruptive)
	assert.Equal(t, "platform", got.Labels["team"], "the hub's own labels stay")

	res, err = svc.ApplyDefinition(ctx, "ingress", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: newer}, false)
	require.NoError(t, err)
	assert.Equal(t, apisv1.DefinitionCreated, res.Result)
	created := &v1beta1.TraitDefinition{}
	require.NoError(t, cli.Get(ctx, k8stypes.NamespacedName{Namespace: "vela-system", Name: "ingress"}, created))
	assert.Len(t, created.Spec.AppliesToWorkloads, 2)

	_, err = svc.ApplyDefinition(ctx, "scaler", apisv1.ApplyDefinitionRequest{Type: "widget", Spec: newer}, false)
	assert.Equal(t, bcode.ErrDefinitionTypeNotSupport, err)
	_, err = svc.ApplyDefinition(ctx, "scaler", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: spec(`[1]`)}, false)
	assert.Equal(t, bcode.ErrDefinitionSpecInvalid, err)
}

func TestAReleaseStampsWhatItAppliesSoDriftShows(t *testing.T) {
	ctx := context.Background()
	held := &v1beta1.TraitDefinition{
		ObjectMeta: metav1.ObjectMeta{Name: "scaler", Namespace: "vela-system"},
		Spec:       v1beta1.TraitDefinitionSpec{AppliesToWorkloads: []string{"deployments.apps"}},
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithRESTMapper(meta.NewDefaultRESTMapper(nil)).WithObjects(held).Build()
	svc := &definitionServiceImpl{KubeClient: cli}
	get := func() *v1beta1.TraitDefinition {
		got := &v1beta1.TraitDefinition{}
		require.NoError(t, cli.Get(ctx, k8stypes.NamespacedName{Namespace: "vela-system", Name: "scaler"}, got))
		return got
	}
	newer := json.RawMessage(`{"appliesToWorkloads":["deployments.apps","statefulsets.apps"]}`)
	apply := func(release string, dryRun bool) *apisv1.ApplyDefinitionResponse {
		res, err := svc.ApplyDefinition(ctx, "scaler", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: newer, Release: release}, dryRun)
		require.NoError(t, err)
		return res
	}

	res := apply("r1", true)
	assert.Equal(t, apisv1.DefinitionDriftUnreleased, res.Drift, "a definition no release put there is drift")
	assert.Empty(t, get().Annotations, "a dry run stamps nothing")

	res = apply("r1", false)
	assert.Equal(t, apisv1.DefinitionChanged, res.Result)
	assert.Equal(t, "r1", get().Annotations[DefinitionReleaseAnnotation])

	res = apply("r2", true)
	assert.Empty(t, res.Drift, "what the last release put there is no drift")
	assert.Equal(t, "r1", res.HeldRelease)
	assert.Equal(t, apisv1.DefinitionUnchanged, res.Result)

	edited := get()
	edited.Spec.PodDisruptive = true
	require.NoError(t, cli.Update(ctx, edited))
	res = apply("r2", true)
	assert.Equal(t, apisv1.DefinitionDriftChanged, res.Drift, "a hand edit since the last release is drift")
	assert.Equal(t, "r1", res.HeldRelease)

	res = apply("r2", false)
	assert.Equal(t, []string{"podDisruptive"}, res.Differs)
	assert.Empty(t, apply("r3", true).Drift, "the release that overwrote the edit is no drift")

	res, err := svc.ApplyDefinition(ctx, "ingress", apisv1.ApplyDefinitionRequest{Type: "trait", Spec: newer, Release: "r1"}, true)
	require.NoError(t, err)
	assert.Empty(t, res.Drift, "a hub without the definition has nothing to drift")
}
