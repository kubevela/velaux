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

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type permissionSet struct {
	PermissionSetService service.PermissionSetService `inject:""`
	RbacService          service.RBACService          `inject:""`
}

// NewPermissionSet is the API for permission sets and their grants.
func NewPermissionSet() Interface {
	return &permissionSet{}
}

func (s *permissionSet) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/permission_sets").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for permission sets: rules defined once, granted in one project or in every project")

	tags := []string{"permissionSets"}
	setName := ws.PathParameter("setName", "the permission set").DataType("string").Required(true)
	project := ws.QueryParameter("project", "the project the grant is in; * or none for every project").DataType("string")

	ws.Route(ws.GET("/").To(s.list).
		Doc("list permission sets; with a project, for granting in it").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(inProjectOrPlatform(s.RbacService, "list", "list")).
		Param(ws.QueryParameter("project", "the project the sets are listed for").DataType("string")).
		Returns(200, "OK", apis.ListPermissionSetsResponse{}).
		Writes(apis.ListPermissionSetsResponse{}))

	ws.Route(ws.POST("/").To(s.create).
		Doc("create a permission set").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("permissionSet", "create")).
		Reads(apis.PermissionSetRequest{}).
		Returns(200, "OK", apis.PermissionSet{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.PermissionSet{}))

	ws.Route(ws.GET("/{setName}").To(s.detail).
		Doc("detail a permission set").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("permissionSet", "detail")).
		Param(setName).
		Returns(200, "OK", apis.PermissionSet{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.PermissionSet{}))

	ws.Route(ws.PUT("/{setName}").To(s.update).
		Doc("replace a permission set's rules; every grant of it takes the change").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("permissionSet", "update")).
		Param(setName).
		Reads(apis.PermissionSetRequest{}).
		Returns(200, "OK", apis.PermissionSet{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.PermissionSet{}))

	ws.Route(ws.DELETE("/{setName}").To(s.delete).
		Doc("delete a permission set no grant names").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("permissionSet", "delete")).
		Param(setName).
		Returns(200, "OK", apis.EmptyResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Route(ws.GET("/{setName}/grants").To(s.listGrants).
		Doc("list a permission set's grants, in one project or in all").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(inProjectOrPlatform(s.RbacService, "list", "detail")).
		Param(setName).Param(project).
		Returns(200, "OK", apis.ListGrantsResponse{}).
		Writes(apis.ListGrantsResponse{}))

	ws.Route(ws.POST("/{setName}/grants").To(s.grant).
		Doc("grant a permission set to a user, an IdP group or a service account").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(inProjectOrPlatform(s.RbacService, "grant", "grant")).
		Param(setName).Param(project).
		Reads(apis.CreateGrantRequest{}).
		Returns(200, "OK", apis.PermissionSetGrant{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.PermissionSetGrant{}))

	ws.Route(ws.DELETE("/{setName}/grants/{grantID}").To(s.revoke).
		Doc("revoke a grant").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(inProjectOrPlatform(s.RbacService, "grant", "grant")).
		Param(setName).Param(project).
		Param(ws.PathParameter("grantID", "the grant").DataType("string").Required(true)).
		Returns(200, "OK", apis.EmptyResponse{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

// inProjectOrPlatform checks project/permissionSet's projectAction for a
// request naming one project, and permissionSet's platformAction for one
// naming every project or none.
func inProjectOrPlatform(rbac service.RBACService, projectAction, platformAction string) restful.FilterFunction {
	project := rbac.CheckPerm("project/permissionSet", projectAction)
	platform := rbac.CheckPerm("permissionSet", platformAction)
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		if p := req.QueryParameter("project"); p != "" && p != model.AllProjects {
			project(req, res, chain)
			return
		}
		platform(req, res, chain)
	}
}

// grantProject is the project a grant request is in: the one named, or every
// project.
func grantProject(req *restful.Request) string {
	if p := req.QueryParameter("project"); p != "" {
		return p
	}
	return model.AllProjects
}

func (s *permissionSet) list(req *restful.Request, res *restful.Response) {
	sets, err := s.PermissionSetService.ListPermissionSets(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.ListPermissionSetsResponse{PermissionSets: sets}); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) readRequest(req *restful.Request) (apis.PermissionSetRequest, error) {
	var body apis.PermissionSetRequest
	if err := req.ReadEntity(&body); err != nil {
		return body, err
	}
	if name := req.PathParameter("setName"); name != "" {
		body.Name = name
	}
	return body, validate.Struct(&body)
}

func (s *permissionSet) create(req *restful.Request, res *restful.Response) {
	body, err := s.readRequest(req)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	set, err := s.PermissionSetService.CreatePermissionSet(req.Request.Context(), body)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(set); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) detail(req *restful.Request, res *restful.Response) {
	set, err := s.PermissionSetService.GetPermissionSet(req.Request.Context(), req.PathParameter("setName"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(set); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) update(req *restful.Request, res *restful.Response) {
	body, err := s.readRequest(req)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	set, err := s.PermissionSetService.UpdatePermissionSet(req.Request.Context(), req.PathParameter("setName"), body)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(set); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) delete(req *restful.Request, res *restful.Response) {
	if err := s.PermissionSetService.DeletePermissionSet(req.Request.Context(), req.PathParameter("setName")); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.EmptyResponse{}); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) listGrants(req *restful.Request, res *restful.Response) {
	grants, err := s.PermissionSetService.ListGrants(req.Request.Context(), req.PathParameter("setName"), req.QueryParameter("project"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.ListGrantsResponse{Grants: grants}); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) grant(req *restful.Request, res *restful.Response) {
	var body apis.CreateGrantRequest
	if err := req.ReadEntity(&body); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&body); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	creator, _ := utils.UsernameFrom(req.Request.Context())
	g, err := s.PermissionSetService.Grant(req.Request.Context(), req.PathParameter("setName"), grantProject(req), creator, body.Subject)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(g); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *permissionSet) revoke(req *restful.Request, res *restful.Response) {
	// A project's grant is revoked in that project alone; the platform revokes any.
	project := req.QueryParameter("project")
	if project == model.AllProjects {
		project = ""
	}
	if err := s.PermissionSetService.Revoke(req.Request.Context(), req.PathParameter("setName"), req.PathParameter("grantID"), project); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.EmptyResponse{}); err != nil {
		bcode.ReturnError(req, res, err)
	}
}
