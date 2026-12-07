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

package v1

import (
	"encoding/json"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
)

// A component in a list names its type as the detail does, and still as
// componentType for callers that read that.
func TestAListedComponentNamesItsTypeBothWays(t *testing.T) {
	base := ConvertComponentModelToBase(&model.ApplicationComponent{Name: "web", Type: "webservice"})
	raw, err := json.Marshal(base)
	require.NoError(t, err)
	var got map[string]interface{}
	require.NoError(t, json.Unmarshal(raw, &got))
	assert.Equal(t, "webservice", got["type"])
	assert.Equal(t, "webservice", got["componentType"])
	assert.NotContains(t, got, "properties", "properties stay off the list")
}
