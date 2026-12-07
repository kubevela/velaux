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
	"k8s.io/apimachinery/pkg/labels"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/oam"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"
)

// TestCrateDefinitionsBelongToTheAddonThatInstalledTheCrate checks that a
// definition owned by a crate's Application is read as its addon's, when an
// addon's Application installed that crate.
func TestCrateDefinitionsBelongToTheAddonThatInstalledTheCrate(t *testing.T) {
	crateApp := func(name string, installedBy string) *v1beta1.Application {
		app := &v1beta1.Application{ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: types.DefaultKubeVelaNS}}
		if installedBy != "" {
			app.Labels = map[string]string{oam.LabelAppName: installedBy, oam.LabelAppNamespace: types.DefaultKubeVelaNS}
		}
		return app
	}
	step := func(name, owner string) *unstructured.Unstructured {
		def := &unstructured.Unstructured{}
		def.SetAPIVersion("core.oam.dev/v1beta1")
		def.SetKind("WorkflowStepDefinition")
		def.SetName(name)
		def.SetNamespace(types.DefaultKubeVelaNS)
		// KubeVela owns an addon's definitions by reference, and a crate's only
		// by the labels its Application stamps.
		if strings.HasPrefix(owner, crateAppPrefix) {
			def.SetLabels(map[string]string{oam.LabelAppName: owner, oam.LabelAppNamespace: types.DefaultKubeVelaNS})
		} else {
			def.SetOwnerReferences([]metav1.OwnerReference{{APIVersion: "core.oam.dev/v1beta1", Kind: "Application", Name: owner, UID: "u"}})
		}
		return def
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(
		crateApp("crate-datadog", "addon-datadog-operator"),
		crateApp("crate-by-hand", ""),
		crateApp("crate-elsewhere", "team-app"),
		step("datadog-v1alpha1-mute", "crate-datadog"),
		step("by-hand-v1-run", "crate-by-hand"),
		step("elsewhere-v1-run", "crate-elsewhere"),
		step("notify-flux", "addon-fluxcd"),
	).Build()
	d := &definitionServiceImpl{KubeClient: cli, ServerKubeClient: cli}

	owners := func(ops DefinitionQueryOption) map[string]string {
		list := &unstructured.UnstructuredList{}
		list.SetAPIVersion("core.oam.dev/v1beta1")
		list.SetKind("WorkflowStepDefinition")
		defs, err := d.listIn(context.Background(), cli, list, kindWorkflowStepDefinition, types.DefaultKubeVelaNS, labels.Everything(), ops)
		require.NoError(t, err)
		got := map[string]string{}
		for _, def := range defs {
			got[def.Name] = def.OwnerAddon
		}
		return got
	}

	assert.Equal(t, map[string]string{
		"datadog-v1alpha1-mute": "datadog-operator",
		"by-hand-v1-run":        "",
		"elsewhere-v1-run":      "",
		"notify-flux":           "fluxcd",
	}, owners(DefinitionQueryOption{QueryAll: true}), "a crate an addon installed is that addon's; one installed otherwise is no addon's")

	assert.Equal(t, map[string]string{"datadog-v1alpha1-mute": "datadog-operator"},
		owners(DefinitionQueryOption{QueryAll: true, OwnerAddon: "datadog-operator"}), "asking for an addon's definitions finds its crates'")
	assert.Equal(t, map[string]string{"notify-flux": "fluxcd"},
		owners(DefinitionQueryOption{QueryAll: true, OwnerAddon: "fluxcd"}), "and still its own")
}
