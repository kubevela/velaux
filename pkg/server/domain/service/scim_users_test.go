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
	"errors"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// Payloads as Okta and Entra ID send them.
const (
	oktaCreate = `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"userName":"kilgore.trout@example.com",
		"name":{"givenName":"Kilgore","familyName":"Trout"},
		"emails":[{"primary":true,"value":"kilgore.trout@example.com","type":"work"}],
		"displayName":"Kilgore Trout","locale":"en-US","externalId":"00u1abcd","groups":[],"password":"tralfamadore","active":true}`
	entraCreate = `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User","urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"],
		"externalId":"0a21f0f2-8d2a-4f8e-bf98-7363c4aed4ef","userName":"Eliot.Rosewater@contoso.onmicrosoft.com","active":true,
		"addresses":[{"primary":false,"type":"work","country":"US"}],"displayName":"Eliot Rosewater",
		"emails":[{"primary":true,"type":"work","value":"eliot@contoso.com"}],"meta":{"resourceType":"User"},
		"name":{"familyName":"Rosewater","givenName":"Eliot"},"title":"Founder",
		"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User":{"department":"Foundation"}}`
	entraDeactivate = `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Replace","path":"active","value":"False"}]}`
	entraReactivate = `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"Replace","path":"active","value":"True"}]}`
	entraUpdate     = `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[
		{"op":"Add","path":"displayName","value":"E. Rosewater"},
		{"op":"Replace","path":"emails[type eq \"work\"].value","value":"e.rosewater@contoso.com"},
		{"op":"Add","path":"title","value":"President"},
		{"op":"Replace","path":"name.givenName","value":"E."}]}`
	oktaDeactivate = `{"schemas":["urn:ietf:params:scim:api:messages:2.0:PatchOp"],"Operations":[{"op":"replace","value":{"active":false}}]}`
)

func scimUsers(t *testing.T) (*scimServiceImpl, datastore.DataStore) {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(context.Background(), datastore.Config{Database: "kubevela"}, cli)
	require.NoError(t, err)
	sys := systemInfoServiceImpl{Store: store}
	return &scimServiceImpl{Store: store, UserService: &userServiceImpl{Store: store, SysService: sys}, SystemInfoService: sys}, store
}

func scimUserFrom(t *testing.T, payload string) apisv1.ScimUser {
	t.Helper()
	var u apisv1.ScimUser
	require.NoError(t, json.Unmarshal([]byte(payload), &u))
	return u
}

func scimPatchFrom(t *testing.T, payload string) apisv1.ScimPatch {
	t.Helper()
	var p apisv1.ScimPatch
	require.NoError(t, json.Unmarshal([]byte(payload), &p))
	return p
}

func storedUser(t *testing.T, store datastore.DataStore, name string) *model.User {
	t.Helper()
	u := &model.User{Name: name}
	require.NoError(t, store.Get(context.Background(), u))
	return u
}

func scimStatus(err error) (int, string) {
	var e *ScimError
	if errors.As(err, &e) {
		return e.Status, e.ScimType
	}
	return 0, ""
}

func TestOktaCreatesAUserBeforeTheirFirstSignIn(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)

	created, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	assert.Regexp(t, `^scim-[0-9a-f]{12}$`, created.ID, "a VelaUX name is an id, not the person: who they are is in the alias and details")
	assert.Equal(t, "kilgore.trout@example.com", created.UserName)
	assert.Equal(t, "00u1abcd", created.ExternalID)
	assert.True(t, bool(*created.Active))
	assert.Equal(t, []string{apisv1.ScimUserSchema}, created.Schemas)
	assert.Equal(t, "User", created.Meta.ResourceType)

	u := storedUser(t, store, created.ID)
	assert.True(t, u.Provisioned)
	assert.Equal(t, "kilgore.trout@example.com", u.Email, "sign-in finds the user by this")
	assert.Equal(t, "Kilgore Trout", u.Alias)
	assert.Empty(t, u.Password, "the provider's password is not kept")

	got, err := svc.GetUser(ctx, created.ID)
	require.NoError(t, err)
	assert.Equal(t, created.UserName, got.UserName)

	list, err := svc.ListUsers(ctx, `userName eq "kilgore.trout@example.com"`, 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, list.TotalResults)
	assert.Equal(t, []string{apisv1.ScimListResponseSchema}, list.Schemas)
}

func TestEntraCreatesAUserWithItsOwnUserName(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	created, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	assert.Equal(t, "Eliot.Rosewater@contoso.onmicrosoft.com", created.UserName, "the userName is given back as sent")
	u := storedUser(t, store, created.ID)
	assert.Equal(t, "eliot@contoso.com", u.Email)
	assert.Equal(t, "0a21f0f2-8d2a-4f8e-bf98-7363c4aed4ef", u.ExternalID)

	list, err := svc.ListUsers(ctx, `externalId eq "0a21f0f2-8d2a-4f8e-bf98-7363c4aed4ef"`, 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, list.TotalResults)
}

