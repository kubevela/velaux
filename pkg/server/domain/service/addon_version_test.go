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

func TestEnabledAddonsAreTheAddonApplicationsOnly(t *testing.T) {
	running := func(name string, labels map[string]string) *v1beta1.Application {
		return &v1beta1.Application{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: types.DefaultKubeVelaNS, Labels: labels},
			Status:     common.AppStatus{Phase: common.ApplicationRunning},
		}
	}
	addon := running("addon-kargo", map[string]string{"addons.oam.dev/name": "kargo", "addons.oam.dev/version": "1.0.0"})
	// A crate the addon installs carries the addon's name, and the addon's
	// Application as its own app.oam.dev/name.
	crate := running("crate-kargo", map[string]string{
		"addons.oam.dev/name": "kargo", "addons.oam.dev/version": "1.0.0",
		"app.oam.dev/name": "addon-kargo", "app.oam.dev/namespace": types.DefaultKubeVelaNS,
	})
	c := fake.NewClientBuilder().WithScheme(velacommon.Scheme).WithObjects(addon, crate).WithStatusSubresource(addon, crate).Build()
	for _, a := range []*v1beta1.Application{addon, crate} {
		require.NoError(t, c.Status().Update(context.Background(), a))
	}

	enabled, err := (&addonServiceImpl{KubeClient: c}).ListEnabledAddon(context.Background())
	require.NoError(t, err)
	require.Len(t, enabled, 1, "a crate's Application is not the addon again")
	assert.Equal(t, "kargo", enabled[0].Name)
	assert.Nil(t, enabled[0].ManagedBy, "the addon's own Application does not manage it")
}
