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
	"flag"
	"net/http"
	"net/http/httptest"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"

	servercfg "github.com/kubevela/velaux/pkg/server/config"

	"github.com/emicklei/go-restful/v3"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/service"
)

// publicRoutes answer without a token, each for a reason a signed-out user needs it.
var publicRoutes = map[string]string{
	"POST /api/v1/auth/login":           "signing in",
	"GET /api/v1/auth/login_type":       "the sign-in page chooses local or Dex sign-in",
	"GET /api/v1/auth/dex_config":       "the sign-in page redirects to Dex",
	"GET /api/v1/auth/admin_configured": "the sign-in page offers first-run admin setup",
	"PUT /api/v1/auth/init_admin":       "first-run admin setup, refused once an admin exists",
	"GET /api/v1/auth/refresh_token":    "authenticated by the refresh token it carries",
	"GET /api/v1/customisation/":        "the sign-in page shows the branding",
	"POST /api/v1/webhook/{token}":      "authenticated by the token in its path",
	"POST /api/v1/hub_join/":            "a hub joining a portal, authenticated by the single-use join token it carries",
}

var pathParam = regexp.MustCompile(`\{[^}]+\}`)

// withPermAsker fills every RBACService field of an API with permAsker, so building its routes
// does not dereference a service the test does not set up.
func withPermAsker(api Interface) Interface {
	v := reflect.ValueOf(api)
	if v.Kind() != reflect.Ptr || v.Elem().Kind() != reflect.Struct {
		return api
	}
	rbac := reflect.TypeOf((*service.RBACService)(nil)).Elem()
	s := v.Elem()
	for i := 0; i < s.NumField(); i++ {
		f := s.Field(i)
		if f.Type() == rbac && f.CanSet() {
			f.Set(reflect.ValueOf(permAsker{}))
		}
	}
	return api
}

// authRoute is one route a VelaUX serves in a mode, on a web service whose
// RBAC answers with the permission asked for.
type authRoute struct {
	mode, key string
	ws        *restful.WebService
	route     restful.Route
}

// everyRoute is every route in each mode, once per mode.
func everyRoute() []authRoute {
	defer InitAPIBean(servercfg.ModeHub)
	var routes []authRoute
	for _, mode := range []string{servercfg.ModeHub, servercfg.ModePortal} {
		seen := map[string]bool{}
		InitAPIBean(mode)
		for _, api := range GetRegisteredAPI() {
			ws := withPermAsker(api).GetWebServiceRoute()
			for _, route := range ws.Routes() {
				key := route.Method + " " + route.Path
				if !seen[key] {
					seen[key] = true
					routes = append(routes, authRoute{mode: mode, key: key, ws: ws, route: route})
				}
			}
		}
	}
	return routes
}

