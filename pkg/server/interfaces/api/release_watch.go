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

type releaseWatch struct {
	ReleaseWatchService service.ReleaseWatchService `inject:""`
	RbacService         service.RBACService         `inject:""`
	SysService          service.SystemInfoService   `inject:""`
}

// NewReleaseWatch is the API for watches that stage new addon and crate versions.
func NewReleaseWatch() Interface {
	return &releaseWatch{}
}

func (w *releaseWatch) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/release_watches").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for watching registries and staging a release of each new version")
	tags := []string{"release_watches"}
	name := ws.PathParameter("watchName", "the watch's name").DataType("string")

	ws.Route(ws.GET("/").To(w.list).
		Doc("list release watches").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(w.RbacService.CheckPerm("releaseWatch", "list")).
		Returns(200, "OK", apis.ListReleaseWatchesResponse{}).
		Writes(apis.ListReleaseWatchesResponse{}))
	ws.Route(ws.POST("/").To(w.create).
		Doc("add a release watch").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(w.RbacService.CheckPerm("releaseWatch", "create")).
		Reads(apis.CreateReleaseWatchRequest{}).
		Returns(200, "OK", apis.ReleaseWatch{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.ReleaseWatch{}))
	ws.Route(ws.GET("/{watchName}").To(w.detail).
		Doc("detail a release watch").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(w.RbacService.CheckPerm("releaseWatch", "detail")).
		Returns(200, "OK", apis.ReleaseWatch{}).
		Writes(apis.ReleaseWatch{}))
	ws.Route(ws.PUT("/{watchName}").To(w.update).
		Doc("change a release watch").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(w.RbacService.CheckPerm("releaseWatch", "update")).
		Reads(apis.CreateReleaseWatchRequest{}).
		Returns(200, "OK", apis.ReleaseWatch{}).
		Writes(apis.ReleaseWatch{}))
	ws.Route(ws.DELETE("/{watchName}").To(w.delete).
		Doc("remove a release watch; the releases it staged stay").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(w.RbacService.CheckPerm("releaseWatch", "delete")).
		Returns(200, "OK", apis.EmptyResponse{}).
		Writes(apis.EmptyResponse{}))
	ws.Route(ws.POST("/{watchName}/check").To(w.check).
		Doc("read the watched repository now, staging its newest version if new").
		Consumes("*/*").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(w.RbacService.CheckPerm("releaseWatch", "update")).
		Returns(200, "OK", apis.ReleaseWatch{}).
		Writes(apis.ReleaseWatch{}))
	ws.Route(ws.POST("/{watchName}/stage").To(w.stage).
		Doc("stage one version the watched repository holds, as the caller").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(name).
		Filter(w.RbacService.CheckPerm("release", "create")).
		Reads(apis.StageWatchedVersionRequest{}).
		Returns(200, "OK", apis.Release{}).
		Writes(apis.Release{}))

	ws.Filter(authCheckFilter)
	ws.Filter(releasesOn(w.SysService))
	return ws
}

func (w *releaseWatch) list(req *restful.Request, res *restful.Response) {
	out, err := w.ReleaseWatchService.ListReleaseWatches(req.Request.Context())
	write(req, res, out, err)
}

func (w *releaseWatch) create(req *restful.Request, res *restful.Response) {
	var create apis.CreateReleaseWatchRequest
	if err := req.ReadEntity(&create); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := w.ReleaseWatchService.CreateReleaseWatch(req.Request.Context(), create)
	write(req, res, out, err)
}

func (w *releaseWatch) detail(req *restful.Request, res *restful.Response) {
	out, err := w.ReleaseWatchService.GetReleaseWatch(req.Request.Context(), req.PathParameter("watchName"))
	write(req, res, out, err)
}

func (w *releaseWatch) update(req *restful.Request, res *restful.Response) {
	var update apis.CreateReleaseWatchRequest
	if err := req.ReadEntity(&update); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := w.ReleaseWatchService.UpdateReleaseWatch(req.Request.Context(), req.PathParameter("watchName"), update)
	write(req, res, out, err)
}

func (w *releaseWatch) delete(req *restful.Request, res *restful.Response) {
	err := w.ReleaseWatchService.DeleteReleaseWatch(req.Request.Context(), req.PathParameter("watchName"))
	write(req, res, apis.EmptyResponse{}, err)
}

func (w *releaseWatch) check(req *restful.Request, res *restful.Response) {
	out, err := w.ReleaseWatchService.CheckReleaseWatch(req.Request.Context(), req.PathParameter("watchName"))
	write(req, res, out, err)
}

func (w *releaseWatch) stage(req *restful.Request, res *restful.Response) {
	var stage apis.StageWatchedVersionRequest
	if err := req.ReadEntity(&stage); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	user, _ := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	out, err := w.ReleaseWatchService.StageWatchedVersion(req.Request.Context(), user, req.PathParameter("watchName"), stage.Version)
	write(req, res, out, err)
}
