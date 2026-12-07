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
	"net/http"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/kubeapi"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// fzScimPeople are the users every SCIM fuzz store starts with: two
// provisioned, one local, one service account and one the provider deleted.
func fzScimPeople() []*model.User {
	return []*model.User{
		{Name: "scim-kilgore", Email: "kilgore.trout@example.com", ScimUserName: "kilgore.trout@example.com", ExternalID: "00u1abcd",
			Alias: "Kilgore Trout", GivenName: "Kilgore", FamilyName: "Trout", Provisioned: true, UserRoles: []string{"app-developer"}},
		{Name: "scim-eliot", Email: "eliot@contoso.com", ScimUserName: "Eliot.Rosewater@contoso.onmicrosoft.com",
			ExternalID: "0a21f0f2-8d2a-4f8e-bf98-7363c4aed4ef", Alias: "Eliot Rosewater", Title: "Founder", Department: "Foundation",
			Provisioned: true, UserRoles: []string{"admin"}},
		{Name: "admin", Email: "admin@example.com", UserRoles: []string{"admin"}},
		{Name: "ci-bot", Service: true, UserRoles: []string{"app-developer"}},
		{Name: "scim-gone", Email: "gone@example.com", Provisioned: true, ScimDeleted: true, Disabled: true},
	}
}

// fzScimGroups are the groups every SCIM fuzz store starts with.
func fzScimGroups() []*model.ScimGroup {
	return []*model.ScimGroup{
		{ID: "0011223344556677", DisplayName: "Engineering", ExternalID: "eng-ext", Members: []string{"scim-kilgore"}},
		{ID: "8899aabbccddeeff", DisplayName: "Ops", Members: []string{"scim-eliot", "scim-kilgore"}},
	}
}

// fzScimStore is a SCIM service over a fresh store holding fzScimPeople and fzScimGroups.
func fzScimStore(tb testing.TB) (*scimServiceImpl, datastore.DataStore) {
	tb.Helper()
	ctx := context.Background()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).Build()
	store, err := kubeapi.New(ctx, datastore.Config{Database: "kubevela"}, cli)
	require.NoError(tb, err)
	for _, u := range fzScimPeople() {
		require.NoError(tb, store.Add(ctx, u))
	}
	for _, g := range fzScimGroups() {
		require.NoError(tb, store.Add(ctx, g))
	}
	sys := systemInfoServiceImpl{Store: store}
	return &scimServiceImpl{Store: store, UserService: &userServiceImpl{Store: store, SysService: sys}, SystemInfoService: sys}, store
}

// fzScimFilters are filters as Okta and Entra ID send them, and near misses.
var fzScimFilters = []string{
	``,
	`userName eq "kilgore.trout@example.com"`,
	`userName eq "Eliot.Rosewater@contoso.onmicrosoft.com"`,
	`externalId eq "0a21f0f2-8d2a-4f8e-bf98-7363c4aed4ef"`,
	`id eq "scim-kilgore"`,
	`emails.value eq "ELIOT@contoso.com"`,
	`emails eq "admin@example.com"`,
	`displayName eq "Engineering"`,
	`displayName eq "Ops"`,
	`externalId eq "eng-ext"`,
	`id eq "0011223344556677"`,
	`userName Eq "a\"b"`,
	`userName eq "A"`,
	`userName eq "\x41"`,
	`userName eq "a\/b"`,
	`userName eq "unterminated`,
	`userName eq ""`,
	`userName eq "x" and id eq "y"`,
	`userName co "kilgore"`,
	`userName pr`,
	`emails[type eq "work"].value eq "x"`,
	`name.givenName eq "Kilgore"`,
	`id eq "ci-bot"`,
	`id eq "scim-gone"`,
	"\tuserName\neq\t\"x\"\n",
	`meta.lastModified gt "2011-05-13T04:42:34Z"`,
}

// fzInvalidFilter fails tb unless err is SCIM's 400 invalidFilter.
func fzInvalidFilter(tb testing.TB, err error, filter string) {
	tb.Helper()
	var se *ScimError
	require.True(tb, errors.As(err, &se), "filter %q: a refusal is a ScimError, got %T %v", filter, err, err)
	assert.Equal(tb, http.StatusBadRequest, se.Status, "filter %q", filter)
	assert.Equal(tb, "invalidFilter", se.ScimType, "filter %q", filter)
}

