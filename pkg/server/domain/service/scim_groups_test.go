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
	"encoding/json"
	"net/http"
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// adminsGroup grants the admin platform role to the group "admins", as a group mapping would.
type adminsGroup struct {
	GroupMappingService
	synced map[string][]string
}

func (a *adminsGroup) PlatformRolesFor(_ context.Context, groups []string) ([]string, bool, error) {
	if slices.Contains(groups, "admins") {
		return []string{model.RoleAdmin}, true, nil
	}
	return nil, true, nil
}

func (a *adminsGroup) SyncPortalUserGroupMappings(ctx context.Context, name string, groups, _ []string, _ func(string, string) bool) error {
	return a.SyncUserGroupMappings(ctx, name, groups)
}

func (a *adminsGroup) SyncUserGroupMappings(_ context.Context, name string, groups []string) error {
	if a.synced == nil {
		a.synced = map[string][]string{}
	}
	a.synced[name] = groups
	return nil
}

func scimGroups(t *testing.T) (*scimServiceImpl, *adminsGroup) {
	t.Helper()
	svc, store := scimUsers(t)
	mapping := &adminsGroup{}
	svc.GroupMappingService = mapping
	for _, u := range []*model.User{
		{Name: "kilgore", Email: "kilgore@example.com", Provisioned: true},
		{Name: "eliot", Email: "eliot@example.com", Provisioned: true},
		{Name: "deployer", Service: true},
	} {
		require.NoError(t, store.Add(context.Background(), u))
	}
	return svc, mapping
}

func scimGroupFrom(t *testing.T, payload string) apisv1.ScimGroup {
	t.Helper()
	var g apisv1.ScimGroup
	require.NoError(t, json.Unmarshal([]byte(payload), &g))
	return g
}

func groupsOf(t *testing.T, svc *scimServiceImpl, name string) []string {
	t.Helper()
	return storedUser(t, svc.Store, name).Groups
}

func TestOktaPushesAGroupAndItsMembersHoldIt(t *testing.T) {
	ctx := context.Background()
	svc, mapping := scimGroups(t)
	created, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:Group"],
		"displayName":"authors","members":[{"value":"kilgore","display":"kilgore@example.com"}]}`))
	require.NoError(t, err)
	assert.NotEmpty(t, created.ID)
	assert.Equal(t, []string{apisv1.ScimGroupSchema}, created.Schemas)
	assert.Equal(t, []string{"authors"}, groupsOf(t, svc, "kilgore"))
	assert.Empty(t, groupsOf(t, svc, "eliot"))
	assert.Equal(t, []string{"authors"}, mapping.synced["kilgore"], "project roles mapped from the group are applied")

	got, err := svc.GetGroup(ctx, created.ID, true)
	require.NoError(t, err)
	require.Len(t, got.Members, 1)
	assert.Equal(t, "kilgore", got.Members[0].Value)
	assert.Equal(t, "kilgore@example.com", got.Members[0].Display)
	assert.Equal(t, "Group", got.Meta.ResourceType)
}

func TestMembersComeAndGoAsEachProviderSaysIt(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors"}`))
	require.NoError(t, err)

	patch := func(ops string) {
		t.Helper()
		_, err := svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":`+ops+`}`))
		require.NoError(t, err, ops)
	}
	patch(`[{"op":"Add","path":"members","value":[{"value":"kilgore"},{"value":"eliot"}]}]`)
	assert.Equal(t, []string{"authors"}, groupsOf(t, svc, "kilgore"))
	assert.Equal(t, []string{"authors"}, groupsOf(t, svc, "eliot"))

	patch(`[{"op":"Remove","path":"members","value":[{"value":"eliot"}]}]`)
	assert.Empty(t, groupsOf(t, svc, "eliot"), "Entra removes with a value list")

	patch(`[{"op":"add","path":"members","value":[{"value":"eliot"}]}]`)
	patch(`[{"op":"remove","path":"members[value eq \"kilgore\"]"}]`)
	assert.Empty(t, groupsOf(t, svc, "kilgore"), "Okta removes with a filtered path")
	assert.Equal(t, []string{"authors"}, groupsOf(t, svc, "eliot"))

	patch(`[{"op":"replace","path":"members","value":[{"value":"kilgore"}]}]`)
	assert.Equal(t, []string{"authors"}, groupsOf(t, svc, "kilgore"))
	assert.Empty(t, groupsOf(t, svc, "eliot"), "a replace drops whoever it leaves out")

	patch(`[{"op":"remove","path":"members"}]`)
	assert.Empty(t, groupsOf(t, svc, "kilgore"), "a remove with no value empties the group")
}

