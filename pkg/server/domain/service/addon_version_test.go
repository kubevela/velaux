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
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	"github.com/oam-dev/kubevela/apis/core.oam.dev/common"
	"github.com/oam-dev/kubevela/apis/core.oam.dev/v1beta1"
	"github.com/oam-dev/kubevela/apis/types"
	velacommon "github.com/oam-dev/kubevela/pkg/utils/common"
)

func TestEnabledAddonsCarryTheirVersion(t *testing.T) {
	app := &v1beta1.Application{
		ObjectMeta: metav1.ObjectMeta{Name: "addon-fluxcd", Namespace: types.DefaultKubeVelaNS, Labels: map[string]string{
			"addons.oam.dev/name": "fluxcd", "addons.oam.dev/version": "v2.3.0",
		}},
		Status: common.AppStatus{Phase: common.ApplicationRunning},
	}
	c := fake.NewClientBuilder().WithScheme(velacommon.Scheme).WithObjects(app).WithStatusSubresource(app).Build()
	require.NoError(t, c.Status().Update(context.Background(), app))

	enabled, err := (&addonServiceImpl{KubeClient: c}).ListEnabledAddon(context.Background())
	require.NoError(t, err)
	require.Len(t, enabled, 1)
	assert.Equal(t, "fluxcd", enabled[0].Name)
	assert.Equal(t, "v2.3.0", enabled[0].Version, "the version installed, from the addon application's label")
}
