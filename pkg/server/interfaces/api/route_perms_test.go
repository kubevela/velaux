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
	"time"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/features"
	"github.com/kubevela/velaux/pkg/server/domain/service"
)

// permAsker answers a route's permission check with the resource and
// actions it asks for, and goes no further.
type permAsker struct {
	service.RBACService
}

func (permAsker) CheckPerm(resource string, actions ...string) func(*restful.Request, *restful.Response, *restful.FilterChain) {
	return func(_ *restful.Request, res *restful.Response, _ *restful.FilterChain) {
		res.AddHeader("X-Perm", resource+":"+strings.Join(actions, ","))
		res.WriteHeader(http.StatusNoContent)
	}
}

// Allows holds nothing, so a route choosing between two checks takes its
// fallback.
func (permAsker) Allows(context.Context, string, func(string) string, ...string) (bool, error) {
	return false, nil
}

// permOf is the permission a request to ws asks for.
func permOf(t *testing.T, ws *restful.WebService, method, path string) string {
	t.Helper()
	container := restful.NewContainer()
	container.Add(ws)
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken(t, "admin", time.Now().Add(time.Hour)))
	rec := httptest.NewRecorder()
	container.ServeHTTP(rec, req)
	return rec.Header().Get("X-Perm")
}

// callRoute serves method path on ws as an admin and returns the status and body.
func callRoute(t *testing.T, ws *restful.WebService, method, path string) (int, string) {
	t.Helper()
	container := restful.NewContainer()
	container.Add(ws)
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+accessToken(t, "admin", time.Now().Add(time.Hour)))
	rec := httptest.NewRecorder()
	container.ServeHTTP(rec, req)
	return rec.Code, rec.Body.String()
}

// withRolloutsGate sets the EnableRollouts feature gate for the test, and
// turns it off again after.
func withRolloutsGate(t *testing.T, on bool) {
	t.Helper()
	require.NoError(t, features.APIServerMutableFeatureGate.SetFromMap(map[string]bool{string(features.APIServerEnableRollouts): on}))
	t.Cleanup(func() {
		_ = features.APIServerMutableFeatureGate.SetFromMap(map[string]bool{string(features.APIServerEnableRollouts): false})
	})
}

func TestConfigRoutesAskForTheirAction(t *testing.T) {
	withSessions(t, parsingSessions{})
	project := (&project{RbacService: permAsker{}, RBACService: permAsker{}}).GetWebServiceRoute()
	global := (&config{RbacService: permAsker{}}).GetWebServiceRoute()
	secrets := (&configSecrets{RbacService: permAsker{}}).GetWebServiceRoute()
	for _, c := range []struct {
		ws           *restful.WebService
		method, path string
		want         string
	}{
		{project, http.MethodGet, "/api/v1/projects/shop/configs", "project/config:list"},
		{project, http.MethodGet, "/api/v1/projects/shop/configs/db", "project/config:detail"},
		{project, http.MethodGet, "/api/v1/projects/shop/config_templates/db", "project/config:detail"},
		{project, http.MethodPost, "/api/v1/projects/shop/configs", "project/config:create"},
		{project, http.MethodPut, "/api/v1/projects/shop/configs/db", "project/config:update"},
		{project, http.MethodDelete, "/api/v1/projects/shop/configs/db", "project/config:delete"},
		{project, http.MethodGet, "/api/v1/projects/shop/distributions", "project/config:list"},
		{global, http.MethodGet, "/api/v1/configs/db", "config:detail"},
		// The Secrets are listed only to make a config from one.
		{project, http.MethodGet, "/api/v1/projects/shop/config_secrets", "project/config:create"},
		{secrets, http.MethodGet, "/api/v1/config_secrets", "config:create"},
	} {
		assert.Equal(t, c.want, permOf(t, c.ws, c.method, c.path), "%s %s", c.method, c.path)
	}
}

