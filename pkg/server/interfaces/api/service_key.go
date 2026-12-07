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

	restfulspec "github.com/emicklei/go-restful-openapi/v2"
	"github.com/emicklei/go-restful/v3"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type serviceKey struct {
	ServiceKeyService  service.ServiceKeyService  `inject:""`
	RbacService        service.RBACService        `inject:""`
	PortalTrustService service.PortalTrustService `inject:""`
}

// NewServiceKey is the API an admin manages service keys with.
func NewServiceKey() Interface {
	return &serviceKey{}
}

func (s *serviceKey) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/service_keys").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for the keys machines call VelaUX with")

	tags := []string{"serviceKeys"}

	ws.Route(ws.GET("/").To(s.list).
		Doc("list service keys, without their secrets").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("serviceKey", "list")).
		Returns(200, "OK", apis.ListServiceKeysResponse{}).
		Writes(apis.ListServiceKeysResponse{}))

	ws.Route(ws.POST("/").To(s.create).
		Doc("create a service key; the key is in this response and nowhere else").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("serviceKey", "create")).
		Reads(apis.CreateServiceKeyRequest{}).
		Returns(200, "OK", apis.CreateServiceKeyResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.CreateServiceKeyResponse{}))

	ws.Route(ws.GET("/self").To(s.self).
		Doc("the service key the request is made with, without its secret").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.ServiceKeyBase{}).
		Returns(401, "Unauthorized", bcode.Bcode{}).
		Writes(apis.ServiceKeyBase{}))

	ws.Route(ws.GET("/self/trust").To(s.trust).
		Doc("how this hub tells who the key's portal calls for, for the portal to check").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.PortalTrust{}).
		Returns(401, "Unauthorized", bcode.Bcode{}).
		Writes(apis.PortalTrust{}))

	ws.Route(ws.POST("/self/rotate").To(s.rotate).
		Doc("replace the service key the request is made with; the old one ends an hour later").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.CreateServiceKeyResponse{}).
		Returns(401, "Unauthorized", bcode.Bcode{}).
		Returns(409, "Conflict", bcode.Bcode{}).
		Writes(apis.CreateServiceKeyResponse{}))

	ws.Route(ws.DELETE("/{serviceKeyID}").To(s.delete).
		Doc("revoke a service key").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("serviceKey", "delete")).
		Param(ws.PathParameter("serviceKeyID", "the key's id").DataType("string")).
		Returns(200, "OK", apis.EmptyResponse{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (s *serviceKey) list(req *restful.Request, res *restful.Response) {
	resp, err := s.ServiceKeyService.ListServiceKeys(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

// portalKeyAllowed is nil unless a key of scope is a portal key and the
// caller may not set the portal trust: a portal key acts for whoever the
// portal proves, so it is as strong as the trust itself.
func portalKeyAllowed(ctx context.Context, rbac service.RBACService, scope string) error {
	if scope != model.ServiceKeyScopePortal {
		return nil
	}
	ok, err := rbac.Allows(ctx, "portalTrust", func(string) string { return "" }, "update")
	if err != nil {
		return err
	}
	if !ok {
		return bcode.ErrForbidden
	}
	return nil
}

func (s *serviceKey) create(req *restful.Request, res *restful.Response) {
	var createReq apis.CreateServiceKeyRequest
	if err := req.ReadEntity(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := portalKeyAllowed(req.Request.Context(), s.RbacService, createReq.Scope); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	creator, _ := utils.UsernameFrom(req.Request.Context())
	resp, err := s.ServiceKeyService.CreateServiceKey(req.Request.Context(), creator, createReq)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *serviceKey) delete(req *restful.Request, res *restful.Response) {
	if err := s.ServiceKeyService.DeleteServiceKey(req.Request.Context(), req.PathParameter("serviceKeyID")); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.EmptyResponse{}); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

// keyID is the service key a request was made with, if any.
func keyID(req *restful.Request) (string, bool) {
	id, ok := req.Request.Context().Value(&apis.CtxKeyServiceKey).(string)
	return id, ok && id != ""
}

func (s *serviceKey) self(req *restful.Request, res *restful.Response) {
	id, ok := keyID(req)
	if !ok {
		bcode.ReturnError(req, res, bcode.ErrServiceKeyInvalid)
		return
	}
	resp, err := s.ServiceKeyService.GetServiceKey(req.Request.Context(), id)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *serviceKey) trust(req *restful.Request, res *restful.Response) {
	if _, ok := keyID(req); !ok {
		bcode.ReturnError(req, res, bcode.ErrServiceKeyInvalid)
		return
	}
	resp, err := s.PortalTrustService.GetPortalTrust(req.Request.Context())
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (s *serviceKey) rotate(req *restful.Request, res *restful.Response) {
	id, ok := keyID(req)
	if !ok {
		bcode.ReturnError(req, res, bcode.ErrServiceKeyInvalid)
		return
	}
	resp, err := s.ServiceKeyService.RotateServiceKey(req.Request.Context(), id)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(resp); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

type portalTrustAPI struct {
	PortalTrustService service.PortalTrustService `inject:""`
	RbacService        service.RBACService        `inject:""`
}

// NewPortalTrust is the API for how a hub tells who a portal is calling for.
func NewPortalTrust() Interface {
	return &portalTrustAPI{}
}

func (p *portalTrustAPI) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/portal_trust").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for how this hub tells who a portal is calling for")

	tags := []string{"serviceKeys"}

	ws.Route(ws.GET("/").To(p.get).
		Doc("get the portal trust").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(p.RbacService.CheckPerm("portalTrust", "detail")).
		Returns(200, "OK", apis.PortalTrust{}).
		Writes(apis.PortalTrust{}))

	ws.Route(ws.PUT("/").To(p.update).
		Doc("set the login provider and portal key this hub trusts").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(p.RbacService.CheckPerm("portalTrust", "update")).
		Reads(apis.PortalTrust{}).
		Returns(200, "OK", apis.PortalTrust{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.PortalTrust{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (p *portalTrustAPI) get(req *restful.Request, res *restful.Response) {
	resp, err := p.PortalTrustService.GetPortalTrust(req.Request.Context())
	write(req, res, resp, err)
}

func (p *portalTrustAPI) update(req *restful.Request, res *restful.Response) {
	var t apis.PortalTrust
	if err := req.ReadEntity(&t); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := p.PortalTrustService.UpdatePortalTrust(req.Request.Context(), t)
	write(req, res, resp, err)
}
