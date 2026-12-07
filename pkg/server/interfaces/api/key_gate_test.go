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
	"testing"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// A call with a key reaches a handler only once a permission check allowed
// it; a route with no check is shut to keys, and open to everyone else.
func TestAKeyReachesOnlyCheckedRoutes(t *testing.T) {
	ws := new(restful.WebService).Path("/api/v1").Produces(restful.MIME_JSON)
	pass := func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		service.KeyLimitFrom(req.Request.Context()).Pass()
		chain.ProcessFilter(req, res)
	}
	handled := 0
	handler := func(*restful.Request, *restful.Response) { handled++ }
	ws.Route(ws.GET("/checked").Filter(pass).To(handler))
	ws.Route(ws.GET("/unchecked").To(handler))
	container := restful.NewContainer()
	container.Filter(KeyReachesOnlyChecked)
	container.Add(ws)

	call := func(path string, key bool) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", "application/json")
		if key {
			req = req.WithContext(service.WithKeyLimit(context.Background(), []string{"applications-read"}, nil))
		}
		rec := httptest.NewRecorder()
		container.ServeHTTP(rec, req)
		return rec
	}
	call("/api/v1/unchecked", false)
	assert.Equal(t, 1, handled, "a signed-in user reaches it")
	call("/api/v1/checked", true)
	assert.Equal(t, 2, handled, "a key reaches what a check allowed")
	rec := call("/api/v1/unchecked", true)
	assert.Equal(t, 2, handled, "but not a route nothing checked")
	assert.Equal(t, http.StatusForbidden, rec.Code)
	assert.Equal(t, bcode.ErrServiceKeyAction.BusinessCode, businessCode(t, rec))
}

// listsOnly lets a key list applications, and nothing else.
type listsOnly struct{ service.RBACService }

func (listsOnly) KeyMayList(_ context.Context, resource, project string) (bool, error) {
	return resource == "application" && project == "", nil
}

// A list that filters by the account itself lets a key through when its sets
// allow listing, and marks the call checked.
func TestAKeyListsOnlyWhatItsSetsList(t *testing.T) {
	ws := new(restful.WebService).Path("/api/v1").Produces(restful.MIME_JSON)
	handled := 0
	handler := func(*restful.Request, *restful.Response) { handled++ }
	ws.Route(ws.GET("/applications").Filter(KeyMayList(listsOnly{}, "application")).To(handler))
	ws.Route(ws.GET("/enabled_addon").Filter(KeyMayList(listsOnly{}, "addon")).To(handler))
	container := restful.NewContainer()
	container.Filter(KeyReachesOnlyChecked)
	container.Add(ws)
	call := func(path string) int {
		req := httptest.NewRequest(http.MethodGet, path, nil)
		req.Header.Set("Accept", "application/json")
		req = req.WithContext(service.WithKeyLimit(context.Background(), []string{"applications-read"}, nil))
		rec := httptest.NewRecorder()
		container.ServeHTTP(rec, req)
		return rec.Code
	}
	assert.Equal(t, http.StatusOK, call("/api/v1/applications"))
	assert.Equal(t, http.StatusForbidden, call("/api/v1/applications?project=shop"), "the project asked is checked")
	assert.Equal(t, http.StatusForbidden, call("/api/v1/enabled_addon"))
	assert.Equal(t, 1, handled)
}
