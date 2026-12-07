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

package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// oneScimSecret takes only the token it holds.
type oneScimSecret struct {
	service.ScimSecretService
	token string
	from  *string
}

func (o oneScimSecret) VerifyScimSecret(_ context.Context, token, from string) (*model.ScimSecret, error) {
	if token != o.token {
		return nil, bcode.ErrScimSecretInvalid
	}
	if o.from != nil {
		*o.from = from
	}
	return &model.ScimSecret{ID: "abc"}, nil
}

const scimToken = "vsc_abc_0123"

func scimCall(t *testing.T, secrets service.ScimSecretService, authorization string) *httptest.ResponseRecorder {
	t.Helper()
	container := restful.NewContainer()
	container.Add((&scim{ScimSecretService: secrets}).GetWebServiceRoute())
	req := httptest.NewRequest(http.MethodGet, "/scim/v2/ServiceProviderConfig", nil)
	req.Header.Set("Accept", "application/scim+json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	container.ServeHTTP(rec, req)
	return rec
}

func TestScimTakesOnlyALiveScimSecret(t *testing.T) {
	var from string
	secrets := oneScimSecret{token: scimToken, from: &from}
	for name, authorization := range map[string]string{
		"no token":         "",
		"not a bearer":     "Basic " + scimToken,
		"a session token":  "Bearer " + accessToken(t, "admin", time.Now().Add(time.Hour)),
		"a service key":    "Bearer vsk_abc_0123",
		"a revoked secret": "Bearer vsc_gone_0123",
	} {
		rec := scimCall(t, secrets, authorization)
		assert.Equal(t, http.StatusUnauthorized, rec.Code, name)
		assert.Equal(t, "application/scim+json", rec.Header().Get("Content-Type"), name)
		var body map[string]interface{}
		require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &body), name)
		assert.Equal(t, []interface{}{"urn:ietf:params:scim:api:messages:2.0:Error"}, body["schemas"], name)
		assert.Equal(t, "401", body["status"], "SCIM sends the status as a string: "+name)
	}

	rec := scimCall(t, secrets, "Bearer "+scimToken)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, "application/scim+json", rec.Header().Get("Content-Type"))
	var config map[string]interface{}
	require.NoError(t, json.Unmarshal(rec.Body.Bytes(), &config))
	assert.Equal(t, []interface{}{"urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"}, config["schemas"])
	assert.Equal(t, "192.0.2.1", from, "the caller's address is recorded with the use")
}

func TestScimWithNoSecretServiceRefusesEverything(t *testing.T) {
	rec := scimCall(t, nil, "Bearer "+scimToken)
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
}

func TestAScimSecretIsRefusedOutsideScim(t *testing.T) {
	withSessions(t, parsingSessions{})
	req := httptest.NewRequest(http.MethodGet, "/api/v1/auth/user_info", nil)
	req.Header.Set("Authorization", "Bearer "+scimToken)
	rec := httptest.NewRecorder()
	assert.False(t, authTokenCheck(req, rec))
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	assert.Contains(t, rec.Body.String(), "32006")
}

func TestScimSecretRoutesAreSystemSettings(t *testing.T) {
	withSessions(t, parsingSessions{})
	ws := (&scimSecret{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodGet, "/api/v1/scim_secrets"))
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodPost, "/api/v1/scim_secrets"))
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodDelete, "/api/v1/scim_secrets/abc"))
}

func TestScimIsServedOnAPortalAndAHub(t *testing.T) {
	assert.Contains(t, GetAPIPrefix(), "/scim/v2")
	for _, mode := range []string{"portal", "hub"} {
		InitAPIBean(mode)
		var endpoint, secrets bool
		for _, api := range GetRegisteredAPI() {
			switch api.(type) {
			case *scim:
				endpoint = true
			case *scimSecret:
				secrets = true
			}
		}
		assert.True(t, endpoint, "the SCIM endpoint, on a "+mode)
		assert.True(t, secrets, "the SCIM secrets, on a "+mode)
	}
	InitAPIBean("hub")
}

// fakeScimUsers answers as a provider-facing user store would, recording what it was asked.
type fakeScimUsers struct {
	service.ScimService
	asked []string
}

