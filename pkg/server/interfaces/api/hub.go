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

type hub struct {
	HubService  service.HubService  `inject:""`
	RbacService service.RBACService `inject:""`
}

// NewHub is the API a portal's admin manages its hubs with.
func NewHub() Interface {
	return &hub{}
}

func (h *hub) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/hubs").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for the hubs a portal serves")

	tags := []string{"hubs"}
	name := ws.PathParameter("hubName", "the hub's name, as in /hubs/<name>").DataType("string")

	// Every user holds hub list, to pick one: the list holds no keys.
	ws.Route(ws.GET("/").To(h.list).
		Doc("list hubs").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "list")).
		Returns(200, "OK", apis.ListHubsResponse{}).
		Writes(apis.ListHubsResponse{}))

	ws.Route(ws.POST("/join_tokens").To(h.joinToken).
		Doc("make a token one hub may join the portal with, within the hour").
		// It reads no body, so any content type is taken.
		Consumes("*/*").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "join")).
		Returns(200, "OK", apis.CreateJoinTokenResponse{}).
		Writes(apis.CreateJoinTokenResponse{}))

	ws.Route(ws.POST("/").To(h.create).
		Doc("add a hub, with a service key minted on that hub").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "create")).
		Reads(apis.CreateHubRequest{}).
		Returns(200, "OK", apis.HubBase{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.HubBase{}))

	ws.Route(ws.GET("/{hubName}").To(h.detail).
		Doc("detail a hub").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "detail")).
		Param(name).
		Returns(200, "OK", apis.HubBase{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.HubBase{}))

	ws.Route(ws.PUT("/{hubName}").To(h.update).
		Doc("update a hub; an empty key keeps the one it has").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "update")).
		Param(name).
		Reads(apis.UpdateHubRequest{}).
		Returns(200, "OK", apis.HubBase{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.HubBase{}))

	ws.Route(ws.DELETE("/{hubName}").To(h.delete).
		Doc("remove a hub and its key").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "delete")).
		Param(name).
		Returns(200, "OK", apis.EmptyResponse{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (h *hub) list(req *restful.Request, res *restful.Response) {
	ctx := req.Request.Context()
	resp, err := h.HubService.ListHubs(ctx)
	if user, ok := ctx.Value(&apis.CtxKeyUser).(string); err == nil && ok {
		err = h.HubService.MarkClosed(ctx, user, resp.Hubs)
	}
	write(req, res, resp, err)
}

func (h *hub) detail(req *restful.Request, res *restful.Response) {
	resp, err := h.HubService.GetHub(req.Request.Context(), req.PathParameter("hubName"))
	write(req, res, resp, err)
}

func (h *hub) create(req *restful.Request, res *restful.Response) {
	var createReq apis.CreateHubRequest
	if err := req.ReadEntity(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := h.HubService.CreateHub(req.Request.Context(), createReq)
	write(req, res, resp, err)
}

func (h *hub) update(req *restful.Request, res *restful.Response) {
	var updateReq apis.UpdateHubRequest
	if err := req.ReadEntity(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := h.HubService.UpdateHub(req.Request.Context(), req.PathParameter("hubName"), updateReq)
	write(req, res, resp, err)
}

func (h *hub) delete(req *restful.Request, res *restful.Response) {
	err := h.HubService.DeleteHub(req.Request.Context(), req.PathParameter("hubName"))
	write(req, res, apis.EmptyResponse{}, err)
}

type hubSettings struct {
	HubService  service.HubService        `inject:""`
	RbacService service.RBACService       `inject:""`
	SysService  service.SystemInfoService `inject:""`
}

// NewHubSettings is the API for how a portal lays out its hubs.
func NewHubSettings() Interface {
	return &hubSettings{}
}

func (h *hubSettings) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/hub_settings").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for how a portal lays out its hubs")

	tags := []string{"hubs"}

	// Every signed-in user reads the settings, to lay out the hub picker.
	ws.Route(ws.GET("/").To(h.get).
		Doc("get the hub settings").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.HubSettings{}).
		Writes(apis.HubSettings{}))

	ws.Route(ws.GET("/trust").To(h.trust).
		Doc("what each hub's portal trust should hold for this portal").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "create")).
		Returns(200, "OK", apis.PortalTrust{}).
		Writes(apis.PortalTrust{}))

	ws.Route(ws.PUT("/").To(h.update).
		Doc("update the hub settings").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(h.RbacService.CheckPerm("hub", "update")).
		Reads(apis.HubSettings{}).
		Returns(200, "OK", apis.HubSettings{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.HubSettings{}))

	ws.Route(ws.PUT("/release_path").To(h.releasePath).
		Doc("set the steps releases are deployed and promoted through").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(releasesOn(h.SysService)).
		Filter(h.RbacService.CheckPerm("hub", "update")).
		Reads(apis.ReleasePathRequest{}).
		Returns(200, "OK", apis.HubSettings{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.HubSettings{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (h *hubSettings) releasePath(req *restful.Request, res *restful.Response) {
	var p apis.ReleasePathRequest
	if err := req.ReadEntity(&p); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := h.HubService.UpdateReleasePath(req.Request.Context(), p.Steps)
	write(req, res, resp, err)
}

func (h *hubSettings) get(req *restful.Request, res *restful.Response) {
	resp, err := h.HubService.GetHubSettings(req.Request.Context())
	write(req, res, resp, err)
}

func (h *hubSettings) update(req *restful.Request, res *restful.Response) {
	var s apis.HubSettings
	if err := req.ReadEntity(&s); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := h.HubService.UpdateHubSettings(req.Request.Context(), s)
	write(req, res, resp, err)
}

func (h *hubSettings) trust(req *restful.Request, res *restful.Response) {
	resp, err := h.HubService.TrustForHubs(req.Request.Context())
	write(req, res, resp, err)
}

func (h *hub) joinToken(req *restful.Request, res *restful.Response) {
	creator, _ := utils.UsernameFrom(req.Request.Context())
	resp, err := h.HubService.CreateJoinToken(req.Request.Context(), creator)
	write(req, res, resp, err)
}

type hubJoin struct {
	HubService service.HubService `inject:""`
}

// NewHubJoin is where a hub adds itself to a portal with a join token, which
// stands in for signing in.
func NewHubJoin() Interface {
	return &hubJoin{}
}

func (h *hubJoin) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix + "/hub_join").
		Consumes(restful.MIME_JSON).
		Produces(restful.MIME_JSON).
		Doc("api for a hub adding itself to a portal")

	ws.Route(ws.POST("/").To(h.join).
		Doc("add the hub a join token is presented for; answers with what the hub should trust").
		Metadata(restfulspec.KeyOpenAPITags, []string{"hubs"}).
		Reads(apis.JoinHubRequest{}).
		Returns(200, "OK", apis.PortalTrust{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Returns(401, "Unauthorized", bcode.Bcode{}).
		Writes(apis.PortalTrust{}))
	return ws
}

func (h *hubJoin) join(req *restful.Request, res *restful.Response) {
	var joinReq apis.JoinHubRequest
	if err := req.ReadEntity(&joinReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&joinReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	resp, err := h.HubService.JoinHub(req.Request.Context(), joinReq)
	write(req, res, resp, err)
}
