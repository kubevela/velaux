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
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/features"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// withRollouts sets the EnableRollouts feature gate for the test, and turns it
// off again after.
func withRollouts(t *testing.T, on bool) {
	t.Helper()
	require.NoError(t, features.APIServerMutableFeatureGate.SetFromMap(map[string]bool{string(features.APIServerEnableRollouts): on}))
	t.Cleanup(func() {
		_ = features.APIServerMutableFeatureGate.SetFromMap(map[string]bool{string(features.APIServerEnableRollouts): false})
	})
}

func TestReleasesAreAnExperimentalFeatureSwitchedOnInSettings(t *testing.T) {
	withRollouts(t, true)
	ctx := context.Background()
	h, _ := hubs(t)
	svc := systemInfoServiceImpl{Store: h.Store}

	on, err := svc.ExperimentalEnabled(ctx, ExperimentalReleases)
	require.NoError(t, err)
	assert.False(t, on, "off until an admin switches it on")

	info, err := svc.SetExperimentalFeature(ctx, ExperimentalReleases, true)
	require.NoError(t, err)
	assert.Equal(t, []string{"releases"}, info.ExperimentalFeatures)
	on, _ = svc.ExperimentalEnabled(ctx, ExperimentalReleases)
	assert.True(t, on)

	_, err = svc.UpdateSystemInfo(ctx, apisv1.SystemInfoRequest{LoginType: "local", EnableCollection: true})
	require.NoError(t, err)
	got, err := svc.GetSystemInfo(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"releases"}, got.ExperimentalFeatures, "the other settings saved leave it be")

	_, err = svc.SetExperimentalFeature(ctx, ExperimentalReleases, false)
	require.NoError(t, err)
	on, _ = svc.ExperimentalEnabled(ctx, ExperimentalReleases)
	assert.False(t, on)

	_, err = svc.SetExperimentalFeature(ctx, "teleport", true)
	assert.Equal(t, bcode.ErrExperimentalFeatureUnknown, err)
}

func TestRolloutsStayOffWithoutTheirFeatureGate(t *testing.T) {
	ctx := context.Background()
	h, _ := hubs(t)
	svc := systemInfoServiceImpl{Store: h.Store}
	withRollouts(t, true)
	_, err := svc.SetExperimentalFeature(ctx, ExperimentalReleases, true)
	require.NoError(t, err)
	got, err := svc.GetSystemInfo(ctx)
	require.NoError(t, err)
	assert.Equal(t, []string{"releases"}, got.ExperimentalAvailable, "offered while its gate is on")

	withRollouts(t, false)
	on, err := svc.ExperimentalEnabled(ctx, ExperimentalReleases)
	require.NoError(t, err)
	assert.False(t, on, "switched on earlier, but its gate is off")
	got, err = svc.GetSystemInfo(ctx)
	require.NoError(t, err)
	assert.Empty(t, got.ExperimentalFeatures)
	assert.Empty(t, got.ExperimentalAvailable)
	_, err = svc.SetExperimentalFeature(ctx, ExperimentalReleases, true)
	assert.Equal(t, bcode.ErrExperimentalFeatureNotEnabled, err)

	withRollouts(t, true)
	on, _ = svc.ExperimentalEnabled(ctx, ExperimentalReleases)
	assert.True(t, on, "what the admin switched on is kept for when the gate comes back")
}