func (f *fakeScimUsers) ListUsers(_ context.Context, filter string, startIndex, count int) (*apis.ScimListResponse, error) {
	f.asked = append(f.asked, fmt.Sprintf("list %s %d %d", filter, startIndex, count))
	if filter == "bad" {
		return nil, &service.ScimError{Status: 400, ScimType: "invalidFilter", Detail: "no"}
	}
	return &apis.ScimListResponse{Schemas: []string{apis.ScimListResponseSchema}, Resources: []interface{}{}}, nil
}

func (f *fakeScimUsers) CreateUser(_ context.Context, in apis.ScimUser) (*apis.ScimUser, error) {
	f.asked = append(f.asked, "create "+in.UserName+" "+fmt.Sprint(in.Active != nil && bool(*in.Active)))
	in.ID = "kilgore"
	return &in, nil
}

func (f *fakeScimUsers) GetUser(_ context.Context, id string) (*apis.ScimUser, error) {
	return nil, &service.ScimError{Status: 404, Detail: "user " + id + " not found"}
}

func (f *fakeScimUsers) PatchUser(_ context.Context, id string, p apis.ScimPatch) (*apis.ScimUser, error) {
	f.asked = append(f.asked, fmt.Sprintf("patch %s %d", id, len(p.Operations)))
	return &apis.ScimUser{ID: id}, nil
}

func (f *fakeScimUsers) Settings(context.Context) (model.ScimSettings, error) {
	return model.ScimSettings{}, nil
}

func (f *fakeScimUsers) DeleteUser(_ context.Context, id string) error {
	f.asked = append(f.asked, "delete "+id)
	return nil
}

func scimDo(t *testing.T, users service.ScimService, method, path, body string) *httptest.ResponseRecorder {
	t.Helper()
	container := restful.NewContainer()
	container.Add((&scim{ScimSecretService: oneScimSecret{token: scimToken}, ScimService: users}).GetWebServiceRoute())
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Authorization", "Bearer "+scimToken)
	if body != "" {
		req.Header.Set("Content-Type", "application/scim+json")
	}
	rec := httptest.NewRecorder()
	container.ServiceErrorHandler(ServiceErrors)
	container.ServeHTTP(rec, req)
	return rec
}

func TestScimUserRoutes(t *testing.T) {
	users := &fakeScimUsers{}
	rec := scimDo(t, users, http.MethodPost, "/scim/v2/Users", `{"userName":"kilgore@example.com","active":"True"}`)
	assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "application/scim+json", rec.Header().Get("Content-Type"))
	assert.Equal(t, "/scim/v2/Users/kilgore", rec.Header().Get("Location"))

	rec = scimDo(t, users, http.MethodGet, `/scim/v2/Users?filter=userName+eq+%22kilgore%40example.com%22&startIndex=3&count=10`, "")
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = scimDo(t, users, http.MethodGet, "/scim/v2/Users?filter=bad", "")
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), `"scimType":"invalidFilter"`)

	rec = scimDo(t, users, http.MethodGet, "/scim/v2/Users/nobody", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"404"`)

	rec = scimDo(t, users, http.MethodPatch, "/scim/v2/Users/kilgore", `{"Operations":[{"op":"replace","path":"active","value":false}]}`)
	assert.Equal(t, http.StatusOK, rec.Code)

	rec = scimDo(t, users, http.MethodDelete, "/scim/v2/Users/kilgore", "")
	assert.Equal(t, http.StatusNoContent, rec.Code)

	rec = scimDo(t, users, http.MethodPost, "/scim/v2/Users", `{"userName":`)
	assert.Equal(t, http.StatusBadRequest, rec.Code, "a body that is not JSON")
	assert.Contains(t, rec.Body.String(), `"scimType":"invalidSyntax"`)

	assert.Equal(t, []string{
		"create kilgore@example.com true",
		`list userName eq "kilgore@example.com" 3 10`,
		"list bad 1 0",
		"patch kilgore 1",
		"delete kilgore",
	}, users.asked)
}

func TestScimDescribesItself(t *testing.T) {
	for path, want := range map[string]string{
		"/scim/v2/ResourceTypes":      `"endpoint":"/Users"`,
		"/scim/v2/ResourceTypes/User": `"schema":"urn:ietf:params:scim:schemas:core:2.0:User"`,
		"/scim/v2/Schemas":            `"id":"urn:ietf:params:scim:schemas:core:2.0:User"`,
		"/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:User": `"name":"userName"`,
	} {
		rec := scimDo(t, &fakeScimUsers{}, http.MethodGet, path, "")
		assert.Equal(t, http.StatusOK, rec.Code, path)
		assert.Contains(t, rec.Body.String(), want, path)
	}
	rec := scimDo(t, &fakeScimUsers{}, http.MethodGet, "/scim/v2/ResourceTypes/Widget", "")
	assert.Equal(t, http.StatusNotFound, rec.Code)
}

// A client learns from the schema that a member is a User, so it sends a user's id.
func TestScimSaysAGroupMemberIsAUser(t *testing.T) {
	rec := scimDo(t, &fakeScimUsers{}, http.MethodGet, "/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:Group", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"referenceTypes":["User"]`)
}

