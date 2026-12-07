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
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type scimSecret struct {
	ScimSecretService service.ScimSecretService `inject:""`
	RbacService       service.RBACService       `inject:""`
}

// NewScimSecret is the API an admin manages the identity provider's SCIM secrets with.
func NewScimSecret() Interface {
	return &scimSecret{}
}

func (s *scimSecret) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/scim_secrets").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for the secrets an identity provider provisions users and groups with")

	tags := []string{"scim"}

	ws.Route(ws.GET("/").To(s.list).
		Doc("list SCIM secrets, without the secrets themselves").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("systemSetting", "update")).
		Returns(200, "OK", apis.ListScimSecretsResponse{}).
		Writes(apis.ListScimSecretsResponse{}))

	ws.Route(ws.POST("/").To(s.create).
		Doc("create a SCIM secret; the secret is in this response and nowhere else").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("systemSetting", "update")).
		Reads(apis.CreateScimSecretRequest{}).
		Returns(200, "OK", apis.CreateScimSecretResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Returns(409, "Conflict", bcode.Bcode{}).
		Writes(apis.CreateScimSecretResponse{}))

	ws.Route(ws.DELETE("/{scimSecretID}").To(s.delete).
		Doc("revoke a SCIM secret").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("systemSetting", "update")).
		Param(ws.PathParameter("scimSecretID", "the secret's id").DataType("string")).
		Returns(200, "OK", apis.EmptyResponse{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (s *scimSecret) list(req *restful.Request, res *restful.Response) {
	resp, err := s.ScimSecretService.ListScimSecrets(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *scimSecret) create(req *restful.Request, res *restful.Response) {
	var createReq apis.CreateScimSecretRequest
	if err := req.ReadEntity(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	creator, _ := utils.UsernameFrom(req.Request.Context())
	resp, err := s.ScimSecretService.CreateScimSecret(req.Request.Context(), creator, createReq)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *scimSecret) delete(req *restful.Request, res *restful.Response) {
	if err := s.ScimSecretService.DeleteScimSecret(req.Request.Context(), req.PathParameter("scimSecretID")); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.EmptyResponse{}); err != nil {
		bcode.ReturnError(req, res, err)
	}
}
