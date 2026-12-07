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

type tokenIntegration struct {
	TokenIntegrationService service.TokenIntegrationService `inject:""`
	MachineAccessService    service.MachineAccessService    `inject:""`
	RbacService             service.RBACService             `inject:""`
}

// NewTokenIntegration is the API an admin manages token integrations and
// how machines may sign in with.
func NewTokenIntegration() Interface {
	return &tokenIntegration{}
}

func (t *tokenIntegration) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/token_integrations").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for the providers whose tokens machines sign in with")

	tags := []string{"tokenIntegrations"}
	name := ws.PathParameter("integrationName", "the token integration's name").DataType("string")

	ws.Route(ws.GET("/").To(t.list).
		Doc("list token integrations and their rules").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "list")).
		Returns(200, "OK", apis.ListTokenIntegrationsResponse{}).
		Writes(apis.ListTokenIntegrationsResponse{}))

	ws.Route(ws.POST("/").To(t.create).
		Doc("create a token integration").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "create")).
		Reads(apis.TokenIntegration{}).
		Returns(200, "OK", apis.TokenIntegration{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.TokenIntegration{}))

	ws.Route(ws.POST("/test_token").To(t.testToken).
		Doc("say what a token would sign in as, or why not, signing nothing in").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "list")).
		Reads(apis.TestTokenRequest{}).
		Returns(200, "OK", apis.TokenTestResult{}).
		Writes(apis.TokenTestResult{}))

	ws.Route(ws.GET("/machine_access").To(t.getAccess).
		Doc("how machines may sign in here: whether access keys are switched off, and whether rules may use globs").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "list")).
		Returns(200, "OK", apis.MachineAccess{}).
		Writes(apis.MachineAccess{}))

	ws.Route(ws.PUT("/machine_access").To(t.updateAccess).
		Doc("change how machines may sign in here").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "update")).
		Reads(apis.MachineAccess{}).
		Returns(200, "OK", apis.MachineAccess{}).
		Writes(apis.MachineAccess{}))

	ws.Route(ws.GET("/{integrationName}").To(t.get).
		Doc("a token integration and its rules").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "detail")).
		Param(name).
		Returns(200, "OK", apis.TokenIntegration{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.TokenIntegration{}))

	ws.Route(ws.PUT("/{integrationName}").To(t.update).
		Doc("replace a token integration's settings and rules").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "update")).
		Param(name).
		Reads(apis.TokenIntegration{}).
		Returns(200, "OK", apis.TokenIntegration{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.TokenIntegration{}))

	ws.Route(ws.DELETE("/{integrationName}").To(t.delete).
		Doc("delete a token integration; its tokens sign in no more").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(t.RbacService.CheckPerm("tokenIntegration", "delete")).
		Param(name).
		Returns(200, "OK", apis.EmptyResponse{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (t *tokenIntegration) list(req *restful.Request, res *restful.Response) {
	resp, err := t.TokenIntegrationService.ListTokenIntegrations(req.Request.Context())
	write(req, res, resp, err)
}

func (t *tokenIntegration) get(req *restful.Request, res *restful.Response) {
	resp, err := t.TokenIntegrationService.GetTokenIntegration(req.Request.Context(), req.PathParameter("integrationName"))
	write(req, res, resp, err)
}

// readIntegration is the integration a request body holds, checked.
func readIntegration(req *restful.Request) (apis.TokenIntegration, error) {
	var in apis.TokenIntegration
	if err := req.ReadEntity(&in); err != nil {
		return in, err
	}
	return in, validate.Struct(&in)
}

func (t *tokenIntegration) create(req *restful.Request, res *restful.Response) {
	in, err := readIntegration(req)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := t.TokenIntegrationService.CreateTokenIntegration(req.Request.Context(), in)
	write(req, res, resp, err)
}

func (t *tokenIntegration) update(req *restful.Request, res *restful.Response) {
	in, err := readIntegration(req)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := t.TokenIntegrationService.UpdateTokenIntegration(req.Request.Context(), req.PathParameter("integrationName"), in)
	write(req, res, resp, err)
}

func (t *tokenIntegration) delete(req *restful.Request, res *restful.Response) {
	err := t.TokenIntegrationService.DeleteTokenIntegration(req.Request.Context(), req.PathParameter("integrationName"))
	write(req, res, apis.EmptyResponse{}, err)
}

func (t *tokenIntegration) testToken(req *restful.Request, res *restful.Response) {
	var body apis.TestTokenRequest
	if err := req.ReadEntity(&body); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := t.TokenIntegrationService.TestToken(req.Request.Context(), body.Token)
	write(req, res, resp, err)
}

func (t *tokenIntegration) getAccess(req *restful.Request, res *restful.Response) {
	resp, err := t.MachineAccessService.GetMachineAccess(req.Request.Context())
	write(req, res, resp, err)
}

func (t *tokenIntegration) updateAccess(req *restful.Request, res *restful.Response) {
	var body apis.MachineAccess
	if err := req.ReadEntity(&body); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := t.MachineAccessService.UpdateMachineAccess(req.Request.Context(), body)
	write(req, res, resp, err)
}
