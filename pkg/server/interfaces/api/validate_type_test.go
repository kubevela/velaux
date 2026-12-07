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

package api

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func TestValidatePinnedType(t *testing.T) {
	for typ, ok := range map[string]bool{
		"webapp":         true,
		"webapp@v2":      true,
		"webapp@v1.1.0":  true,
		"webapp@latest":  false,
		"webapp@":        false,
		"@v2":            false,
		"Web App":        false,
		"webapp@v1@v2":   false,
		"aws-s3@v1.0.0":  true,
		"cpuscaler@v10":  true,
		"webapp@v1.1.0-": false,
		// Crate-backed definitions are stored as <crate>-<line>-<name>, past 31 characters.
		"kserve-v1alpha1-inference-service":     true,
		"kserve-v1alpha1-llm-inference-service": true,
		"kagent-v1alpha1-remote-mcp-server@v2":  true,
		"example.com-webapp":                    true,
		strings.Repeat("a", 253):                true,
		strings.Repeat("a", 254):                false,
		strings.Repeat("a", 253) + "@v1":        true,
		"kserve-v1alpha1-Inference-Service":     false,
		"kserve-v1alpha1-inference-service-":    false,
		// A crate's type is crate/line/name (KEP-2.20 Form 3); Form 2 is not taken.
		"kserve/v1alpha1/inference-service":    true,
		"kserve/v1alpha1/inference-service@v2": true,
		"v1alpha1/inference-service":           false,
		"kserve/latest/inference-service":      false,
		"kserve/v1/Inference":                  false,
		"a/kserve/v1alpha1/inference-service":  false,
	} {
		component := apisv1.CreateComponentRequest{Name: "web", ComponentType: typ}
		assert.Equal(t, ok, validate.Struct(&component) == nil, "component %q", typ)
		trait := apisv1.CreateApplicationTraitRequest{Type: typ}
		assert.Equal(t, ok, validate.Struct(&trait) == nil, "trait %q", typ)
		policy := apisv1.CreatePolicyRequest{Name: "p1", Type: typ}
		assert.Equal(t, ok, validate.Struct(&policy) == nil, "policy %q", typ)
		source := apisv1.CreateSourceRequest{Name: "src", Type: typ}
		assert.Equal(t, ok, validate.Struct(&source) == nil, "source %q", typ)
	}
}