// call is the status r answers with authorization, and the permission it
// asked for if it got that far.
func (r authRoute) call(authorization string) (int, string) {
	container := restful.NewContainer()
	container.DoNotRecover(false)
	container.Add(r.ws)
	req := httptest.NewRequest(r.route.Method, pathParam.ReplaceAllString(r.route.Path, "x"), strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json")
	if authorization != "" {
		req.Header.Set("Authorization", authorization)
	}
	rec := httptest.NewRecorder()
	container.ServeHTTP(rec, req)
	return rec.Code, rec.Header().Get("X-Perm")
}

// Every route refuses a request without a token, except the public ones, on
// a hub and on a portal.
func TestEveryRouteRequiresAuthentication(t *testing.T) {
	var open []string
	for _, r := range everyRoute() {
		if status, _ := r.call(""); status != http.StatusUnauthorized {
			if _, public := publicRoutes[r.key]; !public {
				open = append(open, r.mode+" "+r.key)
			}
		}
	}
	sort.Strings(open)
	assert.Empty(t, open, "routes that answer without a token")
}

// A SCIM secret is for the SCIM endpoint alone.
func TestEveryOtherRouteRefusesAScimSecret(t *testing.T) {
	secret := "Bearer " + service.ScimSecretPrefix + "0123456789abcdef_secret"
	var took []string
	for _, r := range everyRoute() {
		if _, public := publicRoutes[r.key]; public || strings.HasPrefix(r.route.Path, scimPrefix) {
			continue
		}
		if status, perm := r.call(secret); status < 400 || perm != "" {
			took = append(took, r.mode+" "+r.key)
		}
	}
	sort.Strings(took)
	assert.Empty(t, took, "routes that take a SCIM secret")
}

// signedInRoutes are any signed-in caller's: each answers for the caller
// alone, so asks for no permission.
var signedInRoutes = map[string]string{
	"GET /api/v1/auth/user_info":                                      "the caller's own details",
	"POST /api/v1/auth/logout":                                        "ends the caller's own session",
	"GET /api/v1/permission_actions":                                  "the actions there are, for the role editor",
	"GET /api/v1/system_info/":                                        "the version, mode and sign-in settings every page reads",
	"GET /api/v1/service_keys/self":                                   "the key the caller came with",
	"GET /api/v1/service_keys/self/trust":                             "what the hub takes from the key the caller came with",
	"POST /api/v1/service_keys/self/rotate":                           "rotates the key the caller came with",
	"GET /api/v1/hub_settings/":                                       "how the hub picker groups hubs",
	"GET /api/v1/all/applications":                                    "asks each hub as the caller, so each hub's own permissions apply",
	"GET /api/v1/all/{resource}":                                      "asks each hub as the caller, so each hub's own permissions apply",
	"GET /api/v1/all/{resource}/{name}/versions/{id}":                 "asks the hub as the caller, so its own permissions apply",
	"GET /api/v1/applications/":                                       "lists the applications of the caller's own projects",
	"GET /api/v1/envs/":                                               "lists the environments of the caller's own projects",
	"GET /api/v1/pipelines/":                                          "lists the pipelines of the caller's own projects",
	"GET /api/v1/enabled_addon/":                                      "the addons switched on, for the pages that depend on one",
	"GET /api/v1/payload_types/":                                      "the trigger payload types there are",
	"GET /api/v1/plugins/":                                            "the UI plugins switched on, for the menu",
	"GET /api/v1/plugins/{pluginId}":                                  "a UI plugin switched on, to load it",
	"GET /api/v1/expressions/env":                                     "what an expression may read, for the editor",
	"POST /api/v1/expressions/check":                                  "checks an expression the caller is writing",
	"GET /api/v1/repository/charts":                                   "the charts in a repository, for the Helm component form",
	"GET /api/v1/repository/chart/versions":                           "a chart's versions, for the Helm component form",
	"GET /api/v1/repository/chart/values":                             "a chart's values, for the Helm component form",
	"GET /api/v1/repository/charts/{chart}/versions":                  "a chart's versions, for the Helm component form",
	"GET /api/v1/repository/charts/{chart}/versions/{version}/values": "a chart's values, for the Helm component form",
}

var updateRouteAccess = flag.Bool("update-route-access", false, "rewrite testdata/route_access.txt from the routes as they are")

// perms are the permissions r's own filters ask for, each filter run alone so
// one that needs a service the test does not set up hides none of the rest.
func (r authRoute) perms() string {
	var asked []string
	for _, filter := range r.route.Filters {
		rec := httptest.NewRecorder()
		func() {
			defer func() { _ = recover() }()
			req := restful.NewRequest(httptest.NewRequest(r.route.Method, pathParam.ReplaceAllString(r.route.Path, "x"), strings.NewReader("{}")))
			filter(req, restful.NewResponse(rec), &restful.FilterChain{Target: func(*restful.Request, *restful.Response) {}})
		}()
		if p := rec.Header().Get("X-Perm"); p != "" {
			asked = append(asked, p)
		}
	}
	return strings.Join(asked, " ")
}

// Every route asks for a permission unless any signed-in caller may use it,
// and testdata/route_access.txt records which, so a change to any route's
// access shows in review.
func TestEveryRouteAsksForAPermission(t *testing.T) {
	var lines, unasked []string
	for _, r := range everyRoute() {
		_, public := publicRoutes[r.key]
		_, signedIn := signedInRoutes[r.key]
		scim := strings.HasPrefix(r.route.Path, scimPrefix)
		access := "public"
		if !public {
			access = r.perms()
		}
		if access == "" {
			access = "signed-in"
			if !signedIn && !scim {
				unasked = append(unasked, r.mode+" "+r.key)
			}
		}
		if scim {
			access = "scim-secret"
		}
		lines = append(lines, r.mode+" "+r.key+" "+access)
	}
	sort.Strings(unasked)
	assert.Empty(t, unasked, "routes that ask for no permission")

	sort.Strings(lines)
	got := strings.Join(lines, "\n") + "\n"
	const golden = "testdata/route_access.txt"
	if *updateRouteAccess {
		require.NoError(t, os.MkdirAll("testdata", 0o755))
		require.NoError(t, os.WriteFile(golden, []byte(got), 0o600))
		return
	}
	want, err := os.ReadFile(golden)
	require.NoError(t, err, "run with -update-route-access to write it")
	assert.Equal(t, string(want), got, "a route's access changed: check it, then run with -update-route-access")
}
