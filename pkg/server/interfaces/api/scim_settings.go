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

type scimSettings struct {
	ScimService service.ScimService `inject:""`
	RbacService service.RBACService `inject:""`
}

// NewScimSettings is the API an admin sets what SCIM keeps of a person with.
func NewScimSettings() Interface {
	return &scimSettings{}
}

func (s *scimSettings) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/scim_settings").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for what SCIM keeps of the people it provisions")

	tags := []string{"scim"}

	ws.Route(ws.GET("/").To(s.get).
		Doc("the SCIM settings, and how many users hold each personal detail").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("systemSetting", "update")).
		Returns(200, "OK", apis.ScimSettingsResponse{}).
		Writes(apis.ScimSettingsResponse{}))

	ws.Route(ws.PUT("/").To(s.update).
		Doc("save the SCIM settings; a personal detail no longer kept is erased from every user").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("systemSetting", "update")).
		Reads(apis.ScimSettings{}).
		Returns(200, "OK", apis.ScimSettingsResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.ScimSettingsResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (s *scimSettings) get(req *restful.Request, res *restful.Response) {
	resp, err := s.ScimService.GetSettings(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *scimSettings) update(req *restful.Request, res *restful.Response) {
	var in apis.ScimSettings
	if err := req.ReadEntity(&in); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := s.ScimService.UpdateSettings(req.Request.Context(), in)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}
