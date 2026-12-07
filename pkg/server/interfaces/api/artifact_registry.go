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

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type artifactRegistry struct {
	ArtifactRegistryService service.ArtifactRegistryService `inject:""`
	RbacService             service.RBACService             `inject:""`
	SysService              service.SystemInfoService       `inject:""`
}

// NewArtifactRegistry is the API for the OCI registries a portal watches.
func NewArtifactRegistry() Interface {
	return &artifactRegistry{}
}

func (a *artifactRegistry) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/artifact_registries").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for the OCI registries a portal watches for new versions")
	tags := []string{"artifact_registries"}
	name := ws.PathParameter("registryName", "the registry's name").DataType("string")

	ws.Route(ws.GET("/").To(a.list).
		Doc("list registries; credentials are never shown").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(a.RbacService.CheckPerm("artifactRegistry", "list")).
		Returns(200, "OK", apis.ListArtifactRegistriesResponse{}).
		Writes(apis.ListArtifactRegistriesResponse{}))
	ws.Route(ws.POST("/").To(a.create).
		Doc("add a registry").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(a.RbacService.CheckPerm("artifactRegistry", "create")).
		Reads(apis.CreateArtifactRegistryRequest{}).
		Returns(200, "OK", apis.ArtifactRegistry{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.ArtifactRegistry{}))
	ws.Route(ws.PUT("/{registryName}").To(a.update).
		Doc("change a registry; an empty password keeps the credentials kept").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(a.RbacService.CheckPerm("artifactRegistry", "update")).
		Reads(apis.UpdateArtifactRegistryRequest{}).
		Returns(200, "OK", apis.ArtifactRegistry{}).
		Writes(apis.ArtifactRegistry{}))
	ws.Route(ws.DELETE("/{registryName}").To(a.delete).
		Doc("remove a registry and its credentials").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(a.RbacService.CheckPerm("artifactRegistry", "delete")).
		Returns(200, "OK", apis.EmptyResponse{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	ws.Filter(releasesOn(a.SysService))
	return ws
}

func (a *artifactRegistry) list(req *restful.Request, res *restful.Response) {
	out, err := a.ArtifactRegistryService.ListArtifactRegistries(req.Request.Context())
	write(req, res, out, err)
}

func (a *artifactRegistry) create(req *restful.Request, res *restful.Response) {
	var create apis.CreateArtifactRegistryRequest
	if err := req.ReadEntity(&create); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := a.ArtifactRegistryService.CreateArtifactRegistry(req.Request.Context(), create)
	write(req, res, out, err)
}

func (a *artifactRegistry) update(req *restful.Request, res *restful.Response) {
	var update apis.UpdateArtifactRegistryRequest
	if err := req.ReadEntity(&update); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := a.ArtifactRegistryService.UpdateArtifactRegistry(req.Request.Context(), req.PathParameter("registryName"), update)
	write(req, res, out, err)
}

func (a *artifactRegistry) delete(req *restful.Request, res *restful.Response) {
	err := a.ArtifactRegistryService.DeleteArtifactRegistry(req.Request.Context(), req.PathParameter("registryName"))
	write(req, res, apis.EmptyResponse{}, err)
}
