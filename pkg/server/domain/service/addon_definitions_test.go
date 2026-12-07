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

	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const crateBackedYAML = `apiVersion: core.oam.dev/v1beta1
kind: ComponentDefinition
metadata:
  name: crossplane-v2-activation-policy
  annotations:
    definition.oam.dev/description: Which managed resources Crossplane activates
  labels:
    definition.oam.dev/name: activation-policy
    definition.oam.dev/crate: crossplane
    definition.oam.dev/crate-api-version: v2
spec:
  schematic:
    cue:
      template: "output: {}"
`

const plainYAML = `apiVersion: core.oam.dev/v1beta1
kind: TraitDefinition
metadata:
  name: crossplane-claim
spec:
  schematic:
    cue:
      template: "patch: {}"
`

const crateBackedCUE = `issuer: {
	type: "component"
	annotations: {}
	labels: {}
	description: "A cert-manager Issuer"
	attributes: {
		crate:      "cert-manager"
		apiVersion: "v1alpha1"
		workload: type: "autodetects.core.oam.dev"
	}
}
template: output: {}
`

func TestAddonDefinitionsNamedAsApplicationsWriteThem(t *testing.T) {
	impl := &pkgaddon.UIData{
		Definitions: []pkgaddon.ElementFile{
			{Name: "activation-policy.yaml", Data: crateBackedYAML},
			{Name: "claim.yaml", Data: plainYAML},
		},
		CUEDefinitions: []pkgaddon.ElementFile{
			{Name: "issuer.cue", Data: crateBackedCUE},
		},
	}
	res, err := AddonImpl2AddonRes(impl, nil)
	require.NoError(t, err)

	names := map[string]string{}
	for _, d := range res.Definitions {
		names[d.Name] = d.DefType
	}
	assert.Equal(t, map[string]string{
		"crossplane/v2/activation-policy": "ComponentDefinition",
		"crossplane-claim":                "TraitDefinition",
		"cert-manager/v1alpha1/issuer":    "ComponentDefinition",
	}, names)
}

func TestAddonDetailNamesItsRegistry(t *testing.T) {
	res, err := addonDetail(&pkgaddon.UIData{Meta: pkgaddon.Meta{Name: "fluxcd"}}, "experimental", nil)
	require.NoError(t, err)
	assert.Equal(t, "experimental", res.RegistryName, "the drawer's experimental notice and docs link read it")
}
