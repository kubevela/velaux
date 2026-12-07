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

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"

	"github.com/oam-dev/kubevela/pkg/oam"
)

func TestADefinitionsLifecycleIsReadAsAdmissionReadsIt(t *testing.T) {
	def := func(labels, annotations map[string]string) unstructured.Unstructured {
		u := unstructured.Unstructured{}
		u.SetKind("TraitDefinition")
		u.SetName("scaler")
		u.SetLabels(labels)
		u.SetAnnotations(annotations)
		return u
	}
	cases := []struct {
		name               string
		labels, annots     map[string]string
		deprecated         bool
		permitted, retired bool
		by                 string
		refused            bool
	}{
		{name: "in use", refused: false},
		{name: "deprecated", labels: map[string]string{oam.LabelDefinitionDeprecated: "true"}, deprecated: true, refused: true},
		{name: "the older label, which only warns", labels: map[string]string{oam.LabelDefinitionDeprecatedCustom: "true"}, deprecated: true, permitted: true, refused: false},
		{name: "left out by an addon upgrade", annots: map[string]string{oam.AnnotationDefinitionDeprecatedBy: "addon:fluxcd@4.0.0"}, deprecated: true, by: "addon fluxcd@4.0.0", refused: true},
		{name: "deprecated, new uses permitted", labels: map[string]string{oam.LabelDefinitionDeprecated: "true", oam.LabelDefinitionPermitDeprecatedUsage: "true"}, deprecated: true, permitted: true, refused: false},
		{name: "retired", labels: map[string]string{oam.LabelDefinitionRetired: "true"}, retired: true, refused: true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := convertDefinitionBase(def(c.labels, c.annots), kindTraitDefinition)
			require.NoError(t, err)
			assert.Equal(t, c.deprecated, got.Deprecated)
			assert.Equal(t, c.permitted, got.DeprecatedPermitted)
			assert.Equal(t, c.retired, got.Retired)
			assert.Equal(t, c.by, got.DeprecatedBy)
			assert.Equal(t, c.refused, newUseRefused(got), "offered to a new use only where admission admits one")
		})
	}
}