func TestEveryProvisionedUserHasTheirOwnName(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimUsers(t)
	a, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	b, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	assert.NotEqual(t, a.ID, b.ID)
	assert.NotContains(t, a.ID+b.ID, "kilgore")
	assert.NotContains(t, a.ID+b.ID, "eliot")
}

func TestAUserWhoSignedInAlreadyIsTakenOverNotCopied(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "cicgcwl5ehbiyx", Email: "kilgore.trout@example.com", DexSub: "CiQ..."}))

	created, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	assert.Equal(t, "cicgcwl5ehbiyx", created.ID)
	assert.True(t, storedUser(t, store, "cicgcwl5ehbiyx").Provisioned)

	_, err = svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	status, scimType := scimStatus(err)
	assert.Equal(t, 409, status, "the provider manages that user already")
	assert.Equal(t, "uniqueness", scimType)
}

func TestDeactivatingEndsEverySessionAndReactivatingRestoresTheUser(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	eliot, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	before := storedUser(t, store, eliot.ID).TokenGeneration

	got, err := svc.PatchUser(ctx, eliot.ID, scimPatchFrom(t, entraDeactivate))
	require.NoError(t, err)
	assert.False(t, bool(*got.Active))
	u := storedUser(t, store, eliot.ID)
	assert.True(t, u.Disabled)
	assert.Greater(t, u.TokenGeneration, before, "every session ends")

	_, err = svc.PatchUser(ctx, eliot.ID, scimPatchFrom(t, entraDeactivate))
	assert.NoError(t, err, "deactivating twice is no error")
	_, err = svc.PatchUser(ctx, eliot.ID, scimPatchFrom(t, entraReactivate))
	require.NoError(t, err)
	assert.False(t, storedUser(t, store, eliot.ID).Disabled)
}

func TestOktaDeactivatesWithAPatchOfNoPath(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	kilgore, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	_, err = svc.PatchUser(ctx, kilgore.ID, scimPatchFrom(t, oktaDeactivate))
	require.NoError(t, err)
	assert.True(t, storedUser(t, store, kilgore.ID).Disabled)
}

func TestAPatchChangesWhatVelaUXKeepsAndPassesOverTheRest(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	eliot, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	got, err := svc.PatchUser(ctx, eliot.ID, scimPatchFrom(t, entraUpdate))
	require.NoError(t, err)
	u := storedUser(t, store, eliot.ID)
	assert.Equal(t, "E. Rosewater", u.Alias)
	assert.Equal(t, "e.rosewater@contoso.com", u.Email)
	assert.Equal(t, "e.rosewater@contoso.com", got.Emails[0].Value)
	assert.Equal(t, eliot.ID, got.ID, "a user's id never changes")
}

func TestOktaReplacesAUserWithPut(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	kilgore, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	put := scimUserFrom(t, oktaCreate)
	put.DisplayName = "K. Trout"
	off := apisv1.ScimBool(false)
	put.Active = &off
	got, err := svc.ReplaceUser(ctx, kilgore.ID, put)
	require.NoError(t, err)
	assert.Equal(t, "K. Trout", got.DisplayName)
	u := storedUser(t, store, kilgore.ID)
	assert.True(t, u.Disabled)
	assert.Equal(t, "K. Trout", u.Alias)
}

func TestDeletingAUserDisablesThemAndKeepsTheirHistory(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	kilgore, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	require.NoError(t, svc.DeleteUser(ctx, kilgore.ID))

	u := storedUser(t, store, kilgore.ID)
	assert.True(t, u.Disabled, "kept, disabled")
	_, err = svc.GetUser(ctx, kilgore.ID)
	status, _ := scimStatus(err)
	assert.Equal(t, 404, status, "gone, as far as the provider can tell")
	list, err := svc.ListUsers(ctx, `userName eq "kilgore.trout@example.com"`, 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 0, list.TotalResults)
	status, _ = scimStatus(svc.DeleteUser(ctx, kilgore.ID))
	assert.Equal(t, 404, status)

	back, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	assert.Equal(t, kilgore.ID, back.ID, "provisioned again, the same user returns")
	assert.False(t, storedUser(t, store, kilgore.ID).Disabled)
}

