/*
Copyright 2021 The KubeVela Authors.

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
package utils

import (
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"k8s.io/apimachinery/pkg/apis/meta/v1/unstructured"
)

func TestParseDefinitionType(t *testing.T) {
	for typ, want := range map[string]DefinitionType{
		"webservice":    {Name: "webservice", Object: "webservice"},
		"webservice@v2": {Name: "webservice", Object: "webservice", Version: "v2"},
		"kserve/v1alpha1/inference-service": {
			Crate: "kserve", Line: "v1alpha1", Name: "inference-service", Object: "kserve-v1alpha1-inference-service"},
		"kserve/v1alpha1/inference-service@v3": {
			Crate: "kserve", Line: "v1alpha1", Name: "inference-service", Object: "kserve-v1alpha1-inference-service", Version: "v3"},
	} {
		got, ok := ParseDefinitionType(typ)
		assert.True(t, ok, typ)
		assert.Equal(t, want, got, typ)
	}
	for _, typ := range []string{"", "v1/bucket", "a/b/c/d", "kserve/latest/inference-service", "/v1/x", "kserve/v1/"} {
		_, ok := ParseDefinitionType(typ)
		assert.False(t, ok, "%q", typ)
	}
}

func TestDefinitionTypeKey(t *testing.T) {
	// A key names the definition object, and the pin if any, with no slash, so it
	// can stand in a URL path segment or a permission resource.
	for typ, key := range map[string]string{
		"webservice":                           "webservice",
		"webservice@v2":                        "webservice@v2",
		"kserve/v1alpha1/inference-service":    "kserve-v1alpha1-inference-service",
		"kserve/v1alpha1/inference-service@v3": "kserve-v1alpha1-inference-service@v3",
		"not/a type":                           "not/a type",
	} {
		assert.Equal(t, key, DefinitionTypeKey(typ), typ)
	}
	long := "c/v1/" + strings.Repeat("n", 250)
	assert.LessOrEqual(t, len(DefinitionTypeKey(long)), 253, "named as KubeVela names the object")
}

func TestTypeOfDefinition(t *testing.T) {
	def := func(name string, spec map[string]interface{}, labels, annos map[string]string) *unstructured.Unstructured {
		u := &unstructured.Unstructured{Object: map[string]interface{}{"spec": spec}}
		u.SetName(name)
		u.SetLabels(labels)
		u.SetAnnotations(annos)
		return u
	}
	crateSpec := map[string]interface{}{"crate": "kserve", "apiVersion": "v1alpha1"}
	stamped := map[string]string{
		"definition.oam.dev/crate":             "kserve",
		"definition.oam.dev/crate-api-version": "v1alpha1",
		"definition.oam.dev/name":              "inference-service",
	}

	assert.Equal(t, "webservice", TypeOfDefinition(def("webservice", map[string]interface{}{}, nil, nil)))
	assert.Equal(t, "kserve/v1alpha1/inference-service",
		TypeOfDefinition(def("kserve-v1alpha1-inference-service", crateSpec, stamped, nil)), "as the crate render service installs it")
	assert.Equal(t, "kserve/v1alpha1/inference-service",
		TypeOfDefinition(def("kserve-v1alpha1-inference-service", crateSpec, nil, nil)), "as an addon writes one by hand: spec fields, no labels")
	assert.Equal(t, "kserve/v1alpha1/inference-service",
		TypeOfDefinition(def("kserve-v1alpha1-inference-service", map[string]interface{}{}, stamped, nil)), "labels alone, from KubeVela before the spec fields")

	long := strings.Repeat("n", 80)
	truncated := map[string]string{
		"definition.oam.dev/crate":             "kserve",
		"definition.oam.dev/crate-api-version": "v1alpha1",
		"definition.oam.dev/name":              long[:54] + "-1a2b3c4d",
	}
	assert.Equal(t, "kserve/v1alpha1/"+long,
		TypeOfDefinition(def("kserve-v1alpha1-"+long, crateSpec, truncated, map[string]string{"definition.oam.dev/crate-full-name": "kserve-v1alpha1-" + long})),
		"the full name outlives the label's 63 characters")

	assert.Equal(t, "odd-name", TypeOfDefinition(def("odd-name", crateSpec, nil, nil)),
		"a crate's definition whose short name cannot be found keeps its object name")
}

func TestOrderDefinitionTypes(t *testing.T) {
	types := []string{"shop/v1/storefront", "statefulset", "shop/v10/storefront", "shop/v2/storefront", "shop/v2alpha1/storefront",
		"shop/v1beta2/storefront", "shop/v1/cart", "crate", "shop/v3alpha1/storefront"}
	sort.SliceStable(types, func(i, j int) bool { return DefinitionTypeLess(types[i], types[j]) })
	assert.Equal(t, []string{
		"crate",
		"shop/v1/cart",
		"shop/v10/storefront", "shop/v2/storefront", "shop/v1/storefront", "shop/v1beta2/storefront", "shop/v3alpha1/storefront", "shop/v2alpha1/storefront",
		"statefulset",
	}, types, "a crate's lines of one name together, stable above beta above alpha, newest first")
}

func TestIsStableLine(t *testing.T) {
	assert.True(t, IsStableLine("v10"))
	assert.False(t, IsStableLine("v2beta1"))
	assert.False(t, IsStableLine("v3alpha1"))
}
