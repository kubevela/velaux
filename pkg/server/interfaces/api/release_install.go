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
	restfulspec "github.com/emicklei/go-restful-openapi/v2"
	"github.com/emicklei/go-restful/v3"

	"github.com/kubevela/velaux/pkg/features"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type releaseInstall struct {
	ReleaseInstallService service.ReleaseInstallService `inject:""`
	RbacService           service.RBACService           `inject:""`
}

// NewReleaseInstall is the API a portal's releases install addons and modules on a hub with.
func NewReleaseInstall() Interface {
	return &releaseInstall{}
}

func (r *releaseInstall) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/release_installs").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for addons and crates installed by a portal's releases")
	tags := []string{"release_installs"}
	// A crate installs definitions, so pinning one needs what changing a
	// definition does. A dry run only says how the version, registry and
	// properties would change, so it needs only to read. The name's path
	// parameter is the one RBAC reads for that resource.
	for kind, perm := range map[string][3]string{"addon": {"addon", "enable", "addonName"}, "crate": {"definition", "update", "definitionName"}} {
		kind, param := kind, perm[2]
		apply, read := r.RbacService.CheckPerm(perm[0], perm[1]), r.RbacService.CheckPerm(perm[0], "detail")
		ws.Route(ws.PUT("/"+kind+"/{"+param+"}").To(func(req *restful.Request, res *restful.Response) { r.apply(kind, req.PathParameter(param), req, res) }).
			Doc("pin an "+kind+" to a version from one of this hub's registries, installing it where it is not").
			Metadata(restfulspec.KeyOpenAPITags, tags).
			Param(ws.PathParameter(param, "the "+kind+"'s name").DataType("string")).
			Param(ws.QueryParameter("dryRun", "only say what would change").DataType("boolean")).
			Filter(func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
				if req.QueryParameter("dryRun") == "true" {
					read(req, res, chain)
					return
				}
				apply(req, res, chain)
			}).
			Reads(apis.ApplyInstallRequest{}).
			Returns(200, "OK", apis.ApplyDefinitionResponse{}).
			Returns(400, "Bad Request", bcode.Bcode{}).
			Writes(apis.ApplyDefinitionResponse{}))
	}
	ws.Filter(authCheckFilter)
	ws.Filter(rolloutsGate)
	return ws
}

func (r *releaseInstall) apply(kind, name string, req *restful.Request, res *restful.Response) {
	var body apis.ApplyInstallRequest
	if err := req.ReadEntity(&body); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := r.ReleaseInstallService.ApplyInstall(req.Request.Context(), kind, name, body, req.QueryParameter("dryRun") == "true")
	write(req, res, out, err)
}

// rolloutsGate refuses an install from a rollout while VelaUX runs without the
// EnableRollouts feature gate.
func rolloutsGate(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
	if !features.APIServerFeatureGate.Enabled(features.APIServerEnableRollouts) {
		bcode.ReturnError(req, res, bcode.ErrRolloutsNotEnabled)
		return
	}
	chain.ProcessFilter(req, res)
}
