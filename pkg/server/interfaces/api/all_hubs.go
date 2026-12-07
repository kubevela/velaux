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
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	restfulspec "github.com/emicklei/go-restful-openapi/v2"
	"github.com/emicklei/go-restful/v3"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

type allHubs struct {
	AllHubsService service.AllHubsService `inject:""`
	UserService    service.UserService    `inject:""`
}

// NewAllHubs is the API that reads across every hub a portal serves.
func NewAllHubs() Interface {
	return &allHubs{}
}

func (f *allHubs) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/all").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for reading across a portal's hubs")

	tags := []string{"allhubs"}

	// Each hub checks the user's own permissions; the portal adds none.
	ws.Route(ws.GET("/applications").To(f.applications).
		Doc("list every hub's applications, as the signed-in user").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.QueryParameter("hub", "read only this hub").DataType("string")).
		Param(ws.QueryParameter("fresh", "read every hub again, not a recent answer").DataType("boolean")).
		Param(ws.QueryParameter("stream", "send each hub's part as a line of NDJSON as that hub answers").DataType("boolean")).
		Param(ws.QueryParameter("limit", "page the answer: the most items on this page, up to 500").DataType("integer")).
		Param(ws.QueryParameter("cursor", "the next of the page before, when paging").DataType("string")).
		Param(ws.QueryParameter("q", "when paging, keep items whose name, alias or description holds this").DataType("string")).
		Param(ws.QueryParameter("hubLabels", "when paging, read only hubs carrying every one, key=value, comma-separated").DataType("string")).
		Param(ws.QueryParameter("labels", "when paging, keep applications carrying every one, key=value, comma-separated").DataType("string")).
		Param(ws.QueryParameter("health", "when paging, keep applications in this health").DataType("string")).
		Returns(200, "OK", apis.AllHubsApplicationsResponse{}).
		Writes(apis.AllHubsApplicationsResponse{}))

	ws.Route(ws.GET("/{resource}").To(f.list).
		Doc("list projects, clusters, definitions or enabled addons from every hub, as the signed-in user").
		Param(ws.PathParameter("resource", "projects, clusters, definitions or addons").DataType("string")).
		Param(ws.QueryParameter("type", "the definition type, for definitions").DataType("string")).
		Param(ws.QueryParameter("hub", "read only this hub").DataType("string")).
		Param(ws.QueryParameter("fresh", "read every hub again, not a recent answer").DataType("boolean")).
		Param(ws.QueryParameter("stream", "send each hub's part as a line of NDJSON as that hub answers").DataType("boolean")).
		Param(ws.QueryParameter("limit", "page the answer: the most items on this page, up to 500").DataType("integer")).
		Param(ws.QueryParameter("cursor", "the next of the page before, when paging").DataType("string")).
		Param(ws.QueryParameter("q", "when paging, keep items whose name, alias or description holds this").DataType("string")).
		Param(ws.QueryParameter("hubLabels", "when paging, read only hubs carrying every one, key=value, comma-separated").DataType("string")).
		Param(ws.QueryParameter("order", "when paging, name: by name then hub, each name whole on one page, limit and total counting names").DataType("string")).
		Param(ws.QueryParameter("group", "when paging definitions or addons, name: each name once in groups, with the versions hubs hold and no spec").DataType("string")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.AllHubsListResponse{}).
		Writes(apis.AllHubsListResponse{}))

	ws.Route(ws.GET("/{resource}/{name}/versions/{id}").To(f.version).
		Doc("one version of a definition or addon across hubs: what it holds and the hubs holding it").
		Param(ws.PathParameter("resource", "definitions or addons").DataType("string")).
		Param(ws.PathParameter("name", "the definition or addon").DataType("string")).
		Param(ws.PathParameter("id", "the version's id, from a grouped page").DataType("string")).
		Param(ws.QueryParameter("type", "the definition type, for definitions").DataType("string")).
		Param(ws.QueryParameter("hub", "read only this hub").DataType("string")).
		Param(ws.QueryParameter("hubLabels", "read only hubs carrying every one, key=value, comma-separated").DataType("string")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.HubVersionSpec{}).
		Writes(apis.HubVersionSpec{}))

	ws.Filter(authCheckFilter)
	ws.Filter(f.enabledUser)
	return ws
}

// enabledUser lets only a user who still exists and is enabled read across
// hubs. These routes have no role check to do it, and answers are cached, so
// the hubs alone would not stop a disabled user's sign-in while it lasts. A
// key's call is let through to the hubs, which hold it to the key's sets.
func (f *allHubs) enabledUser(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
	name, _ := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	user, err := f.UserService.GetUser(req.Request.Context(), name)
	if err != nil {
		bcode.ReturnError(req, res, bcode.ErrUnauthorized)
		return
	}
	if user.Disabled {
		bcode.ReturnError(req, res, bcode.ErrUserDisabled)
		return
	}
	if limit := service.KeyLimitFrom(req.Request.Context()); limit != nil {
		limit.Pass()
	}
	chain.ProcessFilter(req, res)
}

