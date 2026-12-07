/*
Copyright 2021 The KubeVela Authors.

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

	"strconv"
	"strings"

	restfulspec "github.com/emicklei/go-restful-openapi/v2"
	restful "github.com/emicklei/go-restful/v3"

	"github.com/oam-dev/kubevela/pkg/crate/naming"
	"github.com/oam-dev/kubevela/pkg/utils/schema"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// whereProject asks for a project's own definitions.
const (
	whereProject = "project"
)

type definition struct {
	DefinitionService service.DefinitionService `inject:""`
	RbacService       service.RBACService       `inject:""`
}

func (d *definition) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/definitions").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for definition manage")

	tags := []string{"definition"}
	project := ws.QueryParameter("project", "the project whose own definitions, in its namespace, are offered with the global ones").DataType("string")
	where := ws.QueryParameter("where", "project or global; empty finds the project's, else the global one. A change needs it to reach the project's").DataType("string")

	ws.Route(ws.GET("/").To(d.listDefinitions).
		Doc("list all definitions").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		// TODO: provide project scope api for query definition list
		Filter(d.inProject("list", d.RbacService.CheckPerm("definition", "list"))).
		Param(project).
		Param(ws.QueryParameter("type", "query the definition type").DataType("string").Required(true).PossibleValues([]string{"component", "trait", "workflowstep", "policy", "source"})).
		Param(ws.QueryParameter("queryAll", "query all definitions include hidden in UI").DataType("boolean").DefaultValue("false")).
		Param(ws.QueryParameter("appliedWorkload", "if specified, query the trait definition applied to the workload").DataType("string")).
		Param(ws.QueryParameter("componentType", "if specified, query the trait definitions KubeVela admits on a component of this type").DataType("string")).
		Param(ws.QueryParameter("ownerAddon", "query by which addon created the definition").DataType("string")).
		Param(ws.QueryParameter("scope", "query by the specified scope like WorkflowRun or Application").DataType("string")).
		Param(ws.QueryParameter("namespaces", "comma-separated namespaces to report each definition's usability in, as unusableIn").DataType("string")).
		Returns(200, "OK", apis.ListDefinitionResponse{}).
		Writes(apis.ListDefinitionResponse{}).Do(returns500))

	ws.Route(ws.GET("/{definitionName}").To(d.detailDefinition).
		Doc("Detail a definition").
		Filter(d.inProject("detail", d.RbacService.CheckPerm("definition", "detail"))).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string")).
		Param(project).Param(where).
		Param(ws.QueryParameter("type", "query the definition type").DataType("string")).
		Param(ws.QueryParameter("revision", "the version to detail, as the revisions list names it; the latest when empty").DataType("string")).
		Param(ws.QueryParameter("reference", "the type as an Application writes it, <crate>/<line>/<name> for the definition named in the path; a crate's type is redirected by its reference").DataType("string")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "create successfully", apis.DetailDefinitionResponse{}).
		Writes(apis.DetailDefinitionResponse{}).Do(returns500))

	ws.Route(ws.GET("/{definitionName}/revisions").To(d.listDefinitionRevisions).
		Doc("A definition's revisions, newest first, each with the version an Application pins it by").
		Filter(d.inProject("detail", d.RbacService.CheckPerm("definition", "detail"))).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string")).
		Param(project).Param(where).
		Param(ws.QueryParameter("type", "the definition type").DataType("string").Required(true)).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.ListDefinitionRevisionsResponse{}).
		Writes(apis.ListDefinitionRevisionsResponse{}).Do(returns500))

	ws.Route(ws.GET("/{definitionName}/usage").To(d.definitionUsage).
		Doc("Report each namespace's use of a component or trait definition against its quota").
		Filter(d.inProject("detail", d.RbacService.CheckPerm("definition", "detail"))).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string")).
		Param(project).Param(where).
		Param(ws.QueryParameter("type", "the definition type").DataType("string").Required(true).PossibleValues([]string{"component", "trait"})).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.DefinitionUsageResponse{}).
		Writes(apis.DefinitionUsageResponse{}).Do(returns500))

	ws.Route(ws.GET("/{definitionName}/cue").To(d.definitionCUE).
		Doc("A definition as CUE, as vela def get writes it").
		Filter(d.inProject("detail", d.RbacService.CheckPerm("definition", "detail"))).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string")).
		Param(project).Param(where).
		Param(ws.QueryParameter("type", "the definition type").DataType("string").Required(true).PossibleValues([]string{"component", "trait", "workflowstep", "policy", "source"})).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.DefinitionCUEResponse{}).
		Writes(apis.DefinitionCUEResponse{}).Do(returns500))

	ws.Route(ws.GET("/{definitionName}/doc").To(d.definitionDoc).
		Doc("A definition's reference documentation in Markdown, as vela show generates it").
		Filter(d.inProject("detail", d.RbacService.CheckPerm("definition", "detail"))).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string")).
		Param(project).Param(where).
		Param(ws.QueryParameter("type", "the definition type").DataType("string").Required(true).PossibleValues([]string{"component", "trait", "workflowstep", "policy"})).
		Param(ws.QueryParameter("lang", "en (the default) or zh").DataType("string")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", apis.DefinitionDocResponse{}).
		Writes(apis.DefinitionDocResponse{}).Do(returns500))

	ws.Route(ws.PUT("/{definitionName}/uischema").To(d.updateUISchema).
		Doc("Update the UI schema for a definition").
		Filter(d.writeIn("update")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string").Required(true)).
		Param(project).Param(where).
		Reads(apis.UpdateUISchemaRequest{}).
		Returns(200, "update successfully", schema.UISchema{}).
		Writes(apis.DetailDefinitionResponse{}).Do(returns500))

	ws.Route(ws.PUT("/{definitionName}/status").To(d.updateDefinitionStatus).
		Doc("Update the status for a definition").
		Filter(d.writeIn("update")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string").Required(true)).
		Param(project).Param(where).
		Reads(apis.UpdateDefinitionStatusRequest{}).
		Returns(200, "update successfully", schema.UISchema{}).
		Writes(apis.DetailDefinitionResponse{}).Do(returns500))

	ws.Route(ws.PUT("/{definitionName}").To(d.applyDefinition).
		Doc("Apply a global definition's spec as a whole, creating the definition if there is none").
		Filter(d.RbacService.CheckPerm("definition", "apply")).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.PathParameter("definitionName", "identifier of the definition").DataType("string").Required(true)).
		Param(ws.QueryParameter("dryRun", "only say what would change").DataType("boolean")).
		Reads(apis.ApplyDefinitionRequest{}).
		Returns(200, "OK", apis.ApplyDefinitionResponse{}).
		Writes(apis.ApplyDefinitionResponse{}).Do(returns500))

	ws.Filter(authCheckFilter)
	return ws
}

// NewDefinition new definition
func NewDefinition() Interface {
	return &definition{}
}

func (d *definition) listDefinitions(req *restful.Request, res *restful.Response) {
	queryAll, err := strconv.ParseBool(req.QueryParameter("queryAll"))
	if err != nil {
		queryAll = false
	}
	definitions, err := d.DefinitionService.ListDefinitions(req.Request.Context(), service.DefinitionQueryOption{
		Project:          req.QueryParameter("project"),
		Type:             req.QueryParameter("type"),
		AppliedWorkloads: req.QueryParameter("appliedWorkload"),
		ComponentType:    req.QueryParameter("componentType"),
		OwnerAddon:       req.QueryParameter("ownerAddon"),
		Scope:            req.QueryParameter("scope"),
		QueryAll:         queryAll,
		Namespaces:       splitNamespaces(req.QueryParameter("namespaces")),
	})
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.ListDefinitionResponse{Definitions: definitions}); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (d *definition) definitionUsage(req *restful.Request, res *restful.Response) {
	usage, err := d.DefinitionService.DefinitionUsage(scoped(req), req.PathParameter("definitionName"), req.QueryParameter("type"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(usage); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (d *definition) detailDefinition(req *restful.Request, res *restful.Response) {
	name := definitionTypeAsWritten(req.PathParameter("definitionName"), req.QueryParameter("reference"))
	definition, err := d.DefinitionService.DetailDefinitionAt(scoped(req), name, req.QueryParameter("type"), req.QueryParameter("revision"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(definition); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

// definitionTypeAsWritten is the type to detail: reference when it is a crate
// reference to the object the path names, which the route's permission check
// read, and the path otherwise.
func definitionTypeAsWritten(path, reference string) string {
	if _, _, _, ok := naming.ParseReference(reference); ok && naming.DefinitionNameOf(reference) == path {
		return reference
	}
	return path
}

func (d *definition) listDefinitionRevisions(req *restful.Request, res *restful.Response) {
	revisions, err := d.DefinitionService.ListDefinitionRevisions(scoped(req), req.PathParameter("definitionName"), req.QueryParameter("type"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.ListDefinitionRevisionsResponse{Revisions: revisions}); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (d *definition) updateUISchema(req *restful.Request, res *restful.Response) {
	// Verify the validity of parameters
	var updateReq apis.UpdateUISchemaRequest
	if err := req.ReadEntity(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := updateReq.UISchema.Validate(); err != nil {
		bcode.ReturnError(req, res, bcode.ErrInvalidDefinitionUISchema.SetMessage(err.Error()))
		return
	}
	schema, err := d.DefinitionService.AddDefinitionUISchema(scopedWrite(req), req.PathParameter("definitionName"), updateReq.DefinitionType, updateReq.UISchema)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(schema); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (d *definition) updateDefinitionStatus(req *restful.Request, res *restful.Response) {
	// Verify the validity of parameters
	var updateReq apis.UpdateDefinitionStatusRequest
	if err := req.ReadEntity(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	schema, err := d.DefinitionService.UpdateDefinitionStatus(scopedWrite(req), req.PathParameter("definitionName"), updateReq)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(schema); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (d *definition) applyDefinition(req *restful.Request, res *restful.Response) {
	var applyReq apis.ApplyDefinitionRequest
	if err := req.ReadEntity(&applyReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	out, err := d.DefinitionService.ApplyDefinition(req.Request.Context(), req.PathParameter("definitionName"), applyReq, req.QueryParameter("dryRun") == "true")
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(out); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

// splitNamespaces reads a comma-separated namespaces query parameter.
func splitNamespaces(param string) []string {
	var namespaces []string
	for _, ns := range strings.Split(param, ",") {
		if ns = strings.TrimSpace(ns); ns != "" {
			namespaces = append(namespaces, ns)
		}
	}
	return namespaces
}

func (d *definition) definitionDoc(req *restful.Request, res *restful.Response) {
	doc, err := d.DefinitionService.DefinitionDoc(scoped(req), req.PathParameter("definitionName"), req.QueryParameter("type"), req.QueryParameter("lang"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(doc); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

func (d *definition) definitionCUE(req *restful.Request, res *restful.Response) {
	cue, err := d.DefinitionService.DefinitionCUE(scoped(req), req.PathParameter("definitionName"), req.QueryParameter("type"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(cue); err != nil {
		bcode.ReturnError(req, res, err)
	}
}

// inProject checks the project's definition permission for a request naming a
// project, and otherwise the platform's, given as platform.
func (d *definition) inProject(action string, platform restful.FilterFunction) restful.FilterFunction {
	project := d.RbacService.CheckPerm("project/definition", action)
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		if req.QueryParameter("project") != "" {
			project(req, res, chain)
			return
		}
		platform(req, res, chain)
	}
}

// writeIn checks the project's definition permission for a change to a
// project's own definition, which must say so with where=project, and the
// platform's for any other, a global one.
func (d *definition) writeIn(action string) restful.FilterFunction {
	project := d.RbacService.CheckPerm("project/definition", action)
	platform := d.RbacService.CheckPerm("definition", action)
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		if req.QueryParameter("where") == whereProject {
			project(req, res, chain)
			return
		}
		platform(req, res, chain)
	}
}

// scoped is the request's context, looking where the request asks.
func scoped(req *restful.Request) context.Context {
	return service.WithDefinitionScope(req.Request.Context(), service.DefinitionScope{
		Project: req.QueryParameter("project"),
		Scope:   req.QueryParameter("where"),
	})
}

// scopedWrite is the request's context for a change: the project's own
// definition with where=project, else the global one.
func scopedWrite(req *restful.Request) context.Context {
	where := "global"
	if req.QueryParameter("where") == whereProject {
		where = "project"
	}
	return service.WithDefinitionScope(req.Request.Context(), service.DefinitionScope{
		Project: req.QueryParameter("project"),
		Scope:   where,
	})
}
