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

	"github.com/kubevela/velaux/pkg/server/domain/model"
)

func TestAPermissionNamingNoActionIsNotViewOnly(t *testing.T) {
	assert.False(t, viewActions(nil))
	assert.False(t, viewActions([]string{}))
	assert.False(t, viewOnly(&model.Permission{Resources: []string{"definition"}}))
	assert.True(t, viewOnly(&model.Permission{Resources: []string{"definition"}, Actions: []string{"list"}}))
}

func TestAWildcardAtTheTopIsNotViewable(t *testing.T) {
	for _, resource := range []string{"*", "*:*", "*/definition"} {
		assert.NotPanics(t, func() { viewable(resource) }, resource)
		assert.False(t, viewable(resource), resource)
	}
	assert.True(t, viewable("cluster:local/*"), "a cluster's own parts may be named as a whole")
	assert.False(t, viewable("project:shop/*"), "a project's parts may hold secrets")
}
