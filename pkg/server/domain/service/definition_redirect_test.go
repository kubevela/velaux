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
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	velatypes "github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/crate/naming"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// replacing marks a definition as KubeVela does when it declares replaces.
func replacing(obj client.Object, old ...string) client.Object {
	labels, annotations := obj.GetLabels(), obj.GetAnnotations()
	if labels == nil {
		labels = map[string]string{}
	}
	if annotations == nil {
		annotations = map[string]string{}
	}
	for _, o := range old {
		labels[naming.ReplacesLabel(o)] = "true"
	}
	annotations[velatypes.AnnoDefinitionReplaces] = strings.Join(old, ",")
	obj.SetLabels(labels)
	obj.SetAnnotations(annotations)
	return obj
}

// redirectFixture: in vela-system, webservice-v2 replaces webservice, worker
// exists and worker-v2 replaces it too, and two traits both replace
// old-scaler; the shop project's own shop-web replaces web; the kit crate's
// v2alpha1 web replaces its v1alpha1 web.
func redirectFixture(t *testing.T) *definitionServiceImpl {
	t.Helper()
	ctx := context.Background()
	component := func(namespace, name string) *v1beta1.ComponentDefinition {
		return &v1beta1.ComponentDefinition{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: namespace},
			Spec:       v1beta1.ComponentDefinitionSpec{Workload: common.WorkloadTypeDescriptor{Definition: common.WorkloadGVK{APIVersion: "apps/v1", Kind: "Deployment"}}},
		}
	}
	trait := func(name string) *v1beta1.TraitDefinition {
		return &v1beta1.TraitDefinition{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "vela-system"}}
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(
		replacing(component("vela-system", "webservice-v2"), "webservice"),
		component("vela-system", "worker"),
		replacing(component("vela-system", "worker-v2"), "worker"),
		replacing(trait("scaler-a"), "old-scaler"),
		replacing(trait("scaler-b"), "old-scaler"),
		replacing(component("shop", "shop-web"), "web"),
		replacing(component("vela-system", naming.DefinitionName("kit", "v2alpha1", "web")), "kit/v1alpha1/web"),
	).Build()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	require.NoError(t, store.Add(ctx, &model.Project{Name: "shop"}))
	return &definitionServiceImpl{Store: store, KubeClient: cli, ServerKubeClient: cli}
}

func TestDetailDefinitionFollowsARedirect(t *testing.T) {
	d := redirectFixture(t)
	ctx := context.Background()

	t.Run("a type no definition is named for is the one definition replacing it", func(t *testing.T) {
		got, err := d.DetailDefinition(ctx, "webservice", "component")
		require.NoError(t, err)
		assert.Equal(t, "webservice-v2", got.Name)
		assert.Equal(t, "webservice", got.RedirectedFrom)
	})

	t.Run("a definition of the exact name wins over one replacing it", func(t *testing.T) {
		got, err := d.DetailDefinition(ctx, "worker", "component")
		require.NoError(t, err)
		assert.Equal(t, "worker", got.Name)
		assert.Empty(t, got.RedirectedFrom)
	})

	t.Run("a type two definitions replace is refused, naming both", func(t *testing.T) {
		_, err := d.DetailDefinition(ctx, "old-scaler", "trait")
		var b *bcode.Bcode
		require.ErrorAs(t, err, &b)
		assert.Equal(t, bcode.ErrDefinitionRedirectRefused.BusinessCode, b.BusinessCode)
		assert.Contains(t, b.Message, "scaler-a, scaler-b")
	})

	t.Run("a type nothing replaces is still not found", func(t *testing.T) {
		_, err := d.DetailDefinition(ctx, "nothing", "component")
		assert.Equal(t, bcode.ErrDefinitionNotFound, err)
	})

	t.Run("a project's own definition replacing a type is found for the project", func(t *testing.T) {
		got, err := d.DetailDefinition(WithDefinitionScope(ctx, DefinitionScope{Project: "shop"}), "web", "component")
		require.NoError(t, err)
		assert.Equal(t, "shop-web", got.Name)
		assert.Equal(t, "shop", got.Namespace)
		assert.Equal(t, "web", got.RedirectedFrom)
	})

	t.Run("a project's definition never redirects outside the project", func(t *testing.T) {
		_, err := d.DetailDefinition(ctx, "web", "component")
		assert.Equal(t, bcode.ErrDefinitionNotFound, err)
	})

	t.Run("a crate reference is its definition object", func(t *testing.T) {
		got, err := d.DetailDefinition(ctx, "kit/v2alpha1/web", "component")
		require.NoError(t, err)
		assert.Equal(t, "kit-v2alpha1-web", got.Name)
		assert.Empty(t, got.RedirectedFrom)
	})

	t.Run("a crate reference no definition is installed for is the one replacing it", func(t *testing.T) {
		got, err := d.DetailDefinition(ctx, "kit/v1alpha1/web", "component")
		require.NoError(t, err)
		assert.Equal(t, "kit-v2alpha1-web", got.Name)
		assert.Equal(t, "kit/v1alpha1/web", got.RedirectedFrom)
	})

	t.Run("an object name is not the crate reference a claim names", func(t *testing.T) {
		_, err := d.DetailDefinition(ctx, "kit-v1alpha1-web", "component")
		assert.Equal(t, bcode.ErrDefinitionNotFound, err)
	})
}

// A definition lists what it replaces as its annotation names it, and nothing
// where its labels disagree, as KubeVela then redirects nothing to it.
func TestDefinitionBaseCarriesReplaces(t *testing.T) {
	def := func(obj client.Object) unstructured.Unstructured {
		raw, err := runtime.DefaultUnstructuredConverter.ToUnstructured(obj)
		require.NoError(t, err)
		return unstructured.Unstructured{Object: raw}
	}
	trait := &v1beta1.TraitDefinition{ObjectMeta: metav1.ObjectMeta{Name: "scaler", Namespace: "vela-system"}}

	got, err := convertDefinitionBase(def(replacing(trait.DeepCopy(), "old-scaler", "scaler-v1")), kindTraitDefinition)
	require.NoError(t, err)
	assert.Equal(t, []string{"old-scaler", "scaler-v1"}, got.Replaces)

	got, err = convertDefinitionBase(def(trait.DeepCopy()), kindTraitDefinition)
	require.NoError(t, err)
	assert.Empty(t, got.Replaces)

	unlabelled := trait.DeepCopy()
	unlabelled.SetAnnotations(map[string]string{velatypes.AnnoDefinitionReplaces: "old-scaler"})
	got, err = convertDefinitionBase(def(unlabelled), kindTraitDefinition)
	require.NoError(t, err)
	assert.Empty(t, got.Replaces)
}
