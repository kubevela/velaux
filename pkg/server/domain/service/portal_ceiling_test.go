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
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	apiserverutils "github.com/kubevela/velaux/pkg/server/utils"
)

func TestAHubAdminThroughThePortalActsWithinTheCeiling(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	for _, e := range []datastore.Entity{
		&model.Permission{Name: "admin", Resources: []string{"*:*"}, Actions: []string{"*"}, Effect: "Allow"},
		&model.Role{Name: "admin", Permissions: []string{"admin"}},
		&model.User{Name: "boss", UserRoles: []string{"admin"}},
		&model.Project{Name: "shop"},
		&model.Permission{Project: "shop", Name: "app-manage", Resources: []string{"project:shop/application:*"}, Actions: []string{"*"}, Effect: "Allow"},
		&model.Role{Project: "shop", Name: "app-admin", Permissions: []string{"app-manage"}},
		&model.ProjectUser{ProjectName: "shop", Username: "boss", UserRoles: []string{"app-admin"}},
	} {
		require.NoError(t, store.Add(ctx, e))
	}
	rbac := &rbacServiceImpl{Store: store}

	type call struct {
		resource string
		actions  []string
		project  string
	}
	var roles []string
	allowed := func(ceiling string, c call) bool {
		u := &url.URL{}
		if c.project != "" {
			u.RawQuery = "project=" + c.project
		}
		req := &http.Request{Header: http.Header{"Accept": []string{"application/json"}}, URL: u}
		reqCtx := context.WithValue(req.Context(), &apisv1.CtxKeyUser, "boss")
		if ceiling != "" {
			reqCtx = WithPortalCeiling(reqCtx, ceiling)
		}
		req = req.WithContext(reqCtx)
		res := restful.NewResponse(httptest.NewRecorder())
		res.SetRequestAccepts("application/json")
		pass := false
		rreq := restful.NewRequest(req)
		chain := &restful.FilterChain{Target: func(r *restful.Request, _ *restful.Response) {
			pass = true
			roles, _ = apiserverutils.UserRoleFrom(r.Request.Context())
		}}
		rbac.CheckPerm(c.resource, c.actions...)(rreq, res, chain)
		return pass
	}
	listDefinitions := call{resource: "definition", actions: []string{"list"}}
	createDefinition := call{resource: "definition", actions: []string{"create"}}
	viewCluster := call{resource: "cluster", actions: []string{"detail"}}
	listConfigs := call{resource: "config", actions: []string{"list"}}
	manageApps := call{resource: "project/application", actions: []string{"create"}, project: "shop"}

	assert.True(t, allowed("", createDefinition), "a hub admin signed in here")
	assert.Equal(t, []string{"admin"}, roles)

	assert.True(t, allowed(PortalCeilingView, listDefinitions))
	assert.True(t, allowed(PortalCeilingView, viewCluster))
	assert.Nil(t, roles, "platform roles never reach the cluster's impersonation through the portal")
	assert.False(t, allowed(PortalCeilingView, createDefinition), "a change is beyond the view ceiling")
	assert.False(t, allowed(PortalCeilingView, listConfigs), "configs hold secrets")
	assert.True(t, allowed(PortalCeilingView, manageApps), "project roles are taken whole")

	assert.False(t, allowed(PortalCeilingProject, listDefinitions), "no platform roles at all")
	assert.True(t, allowed(PortalCeilingProject, manageApps))
}

// Allows answers a handler's check for the user signed in on the context,
// with the resource's names read as a route reads them.
func TestAllowsChecksTheSignedInUserInsideAHandler(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	for _, e := range []datastore.Entity{
		&model.Project{Name: "shop"},
		&model.Permission{Project: "shop", Name: "config-view", Resources: []string{"project:shop/config:*"}, Actions: []string{"detail", "list"}, Effect: "Allow"},
		&model.Permission{Project: "shop", Name: "config-values", Resources: []string{"project:shop/config:db"}, Actions: []string{"properties"}, Effect: "Allow"},
		&model.Role{Project: "shop", Name: "viewer", Permissions: []string{"config-view"}},
		&model.Role{Project: "shop", Name: "reader", Permissions: []string{"config-view", "config-values"}},
		&model.User{Name: "vic"}, &model.User{Name: "rita"}, &model.User{Name: "gone", Disabled: true},
		&model.ProjectUser{ProjectName: "shop", Username: "vic", UserRoles: []string{"viewer"}},
		&model.ProjectUser{ProjectName: "shop", Username: "rita", UserRoles: []string{"reader"}},
		&model.ProjectUser{ProjectName: "shop", Username: "gone", UserRoles: []string{"reader"}},
	} {
		require.NoError(t, store.Add(ctx, e))
	}
	rbac := &rbacServiceImpl{Store: store}
	allows := func(user, config string, actions ...string) bool {
		c := ctx
		if user != "" {
			c = context.WithValue(ctx, &apisv1.CtxKeyUser, user)
		}
		ok, err := rbac.Allows(c, "project/config", func(name string) string {
			return map[string]string{"projectName": "shop", "configName": config}[name]
		}, actions...)
		require.NoError(t, err)
		return ok
	}
	assert.True(t, allows("vic", "db", "detail"))
	assert.False(t, allows("vic", "db", "properties"), "detail does not cover a config's values")
	assert.True(t, allows("rita", "db", "properties"))
	assert.False(t, allows("rita", "cache", "properties"), "properties is held on db alone")
	assert.False(t, allows("gone", "db", "properties"), "a disabled user is refused")
	assert.False(t, allows("", "db", "detail"), "no one is signed in")
}