func TestScimAnswersAnUnknownPathWithAScimError(t *testing.T) {
	for _, method := range []string{http.MethodGet, http.MethodPost, http.MethodDelete} {
		body := ""
		if method == http.MethodPost {
			body = "{}"
		}
		rec := scimDo(t, &fakeScimUsers{}, method, "/scim/v2/Widgets/1", body)
		assert.Equal(t, http.StatusNotFound, rec.Code, method)
		assert.Equal(t, "application/scim+json", rec.Header().Get("Content-Type"), method)
		assert.Contains(t, rec.Body.String(), `"urn:ietf:params:scim:api:messages:2.0:Error"`, method)
	}
	for _, path := range []string{"/scim/v2/Schemas", "/scim/v2/ResourceTypes/Group", "/scim/v2/ServiceProviderConfig"} {
		rec := scimDo(t, &fakeScimUsers{}, http.MethodPut, path, "{}")
		assert.Equal(t, http.StatusMethodNotAllowed, rec.Code, path)
		assert.Contains(t, rec.Body.String(), `"status":"405"`, path)
	}
}

func TestOnlyScimAnswersWithScimErrors(t *testing.T) {
	container := restful.NewContainer()
	ws := new(restful.WebService)
	ws.Path("/api/v1/things").Route(ws.GET("").To(func(_ *restful.Request, res *restful.Response) {}))
	container.Add(ws)
	container.ServiceErrorHandler(ServiceErrors)
	for method, path := range map[string]string{http.MethodGet: "/api/v1/things/nothing", http.MethodPut: "/api/v1/things"} {
		rec := httptest.NewRecorder()
		container.ServeHTTP(rec, httptest.NewRequest(method, path, nil))
		assert.GreaterOrEqual(t, rec.Code, 400, path)
		assert.NotContains(t, rec.Body.String(), "scim", path)
	}
}

func (f *fakeScimUsers) ListGroups(_ context.Context, filter string, startIndex, count int, withMembers bool) (*apis.ScimListResponse, error) {
	f.asked = append(f.asked, fmt.Sprintf("groups %s %d %d %v", filter, startIndex, count, withMembers))
	return &apis.ScimListResponse{Schemas: []string{apis.ScimListResponseSchema}, Resources: []interface{}{}}, nil
}

func (f *fakeScimUsers) GetGroup(_ context.Context, id string, withMembers bool) (*apis.ScimGroup, error) {
	f.asked = append(f.asked, fmt.Sprintf("group %s %v", id, withMembers))
	return &apis.ScimGroup{ID: id}, nil
}

func (f *fakeScimUsers) CreateGroup(_ context.Context, in apis.ScimGroup) (*apis.ScimGroup, error) {
	f.asked = append(f.asked, fmt.Sprintf("create group %s %d", in.DisplayName, len(in.Members)))
	in.ID = "g1"
	return &in, nil
}

func (f *fakeScimUsers) PatchGroup(_ context.Context, id string, p apis.ScimPatch) (*apis.ScimGroup, error) {
	f.asked = append(f.asked, fmt.Sprintf("patch group %s %d", id, len(p.Operations)))
	return &apis.ScimGroup{ID: id}, nil
}

