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
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// gapHubCall is one call an allHubs handler made to the service.
type gapHubCall struct {
	method, user, resource, name, id string
	read                             service.HubRead
	page                             service.HubPage
}

// gapAllHubs records each call and answers it with err.
type gapAllHubs struct {
	service.AllHubsService
	calls []gapHubCall
	err   error
}

func (g *gapAllHubs) AllHubsApplications(_ context.Context, user string, read service.HubRead) (*apis.AllHubsApplicationsResponse, error) {
	g.calls = append(g.calls, gapHubCall{method: "all", user: user, read: read})
	return &apis.AllHubsApplicationsResponse{}, g.err
}

func (g *gapAllHubs) PageApplications(_ context.Context, user string, read service.HubRead, page service.HubPage) (*apis.AllHubsApplicationsResponse, error) {
	g.calls = append(g.calls, gapHubCall{method: "page", user: user, read: read, page: page})
	return &apis.AllHubsApplicationsResponse{}, g.err
}

func (g *gapAllHubs) StreamApplications(_ context.Context, user string, read service.HubRead, emit func(*apis.AllHubsApplicationsResponse)) error {
	g.calls = append(g.calls, gapHubCall{method: "stream", user: user, read: read})
	if g.err == nil {
		emit(&apis.AllHubsApplicationsResponse{})
	}
	return g.err
}

func (g *gapAllHubs) List(_ context.Context, user, resource string, _ map[string]string, read service.HubRead) (*apis.AllHubsListResponse, error) {
	g.calls = append(g.calls, gapHubCall{method: "all", user: user, resource: resource, read: read})
	return &apis.AllHubsListResponse{}, g.err
}

func (g *gapAllHubs) PageList(_ context.Context, user, resource string, _ map[string]string, read service.HubRead, page service.HubPage) (*apis.AllHubsListResponse, error) {
	g.calls = append(g.calls, gapHubCall{method: "page", user: user, resource: resource, read: read, page: page})
	return &apis.AllHubsListResponse{}, g.err
}

func (g *gapAllHubs) StreamList(_ context.Context, user, resource string, _ map[string]string, read service.HubRead, emit func(*apis.AllHubsListResponse)) error {
	g.calls = append(g.calls, gapHubCall{method: "stream", user: user, resource: resource, read: read})
	if g.err == nil {
		emit(&apis.AllHubsListResponse{})
	}
	return g.err
}

func (g *gapAllHubs) ListVersion(_ context.Context, user, resource string, _ map[string]string, name, id string, read service.HubRead, page service.HubPage) (*apis.HubVersionSpec, error) {
	g.calls = append(g.calls, gapHubCall{method: "version", user: user, resource: resource, name: name, id: id, read: read, page: page})
	return &apis.HubVersionSpec{}, g.err
}

// gapHubRequest is a request for target signed in as user, with path params set.
func gapHubRequest(target, user string, params map[string]string) (*restful.Request, *restful.Response, *httptest.ResponseRecorder) {
	r := httptest.NewRequest(http.MethodGet, target, nil)
	r = r.WithContext(context.WithValue(r.Context(), &apis.CtxKeyUser, user))
	req := restful.NewRequest(r)
	for k, v := range params {
		req.PathParameters()[k] = v
	}
	rec := httptest.NewRecorder()
	res := restful.NewResponse(rec)
	res.SetRequestAccepts(restful.MIME_JSON)
	return req, res, rec
}

func TestAReadAcrossHubsIsMadeAsTheSignedInUserNotAQueryParameter(t *testing.T) {
	svc := &gapAllHubs{}
	f := &allHubs{AllHubsService: svc}

	req, res, rec := gapHubRequest("/api/v1/all/applications?user=admin&hub=eu&fresh=true", "fionnuala", nil)
	f.applications(req, res)
	assert.Equal(t, http.StatusOK, rec.Code)

	req, res, _ = gapHubRequest("/api/v1/all/projects?user=admin", "fionnuala", map[string]string{"resource": "projects"})
	f.list(req, res)

	req, res, _ = gapHubRequest("/api/v1/all/definitions/webservice/versions/v1?user=admin&hubLabels=env%3Dprod", "fionnuala",
		map[string]string{"resource": "definitions", "name": "webservice", "id": "v1"})
	f.version(req, res)

	if assert.Len(t, svc.calls, 3) {
		for _, c := range svc.calls {
			assert.Equal(t, "fionnuala", c.user)
		}
		assert.Equal(t, service.HubRead{Hub: "eu", Fresh: true}, svc.calls[0].read)
		assert.Equal(t, "projects", svc.calls[1].resource)
		assert.Equal(t, gapHubCall{method: "version", user: "fionnuala", resource: "definitions", name: "webservice", id: "v1",
			page: service.HubPage{HubLabels: []string{"env=prod"}}}, svc.calls[2])
	}
}

