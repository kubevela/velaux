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

	"github.com/getkin/kin-openapi/openapi3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

// As CUE writes a struct whose fields all default (`model: {name: *"gpt" | string}`):
// the struct and its fields are required, though nothing needs filling in.
const defaultedGroupSchema = `{
  "type": "object",
  "required": ["defaulted", "nested", "needed"],
  "properties": {
    "defaulted": {"type": "object", "title": "defaulted", "required": ["name", "port"], "properties": {
      "name": {"type": "string", "title": "name", "default": "gpt"},
      "port": {"type": "integer", "title": "port", "default": 80}
    }},
    "nested": {"type": "object", "title": "nested", "required": ["inner"], "properties": {
      "inner": {"type": "object", "title": "inner", "required": ["on"], "properties": {
        "on": {"type": "boolean", "title": "on", "default": false}
      }}
    }},
    "needed": {"type": "object", "title": "needed", "required": ["url"], "properties": {
      "url": {"type": "string", "title": "url"}
    }}
  }
}`

func TestAGroupWithNothingToFillInIsNotRequired(t *testing.T) {
	var apiSchema openapi3.Schema
	require.NoError(t, apiSchema.UnmarshalJSON([]byte(defaultedGroupSchema)))

	required := map[string]bool{}
	for _, p := range renderDefaultUISchema(&apiSchema) {
		required[p.JSONKey] = p.Validate.Required
	}
	assert.False(t, required["defaulted"], "every field defaults")
	assert.False(t, required["nested"], "nor does any field below it need one")
	assert.True(t, required["needed"], "url has no default")
}
