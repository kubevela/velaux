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
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func TestAServerKeepsItsGroupMappingsInTheConfigMapItIsGiven(t *testing.T) {
	ctx := context.Background()
	theirs := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: GroupMappingConfigMapName},
		Data:       map[string]string{GroupPlatformRolesConfigMapKey: "eu-platform-admins: [admin]\n"},
	}
	mine := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "velaux-portal-rbac-cm"},
		Data:       map[string]string{GroupPlatformRolesConfigMapKey: "portal-admins: [admin]\n"},
	}
	svc, cli := gapMappingFixture(t, theirs, mine)
	svc.ConfigMapName = "velaux-portal-rbac-cm"

	roles, named, err := svc.PlatformRolesFor(ctx, []string{"eu-platform-admins"})
	require.NoError(t, err)
	assert.True(t, named)
	assert.Empty(t, roles, "the other server's map grants nothing here")
	roles, _, err = svc.PlatformRolesFor(ctx, []string{"portal-admins"})
	require.NoError(t, err)
	assert.Equal(t, []string{"admin"}, roles)

	_, err = svc.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{
		"shop-devs": {{Project: "shop", Role: "app-developer"}},
	}})
	require.NoError(t, err)
	got := &corev1.ConfigMap{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, got))
	assert.Empty(t, got.Data[GroupMappingConfigMapKey], "the other server's map is left alone")
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: "velaux-portal-rbac-cm"}, got))
	assert.Contains(t, got.Data[GroupMappingConfigMapKey], "shop-devs")
}

func TestAServerMakesTheConfigMapItIsGiven(t *testing.T) {
	ctx := context.Background()
	svc, cli := gapMappingFixture(t)
	svc.ConfigMapName = "velaux-portal-rbac-cm"
	require.NoError(t, svc.Init(ctx))
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: "velaux-portal-rbac-cm"}, &corev1.ConfigMap{}))
	assert.Error(t, cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, &corev1.ConfigMap{}))
}

func TestPlatformRolesComeFromTheInstallsOwnConfigMap(t *testing.T) {
	ctx := context.Background()
	mappings := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: GroupMappingConfigMapName},
		Data:       map[string]string{GroupPlatformRolesConfigMapKey: "old-admins: [admin]\n"},
	}
	installed := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: "velaux-platform-roles"},
		Data:       map[string]string{GroupPlatformRolesConfigMapKey: "platform-admins: [admin]\n"},
	}
	svc, _ := gapMappingFixture(t, mappings, installed)
	svc.PlatformRolesConfigMap = "velaux-platform-roles"

	roles, named, err := svc.PlatformRolesFor(ctx, []string{"platform-admins", "old-admins"})

	require.NoError(t, err)
	assert.True(t, named)
	assert.Equal(t, []string{"admin"}, roles, "only the install's ConfigMap grants platform roles")
}

func TestNoPlatformRolesWhenTheInstallsConfigMapIsGone(t *testing.T) {
	svc, _ := gapMappingFixture(t)
	svc.PlatformRolesConfigMap = "velaux-platform-roles"

	_, named, err := svc.PlatformRolesFor(context.Background(), []string{"platform-admins"})

	require.NoError(t, err)
	assert.False(t, named)
}