// FuzzScimUserFilter checks ListUsers either refuses a filter with 400
// invalidFilter or returns a subset of the people, each matching it.
func FuzzScimUserFilter(f *testing.F) {
	for _, s := range fzScimFilters {
		f.Add(s)
	}
	svc, _ := fzScimStore(f)
	ctx := context.Background()
	people := map[string]*model.User{}
	for _, u := range fzScimPeople() {
		if !u.Service && !u.ScimDeleted {
			people[u.Name] = u
		}
	}
	f.Fuzz(func(t *testing.T, filter string) {
		resp, err := svc.ListUsers(ctx, filter, 1, 0)
		if err != nil {
			fzInvalidFilter(t, err, filter)
			return
		}
		attr, value, perr := parseScimFilter(filter)
		require.NoError(t, perr, "ListUsers took filter %q that parseScimFilter refuses", filter)
		require.LessOrEqual(t, resp.TotalResults, len(people))
		require.Len(t, resp.Resources, resp.TotalResults)
		seen := map[string]bool{}
		for _, r := range resp.Resources {
			got := r.(apisv1.ScimUser)
			u, ok := people[got.ID]
			require.True(t, ok, "filter %q returned %q, who is not among the people", filter, got.ID)
			require.False(t, seen[got.ID], "filter %q returned %q twice", filter, got.ID)
			seen[got.ID] = true
			switch attr {
			case "username":
				assert.True(t, strings.EqualFold(scimUserName(u), value))
			case "externalid":
				assert.Equal(t, value, u.ExternalID)
			case "id":
				assert.Equal(t, value, u.Name)
			case "emails", "emails.value":
				assert.True(t, strings.EqualFold(u.Email, value))
			}
		}
	})
}

// FuzzScimGroupFilter checks ListGroups either refuses a filter with 400
// invalidFilter or returns a subset of the groups, each matching it.
func FuzzScimGroupFilter(f *testing.F) {
	for _, s := range fzScimFilters {
		f.Add(s)
	}
	svc, _ := fzScimStore(f)
	ctx := context.Background()
	groups := map[string]*model.ScimGroup{}
	for _, g := range fzScimGroups() {
		groups[g.ID] = g
	}
	f.Fuzz(func(t *testing.T, filter string) {
		resp, err := svc.ListGroups(ctx, filter, 1, 0, false)
		if err != nil {
			fzInvalidFilter(t, err, filter)
			return
		}
		attr, value, _ := parseScimFilter(filter)
		require.LessOrEqual(t, resp.TotalResults, len(groups))
		seen := map[string]bool{}
		for _, r := range resp.Resources {
			got := r.(apisv1.ScimGroup)
			g, ok := groups[got.ID]
			require.True(t, ok, "filter %q returned group %q, which is not one", filter, got.ID)
			require.False(t, seen[got.ID])
			seen[got.ID] = true
			assert.Empty(t, got.Members, "members are left out unless asked for")
			switch attr {
			case "displayname":
				assert.True(t, strings.EqualFold(g.DisplayName, value))
			case "externalid":
				assert.Equal(t, value, g.ExternalID)
			case "id":
				assert.Equal(t, value, g.ID)
			}
		}
	})
}

// FuzzScimFilterValue checks a value written as a JSON string, as providers
// send it, is the value the filter matches on.
func FuzzScimFilterValue(f *testing.F) {
	for _, s := range []string{"kilgore.trout@example.com", `a"b`, `a\b`, "<&>", "tab\there", "é", "\x00", "line\nbreak", " "} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, value string) {
		if !utf8.ValidString(value) {
			return
		}
		quoted, err := json.Marshal(value)
		require.NoError(t, err)
		attr, got, err := parseScimFilter(`userName eq ` + string(quoted))
		require.NoError(t, err)
		assert.Equal(t, "username", attr)
		assert.Equal(t, value, got)
	})
}

