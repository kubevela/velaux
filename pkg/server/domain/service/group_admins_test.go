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

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// withGroupMapping writes velaux-rbac-cm as an install would, with only the
// keys given.
func (s *signIns) withGroupMapping(t *testing.T, data map[string]string) {
	t.Helper()
	require.NoError(t, s.cli.Create(context.Background(), &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Namespace: "vela-system", Name: GroupMappingConfigMapName},
		Data:       data,
	}))
}

var adminGroup = map[string]string{GroupPlatformRolesConfigMapKey: "platform-admins: [admin]\n"}

func (s *signIns) ssoSignIn(t *testing.T, groups ...string) *model.User {
	t.Helper()
	ctx := context.Background()
	h := s.dex(dexClaims{Email: "fionnuala@example.com", Name: "Fionnuala", Sub: dexSubject("fionnuala", "okta"), Groups: groups})
	h.groupMappingService = &groupMappingServiceImpl{Store: s.store, KubeClient: s.cli}
	if s.users.ProjectService != nil {
		h.defaultProject = s.users
	}
	base, err := h.login(ctx)
	require.NoError(t, err)
	u, err := s.users.GetUser(ctx, base.Name)
	require.NoError(t, err)
	return u
}

func TestAnIdPGroupGrantsPlatformRolesKeptInSync(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)

	u := s.ssoSignIn(t, "platform-admins", "dev")
	assert.Equal(t, []string{AdminRole}, u.UserRoles, "made admin by the group on first sign-in")
	assert.Equal(t, []string{AdminRole}, u.GroupPlatformRoles)

	u.UserRoles = append(u.UserRoles, "app-developer")
	require.NoError(t, s.store.Put(ctx, u))
	u = s.ssoSignIn(t, "dev")
	assert.Equal(t, []string{"app-developer"}, u.UserRoles, "out of the group, out of admin; a role given by hand stays")
	assert.Empty(t, u.GroupPlatformRoles)

	u = s.ssoSignIn(t, "platform-admins")
	assert.ElementsMatch(t, []string{"app-developer", AdminRole}, u.UserRoles, "back in the group, back to admin")
}

func TestAnAdminGivenByHandIsNotTakenByGroups(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)
	u := s.ssoSignIn(t, "dev")
	assert.Empty(t, u.UserRoles)

	u.UserRoles = []string{AdminRole}
	require.NoError(t, s.store.Put(ctx, u))
	s.ssoSignIn(t, "platform-admins")
	u = s.ssoSignIn(t, "dev")
	assert.Equal(t, []string{AdminRole}, u.UserRoles, "the group never granted it, so leaving the group never removes it")
}

func TestWithNoPlatformRoleMappingRolesAreLeftAlone(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, map[string]string{GroupMappingConfigMapKey: "groups: {}\n"})
	u := s.ssoSignIn(t, "platform-admins")
	u.UserRoles = []string{AdminRole}
	require.NoError(t, s.store.Put(ctx, u))
	u = s.ssoSignIn(t)
	assert.Equal(t, []string{AdminRole}, u.UserRoles)
}

func TestSavingProjectMappingsKeepsTheInstallsPlatformRoles(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)
	g := &groupMappingServiceImpl{Store: s.store, KubeClient: s.cli}

	_, err := g.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{}})
	require.NoError(t, err)
	roles, mapped, err := g.PlatformRolesFor(ctx, []string{"platform-admins"})
	require.NoError(t, err)
	assert.True(t, mapped)
	assert.Equal(t, []string{AdminRole}, roles)
}

func TestPlatformRolesAndProjectMappingsAreSeparateKeys(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)
	g := &groupMappingServiceImpl{Store: s.store, KubeClient: s.cli}
	_, err := g.UpdateGroupMappings(ctx, apisv1.UpdateGroupMappingRequest{Groups: map[string][]apisv1.GroupProjectRoleBase{}})
	require.NoError(t, err)

	cm := &corev1.ConfigMap{}
	require.NoError(t, s.cli.Get(ctx, client.ObjectKey{Namespace: "vela-system", Name: GroupMappingConfigMapName}, cm))
	assert.Equal(t, adminGroup[GroupPlatformRolesConfigMapKey], cm.Data[GroupPlatformRolesConfigMapKey], "the install's key is left as it was")
	assert.NotContains(t, cm.Data[GroupMappingConfigMapKey], "platform", "the UI's key holds project mappings only")
}

func TestTheFirstGroupAdminGetsTheDefaultProject(t *testing.T) {
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)
	d := s.withInitAdminSecret("")

	s.ssoSignIn(t, "dev")
	assert.Empty(t, d.made, "not an admin, no default project")

	u := s.ssoSignIn(t, "platform-admins")
	assert.Equal(t, []string{"project default owned by " + u.Name, "target default", "env default"}, d.made)

	require.NoError(t, s.store.Add(context.Background(), &model.Project{Name: model.DefaultInitName, Owner: u.Name}))
	d.made = nil
	s.ssoSignIn(t, "platform-admins")
	assert.Empty(t, d.made, "made once: a project exists now")
}
