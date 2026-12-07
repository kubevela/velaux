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

package config

import (
	"testing"

	"github.com/stretchr/testify/assert"
)

func TestModeIsHubOrPortal(t *testing.T) {
	c := NewConfig()
	assert.Equal(t, ModeHub, c.Mode, "a VelaUX serves one hub unless told otherwise")
	assert.Empty(t, c.Validate())

	c.Mode = ModePortal
	assert.Empty(t, c.Validate())

	c.Mode = "Portal"
	assert.Len(t, c.Validate(), 1, "an unknown mode is refused at start-up, not treated as a hub")
}

func TestALocalHubIsAPortalsWithItsTokenSecret(t *testing.T) {
	c := NewConfig()
	c.Mode, c.LocalHub, c.LocalHubTokenSecret = ModePortal, "local", "velaux-local-hub-join"
	assert.Empty(t, c.Validate())

	c.LocalHubTokenSecret = ""
	assert.Len(t, c.Validate(), 1, "no Secret to keep the token in")

	c.Mode, c.LocalHubTokenSecret = ModeHub, "velaux-local-hub-join"
	assert.Len(t, c.Validate(), 1, "only a portal keeps a token for a hub")
}