func (f *allHubs) applications(req *restful.Request, res *restful.Response) {
	user, _ := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	if queryFlag(req, "stream") {
		stream(req, res, func(emit func(interface{})) error {
			return f.AllHubsService.StreamApplications(req.Request.Context(), user, hubRead(req), func(p *apis.AllHubsApplicationsResponse) { emit(p) })
		})
		return
	}
	if page, ok, err := hubPage(req); err != nil || ok {
		if err != nil {
			bcode.ReturnError(req, res, err)
			return
		}
		resp, err := f.AllHubsService.PageApplications(req.Request.Context(), user, hubRead(req), page)
		write(req, res, resp, err)
		return
	}
	resp, err := f.AllHubsService.AllHubsApplications(req.Request.Context(), user, hubRead(req))
	write(req, res, resp, err)
}

func (f *allHubs) list(req *restful.Request, res *restful.Response) {
	user, _ := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	params := map[string]string{"type": req.QueryParameter("type")}
	if queryFlag(req, "stream") {
		stream(req, res, func(emit func(interface{})) error {
			return f.AllHubsService.StreamList(req.Request.Context(), user, req.PathParameter("resource"), params, hubRead(req), func(p *apis.AllHubsListResponse) { emit(p) })
		})
		return
	}
	if page, ok, err := hubPage(req); err != nil || ok {
		if err != nil {
			bcode.ReturnError(req, res, err)
			return
		}
		resp, err := f.AllHubsService.PageList(req.Request.Context(), user, req.PathParameter("resource"), params, hubRead(req), page)
		write(req, res, resp, err)
		return
	}
	resp, err := f.AllHubsService.List(req.Request.Context(), user, req.PathParameter("resource"), params, hubRead(req))
	write(req, res, resp, err)
}

func (f *allHubs) version(req *restful.Request, res *restful.Response) {
	user, _ := req.Request.Context().Value(&apis.CtxKeyUser).(string)
	params := map[string]string{"type": req.QueryParameter("type")}
	page := service.HubPage{HubLabels: queryList(req, "hubLabels")}
	resp, err := f.AllHubsService.ListVersion(req.Request.Context(), user, req.PathParameter("resource"), params,
		req.PathParameter("name"), req.PathParameter("id"), hubRead(req), page)
	write(req, res, resp, err)
}

// queryList is a comma-separated query parameter's values, trimmed, empty ones left out.
func queryList(req *restful.Request, name string) []string {
	var out []string
	for _, v := range strings.Split(req.QueryParameter(name), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// hubRead is the hub and freshness a read across hubs asks for.
func hubRead(req *restful.Request) service.HubRead {
	return service.HubRead{Hub: req.QueryParameter("hub"), Fresh: queryFlag(req, "fresh")}
}

// stream writes each part run emits as a line of NDJSON, flushed as it comes.
// An error before the first part is answered as any other API error.
func stream(req *restful.Request, res *restful.Response, run func(emit func(interface{})) error) {
	started := false
	enc := json.NewEncoder(res.ResponseWriter)
	flusher, _ := res.ResponseWriter.(http.Flusher)
	err := run(func(part interface{}) {
		if !started {
			started = true
			res.Header().Set("Content-Type", "application/x-ndjson")
			res.Header().Set("Cache-Control", "no-store")
			res.WriteHeader(http.StatusOK)
		}
		if err := enc.Encode(part); err != nil {
			return
		}
		if flusher != nil {
			flusher.Flush()
		}
	})
	if err != nil && !started {
		bcode.ReturnError(req, res, err)
		return
	}
	if !started {
		res.Header().Set("Content-Type", "application/x-ndjson")
		res.WriteHeader(http.StatusOK)
	}
}

// pageByName is the one order, and the one grouping, a paged read across hubs takes.
const pageByName = "name"

// hubPage is the page a read across hubs asks for, and whether it asks for
// one at all: a limit pages it.
func hubPage(req *restful.Request) (service.HubPage, bool, error) {
	raw := req.QueryParameter("limit")
	if raw == "" {
		return service.HubPage{}, false, nil
	}
	limit, err := strconv.Atoi(raw)
	order, group := req.QueryParameter("order"), req.QueryParameter("group")
	if err != nil || limit < 1 || (order != "" && order != pageByName) || (group != "" && group != pageByName) {
		return service.HubPage{}, false, bcode.ErrAllHubsPage
	}
	list := func(name string) []string { return queryList(req, name) }
	return service.HubPage{
		Limit:     limit,
		Cursor:    req.QueryParameter("cursor"),
		Query:     req.QueryParameter("q"),
		HubLabels: list("hubLabels"),
		Labels:    list("labels"),
		Health:    req.QueryParameter("health"),
		ByName:    order == pageByName,
		Group:     group == pageByName,
	}, true, nil
}