func TestABadPageAcrossHubsIsRefusedBeforeAnyHubIsRead(t *testing.T) {
	for _, query := range []string{"limit=0", "limit=-3", "limit=lots", "limit=5&group=size"} {
		svc := &gapAllHubs{}
		f := &allHubs{AllHubsService: svc}

		req, res, rec := gapHubRequest("/api/v1/all/applications?"+query, "fionnuala", nil)
		f.applications(req, res)
		assert.Equal(t, http.StatusBadRequest, rec.Code, query)

		req, res, rec = gapHubRequest("/api/v1/all/projects?"+query, "fionnuala", map[string]string{"resource": "projects"})
		f.list(req, res)
		assert.Equal(t, http.StatusBadRequest, rec.Code, query)

		assert.Empty(t, svc.calls, query)
	}
}

func TestAPagedOrStreamedReadAcrossHubsReachesItsOwnService(t *testing.T) {
	svc := &gapAllHubs{}
	f := &allHubs{AllHubsService: svc}

	req, res, _ := gapHubRequest("/api/v1/all/applications?limit=20&group=name", "fionnuala", nil)
	f.applications(req, res)
	req, res, rec := gapHubRequest("/api/v1/all/applications?stream=true", "fionnuala", nil)
	f.applications(req, res)
	assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
	req, res, _ = gapHubRequest("/api/v1/all/addons?limit=20&order=name", "fionnuala", map[string]string{"resource": "addons"})
	f.list(req, res)
	req, res, _ = gapHubRequest("/api/v1/all/addons?stream=true", "fionnuala", map[string]string{"resource": "addons"})
	f.list(req, res)

	var methods []string
	for _, c := range svc.calls {
		methods = append(methods, c.method)
	}
	assert.Equal(t, []string{"page", "stream", "page", "stream"}, methods)
	assert.Equal(t, service.HubPage{Limit: 20, Group: true}, svc.calls[0].page)
	assert.Equal(t, service.HubPage{Limit: 20, ByName: true}, svc.calls[2].page)
}

func TestAHubServiceRefusalIsAnsweredAsItsOwnError(t *testing.T) {
	svc := &gapAllHubs{err: bcode.ErrAllHubsListUnknown}
	f := &allHubs{AllHubsService: svc}
	for _, call := range []struct {
		target  string
		params  map[string]string
		handler func(*restful.Request, *restful.Response)
	}{
		{"/api/v1/all/applications", nil, f.applications},
		{"/api/v1/all/applications?limit=5", nil, f.applications},
		{"/api/v1/all/applications?stream=true", nil, f.applications},
		{"/api/v1/all/users", map[string]string{"resource": "users"}, f.list},
		{"/api/v1/all/users?limit=5", map[string]string{"resource": "users"}, f.list},
		{"/api/v1/all/users?stream=true", map[string]string{"resource": "users"}, f.list},
		{"/api/v1/all/users/x/versions/1", map[string]string{"resource": "users", "name": "x", "id": "1"}, f.version},
	} {
		req, res, rec := gapHubRequest(call.target, "fionnuala", call.params)
		call.handler(req, res)
		assert.Equal(t, http.StatusBadRequest, rec.Code, call.target)
		assert.True(t, strings.Contains(rec.Body.String(), "27006"), call.target)
	}
}

func TestAKeyReadingAcrossHubsIsPassedOnlyForAnEnabledUser(t *testing.T) {
	f := &allHubs{UserService: knownUsers{known: map[string]*model.User{
		"ci":       {Name: "ci"},
		"disabled": {Name: "disabled", Disabled: true},
	}}}
	call := func(user string) (*service.KeyLimit, bool, int) {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/all/applications", nil)
		ctx := service.WithKeyLimit(context.WithValue(r.Context(), &apis.CtxKeyUser, user), []string{"viewer"}, nil)
		rec := httptest.NewRecorder()
		res := restful.NewResponse(rec)
		res.SetRequestAccepts(restful.MIME_JSON)
		reached := false
		f.enabledUser(restful.NewRequest(r.WithContext(ctx)), res, &restful.FilterChain{Target: func(*restful.Request, *restful.Response) { reached = true }})
		return service.KeyLimitFrom(ctx), reached, rec.Code
	}

	limit, reached, _ := call("ci")
	assert.True(t, reached)
	assert.True(t, limit.Passed(), "the hubs hold the key to its sets, so the portal lets it through")

	limit, reached, code := call("disabled")
	assert.False(t, reached)
	assert.False(t, limit.Passed(), "a disabled user's key is never passed")
	assert.Equal(t, http.StatusUnauthorized, code)
}
