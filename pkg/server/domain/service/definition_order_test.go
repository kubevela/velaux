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
	"testing"

	"github.com/oam-dev/kubevela/pkg/features"
	"github.com/stretchr/testify/assert"
	utilfeature "k8s.io/apiserver/pkg/util/feature"
	featuregatetesting "k8s.io/component-base/featuregate/testing"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func TestOrderDefinitions(t *testing.T) {
	def := func(typ string, deprecated bool) *apisv1.DefinitionBase {
		return &apisv1.DefinitionBase{Name: typ, Type: typ, Scope: "global", Deprecated: deprecated}
	}
	defs := []*apisv1.DefinitionBase{
		def("shop/v1/storefront", false), def("old-thing", true), def("shop/v10/storefront", false),
		def("shop/v2alpha1/storefront", false), def("shop/v1/cart", false), def("webservice", false),
		def("lab/v1alpha1/probe", false), def("lab/v2alpha1/probe", false),
	}
	orderDefinitions(defs)
	var got []string
	current := map[string]bool{}
	for _, d := range defs {
		got = append(got, d.Type)
		current[d.Type] = d.CurrentLine
	}
	assert.Equal(t, []string{
		"lab/v2alpha1/probe", "lab/v1alpha1/probe",
		"shop/v1/cart",
		"shop/v10/storefront", "shop/v1/storefront", "shop/v2alpha1/storefront",
		"webservice",
		"old-thing",
	}, got, "deprecated last")
	assert.True(t, current["shop/v10/storefront"], "the highest stable line is current")
	assert.False(t, current["shop/v1/storefront"])
	assert.False(t, current["shop/v1/cart"], "a crate definition in one line has nothing to choose between")
	assert.False(t, current["lab/v2alpha1/probe"], "no stable line, none current")
}

func TestComponentGateOn(t *testing.T) {
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableCrateComponent, false)
	assert.False(t, componentGateOn("crate"))
	featuregatetesting.SetFeatureGateDuringTest(t, utilfeature.DefaultFeatureGate, features.EnableCrateComponent, true)
	assert.True(t, componentGateOn("crate"))
	assert.True(t, componentGateOn("webservice"))
}

func TestUsableInScope(t *testing.T) {
	step := &apisv1.DefinitionBase{Name: "shop-v1-announce", Type: "shop/v1/announce"}
	plain := &apisv1.DefinitionBase{Name: "notification", Type: "notification"}
	assert.False(t, usableInScope(step, kindWorkflowStepDefinition, "WorkflowRun"), "a pipeline cannot run a crate's step")
	assert.True(t, usableInScope(step, kindWorkflowStepDefinition, "Application"))
	assert.True(t, usableInScope(plain, kindWorkflowStepDefinition, "WorkflowRun"))
	assert.True(t, usableInScope(&apisv1.DefinitionBase{Type: "shop/v1/storefront"}, kindComponentDefinition, "WorkflowRun"))
}