func TestListingPagesAndRefusesFiltersItCannotRead(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	for _, n := range []string{"ann", "bea", "cal"} {
		require.NoError(t, store.Add(ctx, &model.User{Name: n, Email: n + "@example.com", Provisioned: true}))
	}
	require.NoError(t, store.Add(ctx, &model.User{Name: "deployer", Service: true}))
	require.NoError(t, store.Add(ctx, &model.User{Name: "admin", Email: "admin@example.com"}))

	all, err := svc.ListUsers(ctx, "", 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 3, all.TotalResults, "service accounts are not people, and local users are not SCIM's")

	page, err := svc.ListUsers(ctx, "", 2, 1)
	require.NoError(t, err)
	assert.Equal(t, 3, page.TotalResults)
	assert.Equal(t, 2, page.StartIndex)
	assert.Equal(t, 1, page.ItemsPerPage)
	require.Len(t, page.Resources, 1)
	assert.Equal(t, "bea", page.Resources[0].(apisv1.ScimUser).ID)

	byEmail, err := svc.ListUsers(ctx, `emails.value eq "cal@example.com"`, 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, byEmail.TotalResults)

	for _, filter := range []string{`userName co "a"`, `userName eq "a" and active eq true`, `nonsense`} {
		_, err := svc.ListUsers(ctx, filter, 1, 0)
		status, scimType := scimStatus(err)
		assert.Equal(t, 400, status, filter)
		assert.Equal(t, "invalidFilter", scimType, filter)
	}
	_, err = svc.GetUser(ctx, "deployer")
	status, _ := scimStatus(err)
	assert.Equal(t, 404, status, "a service account is not a SCIM user")
}

func TestAUserNeedsAnEmailToSignIn(t *testing.T) {
	svc, _ := scimUsers(t)
	_, err := svc.CreateUser(context.Background(), apisv1.ScimUser{UserName: "kilgore"})
	status, scimType := scimStatus(err)
	assert.Equal(t, 400, status)
	assert.Equal(t, "invalidValue", scimType)
}

func TestAProvisionedUserGetsTheDefaultsOfAFirstSignIn(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	info, err := svc.SystemInfoService.Get(ctx)
	require.NoError(t, err)
	info.DexUserDefaultPlatformRoles = []string{"app-developer"}
	require.NoError(t, store.Put(ctx, info))
	kilgore, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	assert.Equal(t, []string{"app-developer"}, storedUser(t, store, kilgore.ID).UserRoles)
}

func TestTheLastAdminIsNotDeactivated(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	kilgore, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	u := storedUser(t, store, kilgore.ID)
	u.UserRoles = []string{model.RoleAdmin}
	u.Password = "set"
	require.NoError(t, store.Put(ctx, u))
	_, err = svc.PatchUser(ctx, kilgore.ID, scimPatchFrom(t, oktaDeactivate))
	status, _ := scimStatus(err)
	assert.Equal(t, 400, status)
	assert.False(t, storedUser(t, store, kilgore.ID).Disabled)
}

// Entra keeps a user's externalId whatever becomes of their email, so a user
// deleted after an email change comes back as themselves.
func TestAUserIsFoundByTheirExternalIDBeforeTheirEmail(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	eliot, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	_, err = svc.PatchUser(ctx, eliot.ID, scimPatchFrom(t, entraUpdate))
	require.NoError(t, err)
	require.NoError(t, svc.DeleteUser(ctx, eliot.ID))

	back, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	assert.Equal(t, eliot.ID, back.ID, "the same user, not a copy")
	assert.Equal(t, "eliot@contoso.com", storedUser(t, store, eliot.ID).Email, "with the email the provider sends now")
	all, err := svc.ListUsers(ctx, "", 1, 0)
	require.NoError(t, err)
	assert.Equal(t, 1, all.TotalResults)
}

// Sign-in finds a user by email, so no two users share one.
func TestTwoUsersNeverShareAnEmail(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimUsers(t)
	_, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	eliot, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	_, err = svc.PatchUser(ctx, eliot.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","path":"emails[type eq \"work\"].value","value":"Kilgore.Trout@example.com"}]}`))
	status, scimType := scimStatus(err)
	assert.Equal(t, 409, status)
	assert.Equal(t, "uniqueness", scimType)
}

func TestAUserSaysWhatSCIMManagesOfThem(t *testing.T) {
	base := convertUserBase(&model.User{Name: "kilgore", Provisioned: true, SignInGroups: []string{"dev"}, ScimGroups: []string{"authors"}, Groups: []string{"dev", "authors"}})
	assert.True(t, base.Provisioned)
	assert.Equal(t, []string{"dev"}, base.SignInGroups)
	assert.Equal(t, []string{"authors"}, base.ScimGroups)
}

// RFC 7644 3.5.2.2: removing a required attribute is a mutability error. A user is
// always active or not, so active cannot be removed either.
func TestRemovingARequiredAttributeIsAMutabilityError(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimUsers(t)
	u, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	for _, path := range []string{"userName", "emails", "active"} {
		_, err = svc.PatchUser(ctx, u.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"`+path+`"}]}`))
		status, scimType := scimStatus(err)
		assert.Equal(t, 400, status, path)
		assert.Equal(t, "mutability", scimType, path)
	}
	groups, _ := scimGroups(t)
	g, err := groups.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors"}`))
	require.NoError(t, err)
	_, err = groups.PatchGroup(ctx, g.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"displayName"}]}`))
	status, scimType := scimStatus(err)
	assert.Equal(t, 400, status)
	assert.Equal(t, "mutability", scimType)
}
