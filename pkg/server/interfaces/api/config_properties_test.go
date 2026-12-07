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
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// propertiesRBAC lets every route through, and holds properties only where
// told to.
type propertiesRBAC struct {
	service.RBACService
	properties map[string]bool
	asked      []string
}

func (propertiesRBAC) CheckPerm(string, ...string) func(*restful.Request, *restful.Response, *restful.FilterChain) {
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		chain.ProcessFilter(req, res)
	}
}

func (r *propertiesRBAC) Allows(_ context.Context, resource string, param func(string) string, actions ...string) (bool, error) {
	key := resource
	if name := param("configName"); name != "" {
		key += ":" + name
	}
	r.asked = append(r.asked, key+"="+actions[0])
	return r.properties[key], nil
}

// valuedConfigs holds two configs, each with its values.
type valuedConfigs struct {
	service.ConfigService
}

func valued(name, project string) *apis.Config {
	return &apis.Config{Name: name, Project: project, Properties: map[string]interface{}{"url": "https://" + name}}
}

func (valuedConfigs) ListConfigs(_ context.Context, project, _ string, withProperties bool) ([]*apis.Config, error) {
	out := []*apis.Config{valued("a", project), valued("b", project)}
	if !withProperties {
		for _, c := range out {
			c.Properties = nil
		}
	}
	return out, nil
}

func (valuedConfigs) GetConfig(_ context.Context, project, name string) (*apis.Config, error) {
	return valued(name, project), nil
}

func call(t *testing.T, ws *restful.WebService, path string) []byte {
	t.Helper()
	c := restful.NewContainer()
	c.Add(ws)
	req := httptest.NewRequest(http.MethodGet, path, nil)
	req.Header.Set("Authorization", "Bearer "+accessToken(t, "admin", time.Now().Add(time.Hour)))
	rec := httptest.NewRecorder()
	c.ServeHTTP(rec, req)
	require.Equal(t, http.StatusOK, rec.Code, rec.Body.String())
	return rec.Body.Bytes()
}

func hasValues(t *testing.T, body []byte) bool {
	t.Helper()
	var one apis.Config
	require.NoError(t, json.Unmarshal(body, &one))
	return one.Properties != nil
}

func listedValues(t *testing.T, body []byte) map[string]bool {
	t.Helper()
	var list apis.ListConfigResponse
	require.NoError(t, json.Unmarshal(body, &list))
	out := map[string]bool{}
	for _, c := range list.Configs {
		out[c.Name] = c.Properties != nil
	}
	return out
}

// A config's values come back only to a caller holding properties on it;
// detail alone gives the config without them.
func TestConfigValuesNeedProperties(t *testing.T) {
	for _, holds := range []bool{false, true} {
		rbac := &propertiesRBAC{properties: map[string]bool{"config": holds, "config:a": holds, "project/config:db": holds}}
		global := (&config{ConfigService: valuedConfigs{}, RbacService: rbac}).GetWebServiceRoute()
		project := (&project{ConfigService: valuedConfigs{}, RbacService: rbac, RBACService: rbac}).GetWebServiceRoute()

		assert.Equal(t, map[string]bool{"a": holds, "b": holds}, listedValues(t, call(t, global, "/api/v1/configs")), "list, holds=%v", holds)
		assert.Equal(t, holds, hasValues(t, call(t, global, "/api/v1/configs/a")), "detail, holds=%v", holds)
		assert.Equal(t, holds, hasValues(t, call(t, project, "/api/v1/projects/shop/configs/db")), "project detail, holds=%v", holds)

		assert.Equal(t, map[string]bool{"a": false, "b": false},
			listedValues(t, call(t, global, "/api/v1/configs?properties=exclude")), "properties=exclude, holds=%v", holds)
		assert.False(t, hasValues(t, call(t, global, "/api/v1/configs/a?properties=exclude")))
		assert.False(t, hasValues(t, call(t, project, "/api/v1/projects/shop/configs/db?properties=exclude")))
	}
	rbac := &propertiesRBAC{}
	project := (&project{ConfigService: valuedConfigs{}, RbacService: rbac, RBACService: rbac}).GetWebServiceRoute()
	call(t, project, "/api/v1/projects/shop/configs/db")
	assert.Equal(t, []string{"project/config:db=properties"}, rbac.asked, "the project's own config is what is asked about")
}
