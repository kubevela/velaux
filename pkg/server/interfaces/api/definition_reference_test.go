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
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestDefinitionTypeAsWritten(t *testing.T) {
	cases := map[string]struct{ path, reference, want string }{
		"no reference is the path":                     {"webservice", "", "webservice"},
		"a crate reference naming the path's object":   {"kit-v1alpha1-web", "kit/v1alpha1/web", "kit/v1alpha1/web"},
		"a reference naming another object is ignored": {"kit-v1alpha1-web", "kit/v2alpha1/web", "kit-v1alpha1-web"},
		"a plain reference is ignored":                 {"webservice", "other", "webservice"},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, c.want, definitionTypeAsWritten(c.path, c.reference))
		})
	}
}
