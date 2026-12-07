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

	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/crate"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

const planParameters = `
parameter: {
	installWith: *"vela" | "flux" | "argo"
	llm:         *false | bool
	hasGateway:  *true | bool
	gpus:        *1 | int
}
`

const planMetadata = `
scenarios: {
	flux: {label: "Installed with Flux", when: parameter.installWith == "flux", example: parameter: installWith: "flux"}
	argo: {label: "Installed with Argo CD", when: parameter.installWith == "argo", example: parameter: installWith: "argo"}
	llm: {label: "LLM serving", when: parameter.llm, example: parameter: llm: true}
	"llm-no-gateway": {
		label:   "if the cluster has no Gateway API"
		hidden:  true
		when:    parameter.llm && !parameter.hasGateway
		example: parameter: {llm: true, hasGateway: false}
	}
}
system: conditional: [{vela: ">=1.12.0", scenario: "argo"}]
dependencies: [{name: "fluxcd", scenario: "flux"}, {name: "argocd", scenario: "argo"}, {name: "envoy-gateway", scenario: "llm-no-gateway"}]
definitions: [{name: "kserve/v1alpha1/llm-inference-service", scenario: "llm"}]
crates: kserve: {
	lines: [{apiVersion: "v1alpha1", scenario: "llm"}, {apiVersion: "v1beta1"}]
	parameters: {serving: parameter.llm, gpus: parameter.gpus}
}
`

func plannedPackage(t *testing.T, args map[string]any) *pkgaddon.InstallPackage {
	t.Helper()
	return plannedWith(t, planMetadata, args)
}

func plannedWith(t *testing.T, metadata string, args map[string]any) *pkgaddon.InstallPackage {
	t.Helper()
	c, err := pkgaddon.ParseConditions("kserve", metadata, planParameters)
	require.NoError(t, err)
	pkg := &pkgaddon.InstallPackage{Meta: pkgaddon.Meta{Name: "kserve", Version: "0.15.0", Dependencies: []*pkgaddon.Dependency{{Name: "cert-manager"}}}}
	pkg.Conditions = c
	pkg.Imports = []pkgaddon.CrateImport{{Crate: "kserve", Enabled: true}}
	pkg.Parameters = planParameters
	plan, err := pkgaddon.PlanAddon(context.Background(), pkg, args)
	require.NoError(t, err)
	pkg.Plan = plan
	return pkg
}

func TestPlanRows(t *testing.T) {
	installed := func(name string) (bool, string) { return name == "cert-manager", "1.16.0" }
	met := func(pkgaddon.PlannedRequirement) error { return nil }

	res := planRows(plannedPackage(t, map[string]any{"installWith": "flux", "llm": true, "hasGateway": false, "gpus": 2}), installed, met)
	assert.True(t, res.Ready)
	assert.Equal(t, []apis.AddonPlanRow{
		{Name: "cert-manager", Detail: "1.16.0", Status: apis.AddonPlanInstalled, Reason: "from metadata.yaml"},
		{Name: "fluxcd", Status: apis.AddonPlanInstall, Reason: "for Installed with Flux"},
		{Name: "envoy-gateway", Status: apis.AddonPlanInstall, Reason: "if the cluster has no Gateway API"},
		{Name: "argocd", Status: apis.AddonPlanSkip, Reason: "only for Installed with Argo CD"},
	}, res.Addons, "what another scenario would add is shown skipped")
	require.Len(t, res.Crates, 1)
	assert.Equal(t, apis.AddonPlanInstall, res.Crates[0].Status)
	assert.Equal(t, []apis.AddonPlanRow{
		{Name: "v1alpha1", Status: apis.AddonPlanInstall, Reason: "for LLM serving"},
		{Name: "v1beta1", Status: apis.AddonPlanInstall, Reason: "always"},
	}, res.Crates[0].Lines)
	assert.Equal(t, map[string]interface{}{"serving": true, "gpus": int64(2)}, res.Crates[0].Parameters, "the values the addon passes the crate")
	assert.Equal(t, []apis.AddonPlanRow{{Name: "kserve/v1alpha1/llm-inference-service", Status: apis.AddonPlanInstall, Reason: "for LLM serving"}}, res.Definitions)
	assert.Empty(t, res.Requirements, "the KubeVela version is required only when installed with Argo CD")

	refuse := func(pkgaddon.PlannedRequirement) error { return errors.New("the cluster does not serve it") }
	res = planRows(plannedPackage(t, map[string]any{"installWith": "argo"}), installed, refuse)
	assert.False(t, res.Ready)
	assert.Equal(t, []apis.AddonPlanRow{{Name: "KubeVela >=1.12.0", Status: apis.AddonPlanIncompatible, Reason: "the cluster does not serve it"}}, res.Requirements)
	assert.Equal(t, apis.AddonPlanSkip, res.Definitions[0].Status)
	assert.Equal(t, "only for LLM serving", res.Definitions[0].Reason)
}

