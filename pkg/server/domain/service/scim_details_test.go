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

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func storeDetails(t *testing.T, svc *scimServiceImpl, onDelete string, fields ...string) *apisv1.ScimSettingsResponse {
	t.Helper()
	got, err := svc.UpdateSettings(context.Background(), apisv1.ScimSettings{StoreDetails: len(fields) > 0, Fields: fields, OnDelete: onDelete})
	require.NoError(t, err)
	return got
}

// Personal details are kept only where an admin lets them be.
func TestSCIMKeepsNoPersonalDetailsByDefault(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	got, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)

	u := storedUser(t, store, got.ID)
	assert.Equal(t, "Eliot Rosewater", u.Alias, "the alias is what VelaUX shows, always kept")
	assert.Empty(t, u.GivenName+u.FamilyName+u.FormattedName+u.Title+u.Department)
	assert.Equal(t, "work", u.EmailType, "an email's type is not personal, so it is kept")

	assert.Nil(t, got.Name)
	assert.Empty(t, got.Title)
	assert.Nil(t, got.Enterprise)
	assert.Equal(t, "Eliot Rosewater", got.DisplayName)
}

func TestSCIMKeepsThePersonalDetailsSwitchedOn(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	storeDetails(t, svc, "", model.ScimFieldGivenName, model.ScimFieldTitle)
	got, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)

	u := storedUser(t, store, got.ID)
	assert.Equal(t, "Eliot", u.GivenName)
	assert.Equal(t, "Founder", u.Title)
	assert.Empty(t, u.FamilyName+u.Department, "only the fields switched on")
	require.NotNil(t, got.Name)
	assert.Equal(t, apisv1.ScimName{GivenName: "Eliot"}, *got.Name)
	assert.Equal(t, "Founder", got.Title)
	assert.Nil(t, got.Enterprise)

	storeDetails(t, svc, "", model.ScimFieldDepartment)
	got, err = svc.ReplaceUser(ctx, got.ID, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	require.NotNil(t, got.Enterprise)
	assert.Equal(t, "Foundation", got.Enterprise.Department)
	assert.Contains(t, got.Schemas, apisv1.ScimEnterpriseUserSchema)
}

func TestSCIMReturnsWhatItKeepsAsSent(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimUsers(t)
	storeDetails(t, svc, "", model.ScimFields...)
	in := scimUserFrom(t, `{"userName":"kilgore@example.com","displayName":"Kilgore","name":{"formatted":"Mr K. Trout","givenName":"Kilgore","familyName":"Trout"},
		"emails":[{"value":"kilgore@example.com","type":"home","primary":true}]}`)
	got, err := svc.CreateUser(ctx, in)
	require.NoError(t, err)
	assert.Equal(t, "Kilgore", got.DisplayName)
	assert.Equal(t, *in.Name, *got.Name)
	assert.Equal(t, "home", got.Emails[0].Type)

	got, err = svc.PatchUser(ctx, got.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"displayName"}]}`))
	require.NoError(t, err)
	assert.Empty(t, got.DisplayName, "a displayName removed is gone")
	got, err = svc.PatchUser(ctx, got.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","path":"title","value":"Writer"},
		{"op":"replace","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"Fiction"}]}`))
	require.NoError(t, err)
	assert.Equal(t, "Writer", got.Title)
	assert.Equal(t, "Fiction", got.Enterprise.Department)
	got, err = svc.PatchUser(ctx, got.ID, scimPatchFrom(t, `{"Operations":[{"op":"remove","path":"name"},{"op":"remove","path":"title"}]}`))
	require.NoError(t, err)
	assert.Nil(t, got.Name)
	assert.Empty(t, got.Title)
}

// An alias made from the name is no displayName, and an update that does not touch it leaves it.
func TestAnAliasFromTheNameStaysThroughOtherUpdates(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	got, err := svc.CreateUser(ctx, scimUserFrom(t, `{"userName":"kilgore@example.com","name":{"givenName":"Kilgore","familyName":"Trout"},
		"emails":[{"value":"kilgore@example.com","primary":true}]}`))
	require.NoError(t, err)
	assert.Empty(t, got.DisplayName)
	_, err = svc.PatchUser(ctx, got.ID, scimPatchFrom(t, `{"Operations":[{"op":"replace","path":"active","value":false}]}`))
	require.NoError(t, err)
	assert.Equal(t, "Kilgore Trout", storedUser(t, store, got.ID).Alias)
}