func (f *fakeScimUsers) DeleteGroup(_ context.Context, id string) error {
	f.asked = append(f.asked, "delete group "+id)
	return nil
}

func TestScimGroupRoutes(t *testing.T) {
	groups := &fakeScimUsers{}
	rec := scimDo(t, groups, http.MethodPost, "/scim/v2/Groups", `{"displayName":"authors","members":[{"value":"kilgore"}]}`)
	assert.Equal(t, http.StatusCreated, rec.Code, rec.Body.String())
	assert.Equal(t, "/scim/v2/Groups/g1", rec.Header().Get("Location"))
	rec = scimDo(t, groups, http.MethodGet, "/scim/v2/Groups?filter=displayName+eq+%22authors%22&excludedAttributes=members", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	rec = scimDo(t, groups, http.MethodGet, "/scim/v2/Groups/g1", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	rec = scimDo(t, groups, http.MethodGet, "/scim/v2/Groups/g1?excludedAttributes=members", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	rec = scimDo(t, groups, http.MethodPatch, "/scim/v2/Groups/g1", `{"Operations":[{"op":"Add","path":"members","value":[{"value":"eliot"}]}]}`)
	assert.Equal(t, http.StatusNoContent, rec.Code, "a group PATCH answers with no body, as Entra and Okta take")
	rec = scimDo(t, groups, http.MethodDelete, "/scim/v2/Groups/g1", "")
	assert.Equal(t, http.StatusNoContent, rec.Code)
	assert.Equal(t, []string{
		"create group authors 1",
		`groups displayName eq "authors" 1 0 false`,
		"group g1 true",
		"group g1 false",
		"patch group g1 1",
		"delete group g1",
	}, groups.asked)

	rec = scimDo(t, groups, http.MethodGet, "/scim/v2/ResourceTypes/Group", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"endpoint":"/Groups"`)
	rec = scimDo(t, groups, http.MethodGet, "/scim/v2/Schemas/"+apis.ScimGroupSchema, "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"name":"members"`)
}

func kilgoreScim() *apis.ScimUser {
	active := apis.ScimBool(true)
	return &apis.ScimUser{
		Schemas: []string{apis.ScimUserSchema}, ID: "kilgore", UserName: "kilgore@example.com", DisplayName: "Kilgore Trout",
		Name:   &apis.ScimName{GivenName: "Kilgore", FamilyName: "Trout"},
		Emails: []apis.ScimEmail{{Value: "kilgore@example.com", Primary: true}}, Active: &active,
	}
}

func keysOf(m map[string]interface{}) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// RFC 7644 3.4.2.5: attributes overrides what a resource returns, excludedAttributes takes from it; id and schemas stay.
func TestScimReturnsTheAttributesAsked(t *testing.T) {
	for name, c := range map[string]struct {
		attributes, excluded string
		want                 []string
		wantName             []string
	}{
		"attributes":                {attributes: "userName, emails", want: []string{"emails", "id", "schemas", "userName"}},
		"a sub-attribute":           {attributes: "name.givenName", want: []string{"id", "name", "schemas"}, wantName: []string{"givenName"}},
		"any case, with its URN":    {attributes: "urn:ietf:params:scim:schemas:core:2.0:User:USERNAME", want: []string{"id", "schemas", "userName"}},
		"excluded":                  {excluded: "emails,name.familyName,id", want: []string{"active", "displayName", "id", "name", "schemas", "userName"}, wantName: []string{"givenName"}},
		"attributes wins over both": {attributes: "displayName", excluded: "displayName", want: []string{"displayName", "id", "schemas"}},
	} {
		got, err := projectScim(kilgoreScim(), c.attributes, c.excluded)
		require.NoError(t, err, name)
		m := got.(map[string]interface{})
		assert.Equal(t, c.want, keysOf(m), name)
		if c.wantName != nil {
			assert.Equal(t, c.wantName, keysOf(m["name"].(map[string]interface{})), name)
		}
	}
	same, err := projectScim(kilgoreScim(), "", "")
	require.NoError(t, err)
	assert.Equal(t, kilgoreScim(), same, "with nothing asked, the response is as it was")
}

type oneScimUser struct{ fakeScimUsers }

func (oneScimUser) GetUser(context.Context, string) (*apis.ScimUser, error) {
	return kilgoreScim(), nil
}
func (oneScimUser) ListUsers(context.Context, string, int, int) (*apis.ScimListResponse, error) {
	return &apis.ScimListResponse{Schemas: []string{apis.ScimListResponseSchema}, TotalResults: 1, StartIndex: 1, ItemsPerPage: 1, Resources: []interface{}{kilgoreScim()}}, nil
}

func TestScimReadsReturnTheAttributesAsked(t *testing.T) {
	rec := scimDo(t, &oneScimUser{}, http.MethodGet, "/scim/v2/Users/kilgore?attributes=userName", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"id":"kilgore","userName":"kilgore@example.com"}`, rec.Body.String())

	rec = scimDo(t, &oneScimUser{}, http.MethodGet, "/scim/v2/Users?excludedAttributes=emails,name,active,displayName", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.JSONEq(t, `{"schemas":["urn:ietf:params:scim:api:messages:2.0:ListResponse"],"totalResults":1,"startIndex":1,"itemsPerPage":1,
		"Resources":[{"schemas":["urn:ietf:params:scim:schemas:core:2.0:User"],"id":"kilgore","userName":"kilgore@example.com"}]}`, rec.Body.String())
}

// settingsScimUsers keeps the settings it is given.
type settingsScimUsers struct {
	oneScimUser
	set model.ScimSettings
}

func (f *settingsScimUsers) Settings(context.Context) (model.ScimSettings, error) { return f.set, nil }

func (f *settingsScimUsers) ListUsers(_ context.Context, filter string, startIndex, count int) (*apis.ScimListResponse, error) {
	f.asked = append(f.asked, fmt.Sprintf("list %s %d %d", filter, startIndex, count))
	return f.oneScimUser.ListUsers(context.Background(), filter, startIndex, count)
}

func (f *settingsScimUsers) ListGroups(_ context.Context, filter string, startIndex, count int, withMembers bool) (*apis.ScimListResponse, error) {
	f.asked = append(f.asked, fmt.Sprintf("groups %s %d %d %v", filter, startIndex, count, withMembers))
	return &apis.ScimListResponse{Schemas: []string{apis.ScimListResponseSchema}, Resources: []interface{}{}}, nil
}

// The schema says what SCIM keeps, so a provider sends nothing it would drop.
func TestScimSchemaFollowsTheSettings(t *testing.T) {
	users := &settingsScimUsers{}
	rec := scimDo(t, users, http.MethodGet, "/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:User", "")
	assert.Equal(t, http.StatusOK, rec.Code)
	for _, absent := range []string{`"name":"name"`, `"name":"title"`, `"name":"givenName"`} {
		assert.NotContains(t, rec.Body.String(), absent)
	}
	assert.Contains(t, rec.Body.String(), `"name":"type"`, "an email's type is always kept")
	rec = scimDo(t, users, http.MethodGet, "/scim/v2/Schemas", "")
	assert.NotContains(t, rec.Body.String(), apis.ScimEnterpriseUserSchema)
	rec = scimDo(t, users, http.MethodGet, "/scim/v2/ResourceTypes/User", "")
	assert.NotContains(t, rec.Body.String(), "schemaExtensions")

	users.set = model.ScimSettings{StoreDetails: true, Fields: []string{model.ScimFieldGivenName, model.ScimFieldTitle, model.ScimFieldDepartment}}
	rec = scimDo(t, users, http.MethodGet, "/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:User", "")
	for _, present := range []string{`"name":"name"`, `"name":"givenName"`, `"name":"title"`} {
		assert.Contains(t, rec.Body.String(), present)
	}
	assert.NotContains(t, rec.Body.String(), `"name":"familyName"`)
	rec = scimDo(t, users, http.MethodGet, "/scim/v2/Schemas/"+apis.ScimEnterpriseUserSchema, "")
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Contains(t, rec.Body.String(), `"name":"department"`)
	rec = scimDo(t, users, http.MethodGet, "/scim/v2/ResourceTypes/User", "")
	assert.Contains(t, rec.Body.String(), `"schemaExtensions":[{"required":false,"schema":"`+apis.ScimEnterpriseUserSchema+`"}]`)

	users.set.StoreDetails = false
	rec = scimDo(t, users, http.MethodGet, "/scim/v2/Schemas/urn:ietf:params:scim:schemas:core:2.0:User", "")
	assert.NotContains(t, rec.Body.String(), `"name":"title"`, "the master switch off keeps nothing")
}

// RFC 7644 3.4.3: a search as a body, to keep filters out of URLs.
func TestScimSearchesWithABody(t *testing.T) {
	users := &settingsScimUsers{}
	rec := scimDo(t, users, http.MethodPost, "/scim/v2/Users/.search",
		`{"schemas":["urn:ietf:params:scim:api:messages:2.0:SearchRequest"],"filter":"userName eq \"kilgore@example.com\"","startIndex":2,"count":5,"attributes":["userName"]}`)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Contains(t, rec.Body.String(), `"userName":"kilgore@example.com"`)
	assert.NotContains(t, rec.Body.String(), `"emails"`, "attributes applies")
	rec = scimDo(t, users, http.MethodPost, "/scim/v2/Groups/.search", `{"excludedAttributes":["members"]}`)
	assert.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	assert.Equal(t, []string{`list userName eq "kilgore@example.com" 2 5`, "groups  1 0 false"}, users.asked)

	rec = scimDo(t, users, http.MethodPost, "/scim/v2/.search", `{}`)
	assert.Equal(t, http.StatusNotImplemented, rec.Code, "a search across every resource type is not offered")
	assert.Contains(t, rec.Body.String(), `"status":"501"`)
	rec = scimDo(t, users, http.MethodPost, "/scim/v2/Users/.search", `{"filter":`)
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), `"scimType":"invalidSyntax"`)
}

func TestScimSettingsRoutesAreSystemSettings(t *testing.T) {
	withSessions(t, parsingSessions{})
	ws := (&scimSettings{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodGet, "/api/v1/scim_settings"))
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodPut, "/api/v1/scim_settings"))
}

// An extension's attribute is named by its URN, and lives in the object under it.
func TestScimReturnsAnExtensionsAttributesAsked(t *testing.T) {
	u := kilgoreScim()
	u.Enterprise = &apis.ScimEnterpriseUser{Department: "Fiction"}
	urn := apis.ScimEnterpriseUserSchema
	got, err := projectScim(u, urn+":department", "")
	require.NoError(t, err)
	m := got.(map[string]interface{})
	assert.Equal(t, []string{"id", "schemas", urn}, keysOf(m))
	assert.Equal(t, map[string]interface{}{"department": "Fiction"}, m[urn])

	got, err = projectScim(kilgoreScimWith(u), "", urn+":department,"+apis.ScimUserSchema+":userName")
	require.NoError(t, err)
	m = got.(map[string]interface{})
	assert.NotContains(t, m, "userName")
	assert.Empty(t, m[urn])

	got, err = projectScim(kilgoreScimWith(u), "", urn)
	require.NoError(t, err)
	assert.NotContains(t, got.(map[string]interface{}), urn, "the whole extension")
}

func kilgoreScimWith(u *apis.ScimUser) *apis.ScimUser {
	c := *u
	e := *u.Enterprise
	c.Enterprise = &e
	return &c
}

// busyScim answers every create with VelaUX's own refusal, not a SCIM one.
type busyScim struct{ fakeScimUsers }

func (b *busyScim) CreateUser(context.Context, apis.ScimUser) (*apis.ScimUser, error) {
	return nil, bcode.ErrScimBusy
}

// A refusal of VelaUX's own keeps its status in SCIM's shape, so a busy
// replica's 503 reaches the provider as one to retry, not a 500.
func TestScimKeepsTheStatusOfVelaUXsOwnRefusals(t *testing.T) {
	rec := scimDo(t, &busyScim{}, http.MethodPost, "/scim/v2/Users", `{"userName":"kilgore"}`)
	assert.Equal(t, http.StatusServiceUnavailable, rec.Code)
	assert.Contains(t, rec.Body.String(), `"status":"503"`)
	assert.Contains(t, rec.Body.String(), "try again shortly")
}
