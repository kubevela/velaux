/*
Copyright 2021 The KubeVela Authors.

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
	"net/http"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"

	"github.com/emicklei/go-restful/v3"

	servercfg "github.com/kubevela/velaux/pkg/server/config"
)

// versionPrefix API version prefix.
var versionPrefix = "/api/v1"

// GetAPIPrefix return the prefix of the api route path
func GetAPIPrefix() []string {
	return []string{versionPrefix, viewPrefix, "/v1", scimPrefix}
}

// viewPrefix the path prefix for view page
var viewPrefix = "/view"

// Interface the API should define the http route
type Interface interface {
	GetWebServiceRoute() *restful.WebService
}

var registeredAPI []Interface

// RegisterAPI register API handler
func RegisterAPI(ws Interface) {
	registeredAPI = append(registeredAPI, ws)
}

// GetRegisteredAPI return all API handlers
func GetRegisteredAPI() []Interface {
	return registeredAPI
}

// flagOn is how a request turns a boolean flag on, in a query parameter or a header.
const flagOn = "true"

// queryFlag reports whether req turns on the boolean query parameter name.
func queryFlag(req *restful.Request, name string) bool {
	return req.QueryParameter(name) == flagOn
}

func returns200(b *restful.RouteBuilder) {
	b.Returns(http.StatusOK, "OK", apisv1.SimpleResponse{Status: "ok"})
}

func returns500(b *restful.RouteBuilder) {
	b.Returns(http.StatusInternalServerError, "Bummer, something went wrong", nil)
}

// InitAPIBean inits all API handlers, pass in the required parameter object.
// It can be implemented using the idea of dependency injection.
// InitAPIBean registers the APIs a VelaUX in mode serves. A portal has no
// KubeVela behind it, so it serves only its own sign-in, users and roles.
func InitAPIBean(mode string) []interface{} {
	registeredAPI = nil
	if mode == servercfg.ModePortal {
		RegisterAPI(NewAuthentication())
		RegisterAPI(NewUser())
		RegisterAPI(NewSystemInfo(mode))
		RegisterAPI(NewRBAC())
		RegisterAPI(NewPermissionSet())
		RegisterAPI(NewHub())
		RegisterAPI(NewHubSettings())
		RegisterAPI(NewHubJoin())
		RegisterAPI(NewServiceKey())
		RegisterAPI(NewTokenIntegration())
		RegisterAPI(NewCustomisation())
		RegisterAPI(NewAllHubs())
		RegisterAPI(NewRelease())
		RegisterAPI(NewArtifactRegistry())
		RegisterAPI(NewReleaseWatch())
		RegisterAPI(NewScimSecret())
		RegisterAPI(NewScimSettings())
		RegisterAPI(NewScim())
		return beansOf(registeredAPI)
	}

	// Application
	RegisterAPI(NewApplication())
	RegisterAPI(NewProject())
	RegisterAPI(NewEnv())
	RegisterAPI(NewPipeline())
	RegisterAPI(NewSharedWorkflow())

	// Extension
	RegisterAPI(NewDefinition())
	RegisterAPI(NewReleaseInstall())
	RegisterAPI(NewExpression())
	RegisterAPI(NewPackage())
	RegisterAPI(NewDefKit())
	RegisterAPI(NewCustomisation())
	RegisterAPI(NewAddon())
	RegisterAPI(NewEnabledAddon())
	RegisterAPI(NewAddonRegistry())
	RegisterAPI(NewPlugin())
	RegisterAPI(NewManagePlugin())

	// Config management
	RegisterAPI(Config())
	RegisterAPI(ConfigTemplate())
	RegisterAPI(ConfigSecrets())

	// Resources
	RegisterAPI(NewCluster())
	RegisterAPI(NewOAMApplication())
	RegisterAPI(NewPayloadTypes())
	RegisterAPI(NewTarget())
	RegisterAPI(NewVelaQL())
	RegisterAPI(NewWebhook())
	RegisterAPI(NewRepository())
	RegisterAPI(NewCloudShell())

	// Authentication
	RegisterAPI(NewAuthentication())
	RegisterAPI(NewUser())
	RegisterAPI(NewServiceKey())
	RegisterAPI(NewTokenIntegration())
	RegisterAPI(NewScimSecret())
	RegisterAPI(NewScimSettings())
	RegisterAPI(NewScim())
	RegisterAPI(NewPortalTrust())
	RegisterAPI(NewSystemInfo(mode))
	RegisterAPI(NewCloudShellView())

	// RBAC
	RegisterAPI(NewRBAC())
	RegisterAPI(NewPermissionSet())
	RegisterAPI(NewGroupMapping())
	return append(beansOf(registeredAPI), NewWorkflow())
}

func beansOf(apis []Interface) []interface{} {
	beans := make([]interface{}, 0, len(apis))
	for i := range apis {
		beans = append(beans, apis[i])
	}
	return beans
}
