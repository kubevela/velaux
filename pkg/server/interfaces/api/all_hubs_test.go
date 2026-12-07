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
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func TestStreamWritesEachPartAsALine(t *testing.T) {
	rec := httptest.NewRecorder()
	req := restful.NewRequest(httptest.NewRequest(http.MethodGet, "/api/v1/all/projects?stream=true", nil))
	stream(req, restful.NewResponse(rec), func(emit func(interface{})) error {
		emit(map[string]string{"hub": "eu"})
		emit(map[string]string{"hub": "us"})
		return nil
	})
	assert.Equal(t, http.StatusOK, rec.Code)
	assert.Equal(t, "application/x-ndjson", rec.Header().Get("Content-Type"))
	assert.Equal(t, []string{`{"hub":"eu"}`, `{"hub":"us"}`}, strings.Split(strings.TrimSpace(rec.Body.String()), "\n"))
	assert.True(t, rec.Flushed, "each part is flushed as it comes")
}

func TestStreamAnswersAnEarlyErrorAsAnyOther(t *testing.T) {
	rec := httptest.NewRecorder()
	req := restful.NewRequest(httptest.NewRequest(http.MethodGet, "/api/v1/all/users?stream=true", nil))
	res := restful.NewResponse(rec)
	res.SetRequestAccepts(restful.MIME_JSON)
	stream(req, res, func(emit func(interface{})) error {
		return bcode.ErrAllHubsListUnknown
	})
	assert.Equal(t, http.StatusBadRequest, rec.Code)
	assert.Contains(t, rec.Body.String(), "27006")
}

type knownUsers struct {
	service.UserService
	known map[string]*model.User
}

func (u knownUsers) GetUser(_ context.Context, name string) (*model.User, error) {
	if user, ok := u.known[name]; ok {
		return user, nil
	}
	return nil, datastore.ErrRecordNotExist
}

func TestOnlyAnEnabledUserReadsAcrossHubs(t *testing.T) {
	f := &allHubs{UserService: knownUsers{known: map[string]*model.User{
		"fionnuala": {Name: "fionnuala"},
		"sadhbh":    {Name: "sadhbh", Disabled: true},
	}}}
	call := func(user string) (*httptest.ResponseRecorder, bool) {
		r := httptest.NewRequest(http.MethodGet, "/api/v1/all/applications", nil)
		r = r.WithContext(context.WithValue(r.Context(), &apis.CtxKeyUser, user))
		rec := httptest.NewRecorder()
		res := restful.NewResponse(rec)
		res.SetRequestAccepts(restful.MIME_JSON)
		reached := false
		f.enabledUser(restful.NewRequest(r), res, &restful.FilterChain{Target: func(*restful.Request, *restful.Response) { reached = true }})
		return rec, reached
	}
	_, ok := call("fionnuala")
	assert.True(t, ok)
	rec, ok := call("sadhbh")
	assert.False(t, ok, "not even a cached answer, while their sign-in lasts")
	assert.Equal(t, http.StatusUnauthorized, rec.Code)
	_, ok = call("gone")
	assert.False(t, ok)
}

func TestALimitPagesAReadAcrossHubs(t *testing.T) {
	read := func(query string) (service.HubPage, bool, error) {
		return hubPage(restful.NewRequest(httptest.NewRequest(http.MethodGet, "/api/v1/all/applications?"+query, nil)))
	}
	_, paged, err := read("fresh=true")
	assert.NoError(t, err)
	assert.False(t, paged, "without a limit, every item as before")

	page, paged, err := read("limit=50&cursor=abc&q=shop&hubLabels=env%3Dprod,+region%3Deu&labels=team%3Dpay&health=failed")
	assert.NoError(t, err)
	assert.True(t, paged)
	assert.Equal(t, service.HubPage{Limit: 50, Cursor: "abc", Query: "shop", HubLabels: []string{"env=prod", "region=eu"}, Labels: []string{"team=pay"}, Health: "failed"}, page)

	page, _, err = read("limit=5&order=name")
	assert.NoError(t, err)
	assert.True(t, page.ByName)

	for _, bad := range []string{"limit=0", "limit=ten", "limit=5&order=size"} {
		_, _, err = read(bad)
		assert.Equal(t, bcode.ErrAllHubsPage, err, bad)
	}
}
