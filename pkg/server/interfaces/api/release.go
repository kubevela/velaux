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

type release struct {
	ReleaseService service.ReleaseService    `inject:""`
	RbacService    service.RBACService       `inject:""`
	SysService     service.SystemInfoService `inject:""`
}

// NewRelease is the API that stages changes on a portal and takes them along
// its release path.
func NewRelease() Interface {
	return &release{}
}

func (r *release) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/releases").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for staging changes and taking them along the release path")
	tags := []string{"releases"}
	id := ws.PathParameter("releaseID", "the release's id").DataType("string")
	move := func(b *restful.RouteBuilder, doc string) *restful.RouteBuilder {
		return b.Doc(doc).
			Consumes("*/*").
			Metadata(restfulspec.KeyOpenAPITags, tags).
			Param(id).
			Filter(r.RbacService.CheckPerm("release", "update")).
			Returns(200, "OK", apis.Release{}).
			Returns(409, "Conflicts not yet acknowledged", bcode.Bcode{}).
			Writes(apis.Release{})
	}

	ws.Route(ws.GET("/").To(r.list).
		Doc("list releases, newest first").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(r.RbacService.CheckPerm("release", "list")).
		Returns(200, "OK", apis.ListReleasesResponse{}).
		Writes(apis.ListReleasesResponse{}))
	ws.Route(ws.POST("/").To(r.stage).
		Doc("stage a change, checking it against every hub on the release path").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(r.RbacService.CheckPerm("release", "create")).
		Reads(apis.StageReleaseRequest{}).
		Returns(200, "OK", apis.Release{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.Release{}))
	ws.Route(ws.GET("/{releaseID}").To(r.detail).
		Doc("detail a release").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(id).
		Filter(r.RbacService.CheckPerm("release", "detail")).
		Returns(200, "OK", apis.Release{}).
		Writes(apis.Release{}))
	ws.Route(move(ws.POST("/{releaseID}/deploy").To(r.deploy), "apply a staged release to the first step"))
	ws.Route(move(ws.POST("/{releaseID}/promote").To(r.promote), "apply a deployed release to the next step, or again to a step that failed"))
	ws.Route(move(ws.POST("/{releaseID}/stop").To(r.stop), "stop a release where it is"))
	// A conflict's id holds a slash, kind/hub, so it takes the rest of the path.
	ws.Route(move(ws.POST("/{releaseID}/conflicts/{conflictKind}/{conflictOf}/acknowledge").To(r.acknowledge), "let a release past one of its conflicts").
		Param(ws.PathParameter("conflictKind", "drift, in-flight or wont-apply").DataType("string")).
		Param(ws.PathParameter("conflictOf", "the hub, or for in-flight the other release").DataType("string")))

	ws.Filter(authCheckFilter)
	ws.Filter(releasesOn(r.SysService))
	return ws
}

// releasesOn refuses every call to releases while VelaUX runs without the
// EnableRollouts feature gate, or an admin has the feature switched off; what
// releases keep stays, for when it is on.
func releasesOn(sys service.SystemInfoService) restful.FilterFunction {
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		if !features.APIServerFeatureGate.Enabled(features.APIServerEnableRollouts) {
			bcode.ReturnError(req, res, bcode.ErrRolloutsNotEnabled)
			return
		}
		on, err := sys.ExperimentalEnabled(req.Request.Context(), service.ExperimentalReleases)
		if err != nil {
			bcode.ReturnError(req, res, err)
			return
		}
		if !on {
			bcode.ReturnError(req, res, bcode.ErrReleasesOff)
			return
		}
		chain.ProcessFilter(req, res)
	}
}

func (r *release) user(req *restful.Request) string {
	name, _ := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	return name
}

func (r *release) list(req *restful.Request, res *restful.Response) {
	out, err := r.ReleaseService.ListReleases(req.Request.Context())
	write(req, res, out, err)
}

func (r *release) stage(req *restful.Request, res *restful.Response) {
	var stage apis.StageReleaseRequest
	if err := req.ReadEntity(&stage); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := r.ReleaseService.StageRelease(req.Request.Context(), r.user(req), stage)
	write(req, res, out, err)
}

func (r *release) detail(req *restful.Request, res *restful.Response) {
	out, err := r.ReleaseService.GetRelease(req.Request.Context(), req.PathParameter("releaseID"))
	write(req, res, out, err)
}

func (r *release) deploy(req *restful.Request, res *restful.Response) {
	out, err := r.ReleaseService.DeployRelease(req.Request.Context(), r.user(req), req.PathParameter("releaseID"))
	write(req, res, out, err)
}

func (r *release) promote(req *restful.Request, res *restful.Response) {
	out, err := r.ReleaseService.PromoteRelease(req.Request.Context(), r.user(req), req.PathParameter("releaseID"))
	write(req, res, out, err)
}

func (r *release) stop(req *restful.Request, res *restful.Response) {
	out, err := r.ReleaseService.StopRelease(req.Request.Context(), r.user(req), req.PathParameter("releaseID"))
	write(req, res, out, err)
}

func (r *release) acknowledge(req *restful.Request, res *restful.Response) {
	conflict := req.PathParameter("conflictKind") + "/" + req.PathParameter("conflictOf")
	out, err := r.ReleaseService.AcknowledgeConflict(req.Request.Context(), r.user(req), req.PathParameter("releaseID"), conflict)
	write(req, res, out, err)
}