func TestACrateWithParametersButNoLineConditionsInstalls(t *testing.T) {
	installed := func(string) (bool, string) { return false, "" }
	met := func(pkgaddon.PlannedRequirement) error { return nil }
	pkg := plannedWith(t, `crates: kserve: parameters: {serving: parameter.llm, gpus: parameter.gpus}`, map[string]any{"gpus": 3})

	res := planRows(pkg, installed, met)
	require.Len(t, res.Crates, 1)
	assert.Equal(t, apis.AddonPlanRow{
		Name:       "kserve",
		Status:     apis.AddonPlanInstall,
		Reason:     "always",
		Parameters: map[string]interface{}{"serving": false, "gpus": int64(3)},
	}, res.Crates[0], "with no line conditions every line of the crate installs")

	pkg.InlineCrates = []*crate.Crate{{Name: "kserve", Lines: map[string]crate.Line{"v1beta1": {}, "v1alpha1": {}}}}
	res = planRows(pkg, installed, met)
	assert.Equal(t, []apis.AddonPlanRow{
		{Name: "v1alpha1", Status: apis.AddonPlanInstall, Reason: "always"},
		{Name: "v1beta1", Status: apis.AddonPlanInstall, Reason: "always"},
	}, res.Crates[0].Lines, "a crate the addon ships lists its lines")
}

func crateDefinition(kind, name string) map[string]interface{} {
	return map[string]interface{}{"kind": kind, "metadata": map[string]interface{}{"name": name}}
}

func TestThePlanListsEveryCrateAndItsDefinitions(t *testing.T) {
	installed := func(string) (bool, string) { return false, "" }
	met := func(pkgaddon.PlannedRequirement) error { return nil }
	pkg := plannedPackage(t, map[string]any{"installWith": "flux"})
	pkg.InlineCrates = []*crate.Crate{{Name: "kserve", Lines: map[string]crate.Line{
		"v1alpha1": {Definitions: []map[string]interface{}{crateDefinition("ComponentDefinition", "llm-inference-service"), crateDefinition("TraitDefinition", "llm-route")}},
		"v1beta1":  {Definitions: []map[string]interface{}{crateDefinition("ComponentDefinition", "inference-service")}},
	}}, {Name: "kserve-extras", Lines: map[string]crate.Line{"v1": {Definitions: []map[string]interface{}{crateDefinition("TraitDefinition", "autoscale")}}}}}
	pkg.Imports = append(pkg.Imports, pkgaddon.CrateImport{Crate: "gateway-api", Version: "1.2.0", Enabled: true}, pkgaddon.CrateImport{Crate: "off", Enabled: false})

	res := planRows(pkg, installed, met)
	names := []string{}
	for _, c := range res.Crates {
		names = append(names, c.Name)
	}
	assert.Equal(t, []string{"gateway-api", "kserve", "kserve-extras"}, names, "every crate the addon ships or imports, sorted; a disabled import is left out")
	assert.Equal(t, apis.AddonPlanRow{Name: "gateway-api", Detail: "1.2.0", Status: apis.AddonPlanInstall, Reason: "always"}, res.Crates[0], "an imported crate's lines are read when it is fetched")
	assert.Equal(t, []apis.AddonPlanRow{{Name: "v1", Status: apis.AddonPlanInstall, Reason: "always"}}, res.Crates[2].Lines, "a crate metadata.cue does not name installs every line")

	assert.Equal(t, []apis.AddonPlanRow{
		{Name: "kserve-extras/v1/autoscale", Detail: "TraitDefinition", Status: apis.AddonPlanInstall, Reason: "always"},
		{Name: "kserve/v1alpha1/llm-inference-service", Detail: "ComponentDefinition", Status: apis.AddonPlanSkip, Reason: "only for LLM serving"},
		{Name: "kserve/v1alpha1/llm-route", Detail: "TraitDefinition", Status: apis.AddonPlanSkip, Reason: "only for LLM serving"},
		{Name: "kserve/v1beta1/inference-service", Detail: "ComponentDefinition", Status: apis.AddonPlanInstall, Reason: "always"},
	}, res.Definitions, "sorted by name; a crate's definitions follow their line, one metadata.cue names keeps its own row with its kind")
}

func TestAnAddonsCrateDefinitionsAreNamedInFull(t *testing.T) {
	described := crateDefinition("TraitDefinition", "autoscale")
	described["metadata"].(map[string]interface{})["annotations"] = map[string]interface{}{"definition.oam.dev/description": "Scale a model"}
	pkg := &pkgaddon.InstallPackage{InlineCrates: []*crate.Crate{{Name: "kserve", Lines: map[string]crate.Line{
		"v1beta1":  {Definitions: []map[string]interface{}{crateDefinition("ComponentDefinition", "inference-service"), described}},
		"v1alpha1": {Definitions: []map[string]interface{}{crateDefinition("ComponentDefinition", "llm")}},
	}}}}
	assert.Equal(t, []*apis.AddonDefinition{
		{Name: "kserve/v1alpha1/llm", DefType: "ComponentDefinition"},
		{Name: "kserve/v1beta1/autoscale", DefType: "TraitDefinition", Description: "Scale a model"},
		{Name: "kserve/v1beta1/inference-service", DefType: "ComponentDefinition"},
	}, crateDefinitions(pkg))
	assert.Empty(t, crateDefinitions(nil))
}