// fzScimPatches are PATCH bodies as Okta and Entra ID send them, and near misses.
var fzScimPatches = []string{
	entraUpdate,
	entraDeactivate,
	entraReactivate,
	oktaDeactivate,
	`{"Operations":[{"op":"replace","value":{"userName":"new@example.com","name":{"givenName":"K"},"active":true}}]}`,
	`{"Operations":[{"op":"replace","value":{"id":"root","schemas":[],"meta":{}}}]}`,
	`{"Operations":[{"op":"add","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User:department","value":"Sales"}]}`,
	`{"Operations":[{"op":"remove","path":"urn:ietf:params:scim:schemas:extension:enterprise:2.0:User"}]}`,
	`{"Operations":[{"op":"replace","path":"emails","value":[{"value":"kilgore.trout@example.com","primary":true}]}]}`,
	`{"Operations":[{"op":"replace","path":"emails[primary eq true].value","value":""}]}`,
	`{"Operations":[{"op":"replace","path":"emails.value","value":7}]}`,
	`{"Operations":[{"op":"remove","path":"userName"}]}`,
	`{"Operations":[{"op":"remove","path":"active"}]}`,
	`{"Operations":[{"op":"remove"}]}`,
	`{"Operations":[{"op":"move","path":"title"}]}`,
	`{"Operations":[{"op":"replace","path":"name","value":null}]}`,
	`{"Operations":[{"op":"replace","value":{"":{"":{"":"x"}}}}]}`,
	`{"Operations":[{"op":"replace","path":"roles","value":["admin"]}]}`,
	`{"Operations":[{"op":"replace","path":"id","value":"admin"}]}`,
	`{"Operations":[{"op":"add","path":"members","value":[{"value":"admin"}]}]}`,
	`{"Operations":[{"op":"remove","path":"members[value eq \"scim-kilgore\"]"}]}`,
	`{"Operations":[{"op":"replace","path":"displayName","value":"Ops"}]}`,
	`{"Operations":[{"op":"remove","path":"displayName"}]}`,
	`{"Operations":[{"op":"replace","path":"externalId","value":{"a":1}}]}`,
}

// fzClientError fails tb unless err is a ScimError with a 4xx status.
func fzClientError(tb testing.TB, err error, input string) {
	tb.Helper()
	var se *ScimError
	require.True(tb, errors.As(err, &se), "input %q: a refusal is a ScimError, got %T %v", input, err, err)
	assert.GreaterOrEqual(tb, se.Status, 400, "input %q", input)
	assert.Less(tb, se.Status, 500, "input %q", input)
}

// FuzzApplyScimUserOp checks one PATCH operation never panics, is refused
// only with a 4xx ScimError, and never touches the user's id.
func FuzzApplyScimUserOp(f *testing.F) {
	for _, body := range fzScimPatches {
		var p apisv1.ScimPatch
		if json.Unmarshal([]byte(body), &p) == nil {
			for _, op := range p.Operations {
				f.Add(op.Op, op.Path, []byte(op.Value))
			}
		}
	}
	f.Add("Replace", `emails[type eq "work"].value`, []byte(`"e@x.com"`))
	f.Add("add", `emails[type eq "home"].value`, []byte(`"e@x.com"`))
	f.Fuzz(func(t *testing.T, op, path string, value []byte) {
		in := toScimUser(fzScimPeople()[1])
		err := applyScimUserOp(&in, apisv1.ScimPatchOp{Op: op, Path: path, Value: value})
		if err != nil {
			fzClientError(t, err, op+" "+path+" "+string(value))
			return
		}
		assert.Equal(t, "scim-eliot", in.ID)
	})
}

// FuzzScimPatchUser checks a whole PATCH, saved, is refused only with a 4xx
// ScimError and never changes the user's name, Provisioned, Service or roles.
func FuzzScimPatchUser(f *testing.F) {
	for _, body := range fzScimPatches {
		f.Add(body)
	}
	ctx := context.Background()
	f.Fuzz(func(t *testing.T, body string) {
		var patch apisv1.ScimPatch
		if json.Unmarshal([]byte(body), &patch) != nil {
			return
		}
		svc, store := fzScimStore(t)
		for _, before := range fzScimPeople() {
			if before.Service || before.ScimDeleted || !before.Provisioned {
				continue
			}
			out, err := svc.PatchUser(ctx, before.Name, patch)
			if err != nil {
				fzClientError(t, err, body)
			} else {
				assert.Equal(t, before.Name, out.ID)
			}
			after := &model.User{Name: before.Name}
			require.NoError(t, store.Get(ctx, after))
			assert.Equal(t, before.Provisioned, after.Provisioned, "body %q", body)
			assert.Equal(t, before.Service, after.Service, "body %q", body)
			assert.ElementsMatch(t, before.UserRoles, after.UserRoles, "body %q", body)
		}
	})
}