func TestAReleaseInstallDryRunOnlyNeedsToRead(t *testing.T) {
	withRolloutsGate(t, true)
	ws := (&releaseInstall{RbacService: permAsker{}}).GetWebServiceRoute()
	for _, c := range []struct{ path, want string }{
		{"/api/v1/release_installs/addon/foo", "addon:enable"},
		{"/api/v1/release_installs/addon/foo?dryRun=true", "addon:detail"},
		{"/api/v1/release_installs/crate/foo", "definition:update"},
		{"/api/v1/release_installs/crate/foo?dryRun=true", "definition:detail"},
	} {
		assert.Equal(t, c.want, permOf(t, ws, http.MethodPut, c.path), c.path)
	}
	defs := (&definition{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "definition:apply", permOf(t, defs, http.MethodPut, "/api/v1/definitions/scaler?dryRun=true"),
		"a definition's dry run answers with where its spec differs, so it needs what applying it does")
}

// releasesSwitch is a portal with releases switched on or off.
type releasesSwitch struct {
	service.SystemInfoService
	on bool
}

func (s releasesSwitch) ExperimentalEnabled(_ context.Context, feature string) (bool, error) {
	return s.on && feature == service.ExperimentalReleases, nil
}

func TestReleasesAnswerOnlyWhileSwitchedOn(t *testing.T) {
	withRolloutsGate(t, true)
	for _, on := range []bool{false, true} {
		sys := releasesSwitch{on: on}
		for _, c := range []struct {
			ws           *restful.WebService
			method, path string
			want         string
		}{
			{(&release{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodGet, "/api/v1/releases", "release:list"},
			{(&releaseWatch{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodGet, "/api/v1/release_watches", "releaseWatch:list"},
			{(&artifactRegistry{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodGet, "/api/v1/artifact_registries", "artifactRegistry:list"},
			{(&hubSettings{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodPut, "/api/v1/hub_settings/release_path", "hub:update"},
		} {
			want := c.want
			if !on {
				want = "" // refused before any permission is asked for
			}
			assert.Equal(t, want, permOf(t, c.ws, c.method, c.path), "%s %s on=%v", c.method, c.path, on)
		}
	}
	hub := (&hubSettings{RbacService: permAsker{}, SysService: releasesSwitch{}}).GetWebServiceRoute()
	assert.Equal(t, "hub:create", permOf(t, hub, http.MethodGet, "/api/v1/hub_settings/trust"), "the rest of hub settings stays")
}

func TestAnExperimentalFeatureIsSwitchedAsASystemSetting(t *testing.T) {
	ws := (&systemInfo{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodPut, "/api/v1/system_info/experimental_features/releases"))
}

func TestPasswordSignInIsSwitchedAsASystemSetting(t *testing.T) {
	ws := (&systemInfo{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "systemSetting:update", permOf(t, ws, http.MethodPut, "/api/v1/system_info/password_sign_in"))
}

// templateAsker answers Allows for the resources it holds, and reports which
// permission a route then checks.
type templateAsker struct {
	permAsker
	holds map[string]bool
}

func (a templateAsker) Allows(_ context.Context, resource string, _ func(string) string, actions ...string) (bool, error) {
	return a.holds[resource+":"+strings.Join(actions, ",")], nil
}

// A config template is read with the configTemplate actions, or with config's
// as before.
func TestConfigTemplateRoutesTakeEitherResource(t *testing.T) {
	for _, c := range []struct {
		holds        string
		path         string
		project, glb string
	}{
		{"", "/config_templates", "project/config:list", "config:list"},
		{"configTemplate:list", "/config_templates", "project/config:list", "configTemplate:list"},
		{"project/configTemplate:list", "/config_templates", "project/configTemplate:list", "config:list"},
		{"configTemplate:detail", "/config_templates/db", "project/config:detail", "configTemplate:detail"},
		{"project/configTemplate:detail", "/config_templates/db", "project/configTemplate:detail", "config:detail"},
	} {
		rbac := templateAsker{holds: map[string]bool{c.holds: true}}
		project := (&project{RbacService: rbac, RBACService: rbac}).GetWebServiceRoute()
		global := (&configTemplate{RbacService: rbac}).GetWebServiceRoute()
		assert.Equal(t, c.project, permOf(t, project, http.MethodGet, "/api/v1/projects/shop"+c.path+"?namespace=x"), "project, holding %q", c.holds)
		assert.Equal(t, c.glb, permOf(t, global, http.MethodGet, "/api/v1"+c.path), "global, holding %q", c.holds)
	}
}

// A set is defined on the platform; a grant in one project is that project's
// to give, and a grant in every project the platform's.
func TestPermissionSetRoutesAskForTheirAction(t *testing.T) {
	sets := (&permissionSet{RbacService: permAsker{}}).GetWebServiceRoute()
	projects := (&project{RbacService: permAsker{}, RBACService: permAsker{}}).GetWebServiceRoute()
	for _, c := range []struct {
		ws           *restful.WebService
		method, path string
		want         string
	}{
		{sets, http.MethodGet, "/api/v1/permission_sets", "permissionSet:list"},
		{sets, http.MethodGet, "/api/v1/permission_sets?project=shop", "project/permissionSet:list"},
		{sets, http.MethodPost, "/api/v1/permission_sets", "permissionSet:create"},
		{sets, http.MethodGet, "/api/v1/permission_sets/readers", "permissionSet:detail"},
		{sets, http.MethodPut, "/api/v1/permission_sets/readers", "permissionSet:update"},
		{sets, http.MethodDelete, "/api/v1/permission_sets/readers", "permissionSet:delete"},
		{sets, http.MethodGet, "/api/v1/permission_sets/readers/grants", "permissionSet:detail"},
		{sets, http.MethodGet, "/api/v1/permission_sets/readers/grants?project=shop", "project/permissionSet:list"},
		{sets, http.MethodPost, "/api/v1/permission_sets/readers/grants?project=shop", "project/permissionSet:grant"},
		{sets, http.MethodPost, "/api/v1/permission_sets/readers/grants?project=*", "permissionSet:grant"},
		{sets, http.MethodPost, "/api/v1/permission_sets/readers/grants", "permissionSet:grant"},
		{sets, http.MethodDelete, "/api/v1/permission_sets/readers/grants/g1?project=shop", "project/permissionSet:grant"},
		{sets, http.MethodDelete, "/api/v1/permission_sets/readers/grants/g1", "permissionSet:grant"},
		{projects, http.MethodGet, "/api/v1/projects/shop/permission_sets", "project/permissionSet:list"},
	} {
		assert.Equal(t, c.want, permOf(t, c.ws, c.method, c.path), "%s %s", c.method, c.path)
	}
}

func TestPermissionLookupsAskForTheirAction(t *testing.T) {
	ws := (&rbac{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "role:list", permOf(t, ws, http.MethodGet, "/api/v1/effective_permissions?kind=user&name=dana"))
	assert.Equal(t, "project/role:list", permOf(t, ws, http.MethodGet, "/api/v1/effective_permissions?kind=user&name=dana&project=shop"))
}

// An addon's status holds its args, so it is a part of its own that detail
// covers and a narrower grant can leave out.
func TestAddonStatusIsItsOwnPart(t *testing.T) {
	ws := (&addon{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "addon:status", permOf(t, ws, http.MethodGet, "/api/v1/addons/fluxcd/status"))
	assert.Equal(t, "addon:detail", permOf(t, ws, http.MethodGet, "/api/v1/addons/fluxcd"))
}

// Minting a join token is its own action, apart from adding a hub.
func TestJoinTokensAreTheirOwnAction(t *testing.T) {
	ws := (&hub{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "hub:join", permOf(t, ws, http.MethodPost, "/api/v1/hubs/join_tokens"))
	assert.Equal(t, "hub:create", permOf(t, ws, http.MethodPost, "/api/v1/hubs"))
}

// Applying a definition's spec checks apply, which update covers; its UI
// schema and status stay update.
func TestApplyingADefinitionIsItsOwnPart(t *testing.T) {
	ws := (&definition{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "definition:apply", permOf(t, ws, http.MethodPut, "/api/v1/definitions/webservice"))
	assert.Equal(t, "definition:update", permOf(t, ws, http.MethodPut, "/api/v1/definitions/webservice/uischema"))
}

// Listing hubs is checked, so a key needs hubs-read for it; every user holds
// it by default.
func TestListingHubsIsChecked(t *testing.T) {
	ws := (&hub{RbacService: permAsker{}}).GetWebServiceRoute()
	assert.Equal(t, "hub:list", permOf(t, ws, http.MethodGet, "/api/v1/hubs"))
}

func TestRolloutsRefusedWithoutTheirFeatureGate(t *testing.T) {
	withRolloutsGate(t, false)
	sys := releasesSwitch{on: true}
	for _, c := range []struct {
		ws           *restful.WebService
		method, path string
	}{
		{(&release{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodGet, "/api/v1/releases"},
		{(&releaseWatch{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodGet, "/api/v1/release_watches"},
		{(&artifactRegistry{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodGet, "/api/v1/artifact_registries"},
		{(&hubSettings{RbacService: permAsker{}, SysService: sys}).GetWebServiceRoute(), http.MethodPut, "/api/v1/hub_settings/release_path"},
		{(&releaseInstall{RbacService: permAsker{}}).GetWebServiceRoute(), http.MethodPut, "/api/v1/release_installs/addon/defkit"},
	} {
		code, body := callRoute(t, c.ws, c.method, c.path)
		assert.Equal(t, http.StatusNotFound, code, "%s %s", c.method, c.path)
		assert.Contains(t, body, "EnableRollouts", "%s %s names the gate", c.method, c.path)
	}
}