func TestRenamingAndDeletingAGroupReachItsMembers(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","members":[{"value":"kilgore"}]}`))
	require.NoError(t, err)
	_, err = svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"readers","members":[{"value":"kilgore"}]}`))
	require.NoError(t, err)
	assert.Equal(t, []string{"authors", "readers"}, groupsOf(t, svc, "kilgore"))

	_, err = svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","value":{"id":"`+g.ID+`","displayName":"writers"}}]}`))
	require.NoError(t, err)
	assert.Equal(t, []string{"readers", "writers"}, groupsOf(t, svc, "kilgore"), "Okta renames with a PATCH of no path")

	require.NoError(t, svc.DeleteGroup(ctx, g.ID))
	assert.Equal(t, []string{"readers"}, groupsOf(t, svc, "kilgore"))
	_, err = svc.GetGroup(ctx, g.ID, true)
	status, _ := scimStatus(err)
	assert.Equal(t, 404, status)
}

func TestGroupPlatformRolesFollowMembership(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", UserRoles: []string{model.RoleAdmin}}))
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"admins","members":[{"value":"eliot"}]}`))
	require.NoError(t, err)
	assert.Contains(t, storedUser(t, svc.Store, "eliot").UserRoles, model.RoleAdmin)

	_, err = svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"members[value eq \"eliot\"]"}]}`))
	require.NoError(t, err)
	assert.NotContains(t, storedUser(t, svc.Store, "eliot").UserRoles, model.RoleAdmin, "a removal takes the role away at once")
}

func TestAGroupHoldsOnlyPeopleVelaUXKnows(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	for _, members := range []string{`[{"value":"nobody"}]`, `[{"value":"deployer"}]`} {
		_, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","members":`+members+`}`))
		status, scimType := scimStatus(err)
		assert.Equal(t, 400, status, members)
		assert.Equal(t, "invalidValue", scimType, members)
	}
	_, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":""}`))
	status, _ := scimStatus(err)
	assert.Equal(t, 400, status, "a group needs a name")
}

func TestAGroupNameIsTakenOnce(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	_, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors"}`))
	require.NoError(t, err)
	_, err = svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors"}`))
	status, scimType := scimStatus(err)
	assert.Equal(t, 409, status)
	assert.Equal(t, "uniqueness", scimType)
}

func TestGroupsAreFoundByNameAndListedWithoutMembersOnRequest(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	_, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","externalId":"00g1","members":[{"value":"kilgore"}]}`))
	require.NoError(t, err)
	_, err = svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"readers"}`))
	require.NoError(t, err)

	list, err := svc.ListGroups(ctx, `displayName eq "authors"`, 1, 0, true)
	require.NoError(t, err)
	require.Equal(t, 1, list.TotalResults)
	assert.Len(t, list.Resources[0].(apisv1.ScimGroup).Members, 1)

	list, err = svc.ListGroups(ctx, `externalId eq "00g1"`, 1, 0, false)
	require.NoError(t, err)
	require.Equal(t, 1, list.TotalResults)
	assert.Empty(t, list.Resources[0].(apisv1.ScimGroup).Members, "excludedAttributes=members")

	all, err := svc.ListGroups(ctx, "", 1, 0, true)
	require.NoError(t, err)
	assert.Equal(t, 2, all.TotalResults)

	_, err = svc.ListGroups(ctx, `members eq "kilgore"`, 1, 0, true)
	status, _ := scimStatus(err)
	assert.Equal(t, 400, status)
}

func TestReplacingAGroupSetsItsMembers(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","members":[{"value":"kilgore"}]}`))
	require.NoError(t, err)
	_, err = svc.ReplaceGroup(ctx, g.ID, scimGroupFrom(t, `{"displayName":"authors","members":[{"value":"eliot"}]}`))
	require.NoError(t, err)
	assert.Empty(t, groupsOf(t, svc, "kilgore"))
	assert.Equal(t, []string{"authors"}, groupsOf(t, svc, "eliot"))
}

func TestADeletedUserLeavesTheirGroups(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","members":[{"value":"kilgore"},{"value":"eliot"}]}`))
	require.NoError(t, err)
	require.NoError(t, svc.DeleteUser(ctx, "kilgore"))
	got, err := svc.GetGroup(ctx, g.ID, true)
	require.NoError(t, err)
	require.Len(t, got.Members, 1, "the provider no longer sees the deleted user")
	assert.Equal(t, "eliot", got.Members[0].Value)
}