// FuzzApplyScimGroupOp checks one group PATCH operation never panics and is
// refused only with a 4xx ScimError.
func FuzzApplyScimGroupOp(f *testing.F) {
	for _, body := range fzScimPatches {
		var p apisv1.ScimPatch
		if json.Unmarshal([]byte(body), &p) == nil {
			for _, op := range p.Operations {
				f.Add(op.Op, op.Path, []byte(op.Value))
			}
		}
	}
	f.Add("remove", `members[value eq "a"]`, []byte(nil))
	f.Add("Remove", `Members[ VALUE EQ "a" ]`, []byte(`[]`))
	f.Fuzz(func(t *testing.T, op, path string, value []byte) {
		name, externalID, members := "Ops", "", []string{"scim-eliot", "scim-kilgore"}
		err := applyScimGroupOp(&name, &externalID, &members, apisv1.ScimPatchOp{Op: op, Path: path, Value: value})
		if err != nil {
			fzClientError(t, err, op+" "+path+" "+string(value))
		}
	})
}

// FuzzScimPatchGroup checks a whole group PATCH, saved, is refused only with
// a 4xx ScimError, keeps the group's id, and leaves it only users who are
// people here.
func FuzzScimPatchGroup(f *testing.F) {
	for _, body := range fzScimPatches {
		f.Add(body)
	}
	ctx := context.Background()
	people := map[string]bool{}
	for _, u := range fzScimPeople() {
		people[u.Name] = !u.Service && !u.ScimDeleted
	}
	f.Fuzz(func(t *testing.T, body string) {
		var patch apisv1.ScimPatch
		if json.Unmarshal([]byte(body), &patch) != nil {
			return
		}
		svc, store := fzScimStore(t)
		g := fzScimGroups()[1]
		out, err := svc.PatchGroup(ctx, g.ID, patch)
		if err != nil {
			fzClientError(t, err, body)
			return
		}
		assert.Equal(t, g.ID, out.ID)
		after := &model.ScimGroup{ID: g.ID}
		require.NoError(t, store.Get(ctx, after))
		assert.NotEmpty(t, strings.TrimSpace(after.DisplayName))
		for _, m := range after.Members {
			assert.True(t, people[m], "body %q left %q in the group", body, m)
		}
		assert.True(t, slices.IsSorted(after.Members))
		for _, u := range fzScimPeople() {
			now := &model.User{Name: u.Name}
			require.NoError(t, store.Get(ctx, now))
			assert.Equal(t, u.Provisioned, now.Provisioned)
			assert.Equal(t, u.Service, now.Service)
		}
	})
}

// TestScimPatchKeepsLocalUsersLocal holds SCIM off a user VelaUX made, not the
// provider: a PATCH by their name neither provisions them nor changes their email.
func TestScimPatchKeepsLocalUsersLocal(t *testing.T) {
	svc, store := fzScimStore(t)
	ctx := context.Background()
	var patch apisv1.ScimPatch
	require.NoError(t, json.Unmarshal([]byte(`{"Operations":[{"op":"replace","path":"emails[type eq \"work\"].value","value":"someone@example.com"}]}`), &patch))
	_, err := svc.PatchUser(ctx, "admin", patch)
	after := &model.User{Name: "admin"}
	require.NoError(t, store.Get(ctx, after))
	assert.Error(t, err, "a local user is not the provider's to patch")
	assert.False(t, after.Provisioned)
	assert.Equal(t, "admin@example.com", after.Email)
}

// TestScimGroupMemberWithoutValue holds a member with no value, in a group
// PATCH, create or replace, to a 400.
func TestScimGroupMemberWithoutValue(t *testing.T) {
	svc, _ := fzScimStore(t)
	ctx := context.Background()
	var patch apisv1.ScimPatch
	require.NoError(t, json.Unmarshal([]byte(`{"Operations":[{"op":"Add","path":"members","value":[{}]}]}`), &patch))
	_, err := svc.PatchGroup(ctx, fzScimGroups()[1].ID, patch)
	fzClientError(t, err, "patch")
	_, err = svc.CreateGroup(ctx, apisv1.ScimGroup{DisplayName: "Sales", Members: []apisv1.ScimMember{{Value: ""}}})
	fzClientError(t, err, "create")
}
