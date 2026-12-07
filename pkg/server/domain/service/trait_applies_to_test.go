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
	"sort"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	apimeta "k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	featuregatetesting "k8s.io/component-base/featuregate/testing"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/features"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"
)

// TestTraitsOfferedAsAdmissionAppliesThem checks the trait picker against the
// rules KubeVela's Application webhook enforces for appliesToWorkloads.
func TestTraitsOfferedAsAdmissionAppliesThem(t *testing.T) {
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableDefinitionInheritance, true)
	meta := func(name string) metav1.ObjectMeta {
		return metav1.ObjectMeta{Name: name, Namespace: types.DefaultKubeVelaNS}
	}
	component := func(name string, spec v1beta1.ComponentDefinitionSpec) client.Object {
		return &v1beta1.ComponentDefinition{ObjectMeta: meta(name), Spec: spec}
	}
	trait := func(name string, spec v1beta1.TraitDefinitionSpec) client.Object {
		return &v1beta1.TraitDefinition{ObjectMeta: meta(name), Spec: spec}
	}
	appliesTo := func(rules ...string) v1beta1.TraitDefinitionSpec {
		return v1beta1.TraitDefinitionSpec{AppliesToWorkloads: rules}
	}
	// Only a CUE definition can be extended.
	cue := func(template string) *common.Schematic {
		return &common.Schematic{CUE: &common.CUE{Template: template}}
	}
	workload := func(typ string) v1beta1.ComponentDefinitionSpec {
		return v1beta1.ComponentDefinitionSpec{Workload: common.WorkloadTypeDescriptor{Type: typ}}
	}
	// Serves Jobs, not CronTabs: a kind the cluster does not serve has no workload.
	mapper := apimeta.NewDefaultRESTMapper(nil)
	mapper.Add(schema.GroupVersionKind{Group: "batch", Version: "v1", Kind: "Job"}, apimeta.RESTScopeNamespace)
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithRESTMapper(mapper).WithObjects(
		component("webservice", v1beta1.ComponentDefinitionSpec{
			Workload:  common.WorkloadTypeDescriptor{Type: "deployments.apps"},
			Schematic: cue("output: {apiVersion: \"apps/v1\", kind: \"Deployment\"}\nparameter: {}"),
		}),
		component("worker", workload("statefulsets.apps")),
		component("cronjob", workload("cronjobs.batch")),
		component("k8s-objects", workload(types.AutoDetectWorkloadDefinition)),
		component("by-kind", v1beta1.ComponentDefinitionSpec{Workload: common.WorkloadTypeDescriptor{
			Definition: common.WorkloadGVK{APIVersion: "batch/v1", Kind: "Job"},
		}}),
		component("unserved", v1beta1.ComponentDefinitionSpec{Workload: common.WorkloadTypeDescriptor{
			Definition: common.WorkloadGVK{APIVersion: "stable.example.com/v1", Kind: "CronTab"},
		}}),
		component("team-web", v1beta1.ComponentDefinitionSpec{Extends: "webservice"}),
		trait("anything", appliesTo()),
		trait("star", appliesTo("*")),
		trait("apps-group", appliesTo("*.apps")),
		trait("deployments", v1beta1.TraitDefinitionSpec{
			AppliesToWorkloads: []string{"deployments.apps"},
			Schematic:          cue("patch: {}\nparameter: {}"),
		}),
		trait("deployments-v1", appliesTo("deployments.apps/v1")),
		trait("jobs", appliesTo("jobs.batch")),
		trait("team-scaler", v1beta1.TraitDefinitionSpec{Extends: "deployments"}),
	).Build()
	d := &definitionServiceImpl{KubeClient: cli, ServerKubeClient: cli}

	offered := func(componentType string) []string {
		defs, err := d.ListDefinitions(context.Background(), DefinitionQueryOption{Type: "trait", ComponentType: componentType})
		require.NoError(t, err)
		var names []string
		for _, def := range defs {
			names = append(names, def.Name)
		}
		sort.Strings(names)
		return names
	}
	all := []string{"anything", "apps-group", "deployments", "deployments-v1", "jobs", "star", "team-scaler"}

	cases := []struct {
		componentType string
		want          []string
	}{
		{"webservice", []string{"anything", "apps-group", "deployments", "deployments-v1", "star", "team-scaler"}},
		{"worker", []string{"anything", "apps-group", "star"}},
		{"cronjob", []string{"anything", "star"}},
		{"by-kind", []string{"anything", "jobs", "star"}},
		{"team-web", []string{"anything", "apps-group", "deployments", "deployments-v1", "star", "team-scaler"}},
		{"k8s-objects", all},
		{"unserved", all},
		{"not-installed", all},
		{"", all}, // no component named: every trait
	}
	for _, c := range cases {
		name := c.componentType
		if name == "" {
			name = "no component type"
		}
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, offered(c.componentType))
		})
	}
}

func TestAppliesToRuleMatches(t *testing.T) {
	cases := []struct {
		rule, workload string
		want           bool
	}{
		{"*", "deployments.apps", true},
		{"*.apps", "deployments.apps", true},
		{"*.apps", "jobs.batch", false},
		{"deployments.apps", "deployments.apps", true},
		{"deployments.apps/v1", "deployments.apps", true},
		{"deployments.apps", "statefulsets.apps", false},
	}
	for _, c := range cases {
		assert.Equal(t, c.want, appliesToRuleMatches(c.rule, c.workload), "%s against %s", c.rule, c.workload)
	}
}