// A sign-in replaces the groups the IdP sent at the last sign-in, never the ones SCIM gave.
func TestASignInKeepsTheGroupsSCIMGave(t *testing.T) {
	ctx := context.Background()
	s := newSignIns(t)
	s.withGroupMapping(t, adminGroup)
	first := s.ssoSignIn(t, "dev")
	first.ScimGroups = []string{"platform-admins"}
	first.Groups = []string{"dev", "platform-admins"}
	require.NoError(t, s.store.Put(ctx, first))

	u := s.ssoSignIn(t, "eu-devs")
	assert.Equal(t, []string{"eu-devs", "platform-admins"}, u.Groups)
	assert.Equal(t, []string{"eu-devs"}, u.SignInGroups)
	assert.Equal(t, []string{AdminRole}, u.UserRoles, "a SCIM group's platform roles hold through a sign-in")
}

func TestAUsersGroupsAreWhatTheIdPSaidAtSignInAndWhatSCIMSays(t *testing.T) {
	u := &model.User{Groups: []string{"dev", "ops"}}
	u.SetScimGroups([]string{"writers", "dev"})
	assert.Equal(t, []string{"dev", "ops"}, u.SignInGroups, "groups kept before SCIM came from sign-in")
	assert.Equal(t, []string{"dev", "ops", "writers"}, u.Groups)
	u.SetSignInGroups(nil)
	assert.Equal(t, []string{"dev", "writers"}, u.Groups)
	u.SetScimGroups(nil)
	assert.Empty(t, u.Groups)
}

// An admin may delete a user outside SCIM; their groups go on working without them.
func TestAGroupOutlivesAMemberDeletedOutsideSCIM(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","members":[{"value":"kilgore"},{"value":"eliot"}]}`))
	require.NoError(t, err)
	require.NoError(t, svc.Store.Delete(ctx, &model.User{Name: "eliot"}))

	got, err := svc.GetGroup(ctx, g.ID, true)
	require.NoError(t, err)
	require.Len(t, got.Members, 1, "the provider sees only members who are users")
	_, err = svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"add","path":"members","value":[{"value":"deployer-not"}]}]}`))
	status, _ := scimStatus(err)
	assert.Equal(t, 400, status, "a new member must still be a user")
	_, err = svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","path":"displayName","value":"writers"}]}`))
	require.NoError(t, err, "the deleted member does not block the group")
	assert.Equal(t, []string{"writers"}, groupsOf(t, svc, "kilgore"))
}

func TestSCIMNeverTakesAdminFromTheLastAdminWhoCanSignIn(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"admins","members":[{"value":"eliot"}]}`))
	require.NoError(t, err)
	require.Contains(t, storedUser(t, svc.Store, "eliot").UserRoles, model.RoleAdmin)

	refused := func(err error, how string) {
		t.Helper()
		status, scimType := scimStatus(err)
		assert.Equal(t, http.StatusBadRequest, status, how)
		assert.Equal(t, "mutability", scimType, how)
		assert.Contains(t, storedUser(t, svc.Store, "eliot").UserRoles, model.RoleAdmin, "eliot is still admin after %s", how)
		kept, err := svc.GetGroup(ctx, g.ID, true)
		require.NoError(t, err)
		assert.Len(t, kept.Members, 1, "and still in the group after %s", how)
	}
	_, err = svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"members[value eq \"eliot\"]"}]}`))
	refused(err, "a patch removing them")
	_, err = svc.ReplaceGroup(ctx, g.ID, scimGroupFrom(t, `{"displayName":"admins","members":[{"value":"kilgore"}]}`))
	refused(err, "a replace without them")
	refused(svc.DeleteGroup(ctx, g.ID), "deleting the group")

	require.NoError(t, svc.Store.Add(ctx, &model.User{Name: "admin", UserRoles: []string{model.RoleAdmin}}))
	_, err = svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"members[value eq \"eliot\"]"}]}`))
	require.NoError(t, err, "with another admin who can sign in, the group may let them go")
	assert.NotContains(t, storedUser(t, svc.Store, "eliot").UserRoles, model.RoleAdmin)
}

func TestLeavingTheLastGroupTakesAwayTheProjectRolesItGave(t *testing.T) {
	ctx := context.Background()
	svc, mapping := scimGroups(t)
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors","members":[{"value":"kilgore"}]}`))
	require.NoError(t, err)

	require.NoError(t, svc.DeleteGroup(ctx, g.ID))
	synced, ok := mapping.synced["kilgore"]
	assert.True(t, ok, "synced with no groups, so what authors gave is taken away")
	assert.Empty(t, synced)
}