func TestSwitchingAPersonalDetailOffErasesIt(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	storeDetails(t, svc, "", model.ScimFieldTitle, model.ScimFieldGivenName)
	a, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
	require.NoError(t, err)
	b, err := svc.CreateUser(ctx, scimUserFrom(t, oktaCreate))
	require.NoError(t, err)
	settings, err := svc.GetSettings(ctx)
	require.NoError(t, err)
	assert.Equal(t, 1, settings.Held[model.ScimFieldTitle], "what the warning counts")
	assert.Equal(t, 2, settings.Held[model.ScimFieldGivenName])

	after := storeDetails(t, svc, "", model.ScimFieldGivenName)
	assert.Equal(t, map[string]int{model.ScimFieldTitle: 1}, after.Erased)
	assert.Empty(t, storedUser(t, store, a.ID).Title)
	assert.Equal(t, "Eliot", storedUser(t, store, a.ID).GivenName)

	after = storeDetails(t, svc, "")
	assert.Equal(t, map[string]int{model.ScimFieldGivenName: 2}, after.Erased, "the master switch off erases every field")
	assert.Empty(t, storedUser(t, store, b.ID).GivenName)
}

func TestSCIMSettingsAreChecked(t *testing.T) {
	svc, _ := scimUsers(t)
	for name, in := range map[string]apisv1.ScimSettings{
		"an unknown field":    {StoreDetails: true, Fields: []string{"phoneNumbers"}},
		"an unknown deletion": {OnDelete: "shred"},
	} {
		_, err := svc.UpdateSettings(context.Background(), in)
		assert.Equal(t, bcode.ErrScimSettingsInvalid, err, name)
	}
	got, err := svc.GetSettings(context.Background())
	require.NoError(t, err)
	assert.Equal(t, model.ScimOnDeleteClear, got.OnDelete, "deleting clears personal details unless set otherwise")
}

func TestWhatADeleteLeavesOfAUser(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		onDelete, alias, email, title string
		masked                        bool
	}{
		{onDelete: model.ScimOnDeleteKeep, alias: "Eliot Rosewater", email: "eliot@contoso.com", title: "Founder"},
		{onDelete: model.ScimOnDeleteClear, alias: "Eliot Rosewater", email: "eliot@contoso.com"},
		{onDelete: model.ScimOnDeleteMask, alias: "E*** R***", email: "e***@contoso.com", masked: true},
	} {
		svc, store := scimUsers(t)
		storeDetails(t, svc, c.onDelete, model.ScimFields...)
		got, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
		require.NoError(t, err)
		require.NoError(t, svc.DeleteUser(ctx, got.ID))
		u := storedUser(t, store, got.ID)
		assert.Equal(t, c.alias, u.Alias, c.onDelete)
		assert.Equal(t, c.email, u.Email, c.onDelete)
		assert.Equal(t, c.title, u.Title, c.onDelete)
		assert.Equal(t, c.masked, u.Masked, c.onDelete)
		assert.True(t, u.Disabled, c.onDelete)

		back, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
		require.NoError(t, err, c.onDelete)
		assert.Equal(t, got.ID, back.ID, "%s: the provider's externalId brings them back", c.onDelete)
		u = storedUser(t, store, got.ID)
		assert.Equal(t, "eliot@contoso.com", u.Email, c.onDelete)
		assert.Equal(t, "Founder", u.Title, c.onDelete)
		assert.False(t, u.Masked, c.onDelete)
	}
}

// Who a masked user was is not known, so they match no one and hold no email.
func TestAMaskedUserMatchesNoOne(t *testing.T) {
	ctx := context.Background()
	svc, _ := scimUsers(t)
	storeDetails(t, svc, model.ScimOnDeleteMask)
	in := `{"userName":"kilgore@example.com","emails":[{"value":"kilgore@example.com","primary":true}]}`
	first, err := svc.CreateUser(ctx, scimUserFrom(t, in))
	require.NoError(t, err)
	require.NoError(t, svc.DeleteUser(ctx, first.ID))
	second, err := svc.CreateUser(ctx, scimUserFrom(t, in))
	require.NoError(t, err, "no externalId to match by, so a new user")
	assert.NotEqual(t, first.ID, second.ID)
	other, err := svc.CreateUser(ctx, scimUserFrom(t, `{"userName":"k@example.com","emails":[{"value":"k***@example.com","primary":true}]}`))
	require.NoError(t, err, "a masked email is held by no one")
	assert.NotEqual(t, first.ID, other.ID)
}
