/*
Copyright 2022 The KubeVela Authors.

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
	"fmt"
	"sort"
	"testing"

	"gotest.tools/assert"

	servercfg "github.com/kubevela/velaux/pkg/server/config"
)

func TestInitAPIBean(t *testing.T) {
	assert.Equal(t, len(InitAPIBean(servercfg.ModeHub)), 41)
	assert.Equal(t, len(InitAPIBean(servercfg.ModeHub)), 41, "registering twice does not register twice")
}

func TestPortalRegistersOnlyItsOwnAPIs(t *testing.T) {
	InitAPIBean(servercfg.ModePortal)
	defer InitAPIBean(servercfg.ModeHub)
	var got []string
	for _, a := range GetRegisteredAPI() {
		got = append(got, fmt.Sprintf("%T", a))
	}
	sort.Strings(got)
	assert.DeepEqual(t, got, []string{"*api.allHubs", "*api.artifactRegistry", "*api.authentication", "*api.customisation", "*api.hub", "*api.hubJoin", "*api.hubSettings", "*api.permissionSet", "*api.rbac", "*api.release", "*api.releaseWatch", "*api.scim", "*api.scimSecret", "*api.scimSettings", "*api.serviceKey", "*api.systemInfo", "*api.tokenIntegration", "*api.user"})
}

func TestSystemInfoSaysWhichMode(t *testing.T) {
	for _, mode := range []string{servercfg.ModeHub, servercfg.ModePortal} {
		InitAPIBean(mode)
		var found bool
		for _, a := range GetRegisteredAPI() {
			if s, ok := a.(*systemInfo); ok {
				found = true
				assert.Equal(t, s.Mode, mode, "the UI reads the mode from system info")
			}
		}
		assert.Assert(t, found)
	}
	InitAPIBean(servercfg.ModeHub)
}
