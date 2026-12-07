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
	"errors"
	"net/http"
	"slices"
	"sort"
	"strconv"
	"strings"

	restfulspec "github.com/emicklei/go-restful-openapi/v2"
	"github.com/emicklei/go-restful/v3"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// scimPrefix is where an identity provider reaches the SCIM 2.0 endpoints (RFC 7644).
const scimPrefix = "/scim/v2"

// scimMediaType is the media type SCIM requests and responses carry.
const scimMediaType = "application/scim+json"

const (
	scimErrorSchema          = "urn:ietf:params:scim:api:messages:2.0:Error"
	scimProviderConfigSchema = "urn:ietf:params:scim:schemas:core:2.0:ServiceProviderConfig"
)

// scim is the SCIM 2.0 service provider an identity provider pushes users and
// groups to. It takes a SCIM secret and nothing else.
type scim struct {
	ScimSecretService service.ScimSecretService `inject:""`
	ScimService       service.ScimService       `inject:""`
}

// NewScim is the SCIM 2.0 endpoint.
func NewScim() Interface {
	return &scim{}
}

func (s *scim) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(scimPrefix).
		Consumes(scimMediaType, restful.MIME_JSON).
		Produces(scimMediaType, restful.MIME_JSON).
		Doc("SCIM 2.0, for an identity provider to provision users and groups")

	tags := []string{"scim"}

	ws.Route(ws.GET("/ServiceProviderConfig").To(s.providerConfig).
		Doc("what this SCIM service provider supports").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Returns(200, "OK", nil).
		Returns(401, "Unauthorized", nil))

	ws.Route(ws.GET("/ResourceTypes").To(s.resourceTypes).
		Doc("the resource types this provider serves").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.GET("/ResourceTypes/{name}").To(s.resourceType).
		Doc("one resource type").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.PathParameter("name", "the resource type's name").DataType("string")))
	ws.Route(ws.GET("/Schemas").To(s.schemas).
		Doc("the schemas of the resources this provider serves").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.GET("/Schemas/{id}").To(s.schema).
		Doc("one schema").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.PathParameter("id", "the schema's URN").DataType("string")))

	userID := ws.PathParameter("id", "the user's name").DataType("string")
	ws.Route(ws.POST("/.search").To(s.searchEverything).
		Doc("search every resource type at once: not offered, search /Users or /Groups").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.POST("/Users/.search").To(s.searchUsers).
		Doc("search users with the query in the body, to keep it out of URLs").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.POST("/Groups/.search").To(s.searchGroups).
		Doc("search groups with the query in the body, to keep it out of URLs").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.GET("/Users").To(s.listUsers).
		Doc(`list users, filtered by one attribute eq "value"`).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.QueryParameter("filter", `attribute eq "value", on userName, externalId, id or emails.value`).DataType("string")).
		Param(ws.QueryParameter("startIndex", "the first result, counted from 1").DataType("integer")).
		Param(ws.QueryParameter("count", "the most results to return").DataType("integer")))
	ws.Route(ws.POST("/Users").To(s.createUser).
		Doc("provision a user, or take over the user with the same email").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.GET("/Users/{id}").To(s.getUser).
		Doc("one user").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(userID))
	ws.Route(ws.PUT("/Users/{id}").To(s.replaceUser).
		Doc("replace a user's attributes").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(userID))
	ws.Route(ws.PATCH("/Users/{id}").To(s.patchUser).
		Doc("change some of a user's attributes; active false disables them").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(userID))
	ws.Route(ws.DELETE("/Users/{id}").To(s.deleteUser).
		Doc("disable a user and keep them, out of the provider's sight").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(userID))

	groupID := ws.PathParameter("id", "the group's id").DataType("string")
	excluded := ws.QueryParameter("excludedAttributes", "members, to leave a group's members out").DataType("string")
	ws.Route(ws.GET("/Groups").To(s.listGroups).
		Doc(`list groups, filtered by one attribute eq "value"`).
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(ws.QueryParameter("filter", `attribute eq "value", on displayName, externalId or id`).DataType("string")).
		Param(ws.QueryParameter("startIndex", "the first result, counted from 1").DataType("integer")).
		Param(ws.QueryParameter("count", "the most results to return").DataType("integer")).
		Param(excluded))
	ws.Route(ws.POST("/Groups").To(s.createGroup).
		Doc("push a group; its members hold it on their next call").
		Metadata(restfulspec.KeyOpenAPITags, tags))
	ws.Route(ws.GET("/Groups/{id}").To(s.getGroup).
		Doc("one group").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(groupID).Param(excluded))
	ws.Route(ws.PUT("/Groups/{id}").To(s.replaceGroup).
		Doc("replace a group's name and members").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(groupID))
	ws.Route(ws.PATCH("/Groups/{id}").To(s.patchGroup).
		Doc("rename a group, or add and remove members").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(groupID))
	ws.Route(ws.DELETE("/Groups/{id}").To(s.deleteGroup).
		Doc("delete a group; its members no longer hold it").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Param(groupID))

	ws.Filter(s.secretCheck)
	return ws
}

// ServiceErrors writes a request go-restful cannot route (no such path, a
// method or media type it does not take) as a SCIM error under /scim/v2, and
// as go-restful does everywhere else.
func ServiceErrors(err restful.ServiceError, req *restful.Request, res *restful.Response) {
	for header, values := range err.Header {
		for _, value := range values {
			res.Header().Add(header, value)
		}
	}
	if p := req.Request.URL.Path; p == scimPrefix || strings.HasPrefix(p, scimPrefix+"/") {
		writeScimError(res, err.Code, err.Message)
		return
	}
	_ = res.WriteErrorString(err.Code, err.Message)
}

// secretCheck lets a request through only with a live SCIM secret as its bearer token.
func (s *scim) secretCheck(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
	token, ok := strings.CutPrefix(req.Request.Header.Get("Authorization"), "Bearer ")
	if !ok || s.ScimSecretService == nil {
		writeScimError(res, http.StatusUnauthorized, "a SCIM secret is required as the bearer token")
		return
	}
	if _, err := s.ScimSecretService.VerifyScimSecret(req.Request.Context(), token, callerAddress(req.Request)); err != nil {
		klog.Warningf("SCIM request to %s refused: %s", req.Request.URL.Path, err.Error())
		writeScimError(res, http.StatusUnauthorized, "the SCIM secret is invalid")
		return
	}
	chain.ProcessFilter(req, res)
}

func (s *scim) providerConfig(_ *restful.Request, res *restful.Response) {
	writeScim(res, http.StatusOK, map[string]interface{}{
		scimSchemas:      []string{scimProviderConfigSchema},
		"patch":          map[string]bool{scimSupported: true},
		"bulk":           map[string]interface{}{scimSupported: false, "maxOperations": 0, "maxPayloadSize": 0},
		"filter":         map[string]interface{}{scimSupported: true, "maxResults": service.ScimMaxResults},
		"changePassword": map[string]bool{scimSupported: false},
		"sort":           map[string]bool{scimSupported: false},
		"etag":           map[string]bool{scimSupported: false},
		"authenticationSchemes": []map[string]interface{}{{
			"type":          "oauthbearertoken",
			scimName:        "SCIM secret",
			scimDescription: "A SCIM secret made in VelaUX's settings, sent as the bearer token",
			"primary":       true,
		}},
		scimMeta: scimMetaOf("ServiceProviderConfig", "/ServiceProviderConfig"),
	})
}

func writeScim(res *restful.Response, status int, body interface{}) {
	res.Header().Set("Content-Type", scimMediaType)
	res.WriteHeader(status)
	if err := json.NewEncoder(res).Encode(body); err != nil {
		klog.Warningf("writing a SCIM response: %s", err.Error())
	}
}

// writeScimRead writes a resource, or a list of them, with only the
// attributes asked for: each a comma-separated list.
func writeScimRead(res *restful.Response, attributes, excluded string, body interface{}) {
	projected, err := projectScim(body, attributes, excluded)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScim(res, http.StatusOK, projected)
}

// scimAlwaysReturned are the attributes a response keeps whatever is asked.
var scimAlwaysReturned = []string{"id", scimSchemas}

// projectScim applies attributes, which overrides the attributes a resource
// returns, or else excludedAttributes, which takes from them (RFC 7644
// 3.4.2.5). Each is a comma-separated list of names, any case, optionally
// with their schema URN and one sub-attribute (name.givenName). An
// extension's attribute is named by the extension's URN, and lives in the
// object under it. A list response has each of its Resources projected.
// With neither, body is returned as it is.
func projectScim(body interface{}, attributes, excluded string) (interface{}, error) {
	keep, drop := scimAttrPaths(attributes), scimAttrPaths(excluded)
	if len(keep) == 0 && len(drop) == 0 {
		return body, nil
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return nil, err
	}
	var m map[string]interface{}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	project := func(r map[string]interface{}) map[string]interface{} {
		if len(keep) > 0 {
			return keepScimAttrs(r, keep)
		}
		return dropScimAttrs(r, drop)
	}
	if resources, ok := m["Resources"].([]interface{}); ok {
		for i, r := range resources {
			if rm, ok := r.(map[string]interface{}); ok {
				resources[i] = project(rm)
			}
		}
		return m, nil
	}
	return project(m), nil
}

// scimAttrPaths splits a comma-separated list of attribute names into
// lower-case names.
func scimAttrPaths(list string) []string {
	var out []string
	for _, a := range strings.Split(list, ",") {
		if a = strings.ToLower(strings.TrimSpace(a)); a != "" {
			out = append(out, a)
		}
	}
	return out
}

// scimPath is a lower-case attribute name as a path into r of one or two
// parts: an extension's URN, a key of r, and the attribute under it, or an
// attribute and one sub-attribute, with the core schema's URN taken off.
func scimPath(r map[string]interface{}, a string) []string {
	if strings.HasPrefix(a, "urn:") {
		for k := range r {
			ext := strings.ToLower(k)
			switch {
			case !strings.HasPrefix(ext, "urn:"):
			case a == ext:
				return []string{ext}
			case strings.HasPrefix(a, ext+":"):
				return []string{ext, a[len(ext)+1:]}
			}
		}
		a = a[strings.LastIndex(a, ":")+1:]
	}
	return strings.SplitN(a, ".", 2)
}

func scimPaths(r map[string]interface{}, names []string) [][]string {
	out := make([][]string, 0, len(names))
	for _, a := range names {
		out = append(out, scimPath(r, a))
	}
	return out
}

func keepScimAttrs(r map[string]interface{}, names []string) map[string]interface{} {
	keep := scimPaths(r, names)
	out := map[string]interface{}{}
	for k, v := range r {
		if slices.ContainsFunc(scimAlwaysReturned, func(a string) bool { return strings.EqualFold(a, k) }) {
			out[k] = v
			continue
		}
		for _, p := range keep {
			if !strings.EqualFold(p[0], k) {
				continue
			}
			sub, ok := v.(map[string]interface{})
			if len(p) == 1 || !ok {
				out[k] = v
				break
			}
			kept, _ := out[k].(map[string]interface{})
			if kept == nil {
				kept = map[string]interface{}{}
			}
			for sk, sv := range sub {
				if strings.EqualFold(sk, p[1]) {
					kept[sk] = sv
				}
			}
			out[k] = kept
		}
	}
	return out
}

func dropScimAttrs(r map[string]interface{}, names []string) map[string]interface{} {
	drop := scimPaths(r, names)
	for k, v := range r {
		if slices.ContainsFunc(scimAlwaysReturned, func(a string) bool { return strings.EqualFold(a, k) }) {
			continue
		}
		for _, p := range drop {
			if !strings.EqualFold(p[0], k) {
				continue
			}
			if len(p) == 1 {
				delete(r, k)
				break
			}
			if sub, ok := v.(map[string]interface{}); ok {
				for sk := range sub {
					if strings.EqualFold(sk, p[1]) {
						delete(sub, sk)
					}
				}
			}
		}
	}
	return r
}

// writeScimError writes an error the way SCIM asks, with the status as a string.
func writeScimError(res *restful.Response, status int, detail string) {
	if status == http.StatusUnauthorized {
		res.Header().Set("WWW-Authenticate", "Bearer")
	}
	writeScim(res, status, map[string]interface{}{
		scimSchemas: []string{scimErrorSchema},
		"status":    strconv.Itoa(status),
		"detail":    detail,
	})
}

// writeScimFailure writes err as SCIM asks: its own status and kind where it
// is a SCIM refusal, its status where it is one of VelaUX's own, otherwise a
// 500 whose cause stays in the log.
func writeScimFailure(res *restful.Response, err error) {
	var e *service.ScimError
	if errors.As(err, &e) {
		body := map[string]interface{}{scimSchemas: []string{scimErrorSchema}, "status": strconv.Itoa(e.Status), "detail": e.Detail}
		if e.ScimType != "" {
			body["scimType"] = e.ScimType
		}
		writeScim(res, e.Status, body)
		return
	}
	var b *bcode.Bcode
	if errors.As(err, &b) && b.HTTPCode != http.StatusInternalServerError {
		writeScimError(res, int(b.HTTPCode), b.Message)
		return
	}
	klog.Errorf("SCIM request failed: %s", err.Error())
	writeScimError(res, http.StatusInternalServerError, "the request failed; the cause is in VelaUX's log")
}

// readScim decodes a request body, refusing one that is not JSON as SCIM asks.
func readScim(req *restful.Request, res *restful.Response, into interface{}) bool {
	if err := json.NewDecoder(req.Request.Body).Decode(into); err != nil {
		writeScimFailure(res, &service.ScimError{Status: http.StatusBadRequest, ScimType: "invalidSyntax", Detail: "the body is not a JSON resource: " + err.Error()})
		return false
	}
	return true
}

func intParam(req *restful.Request, name string, otherwise int) int {
	if v, err := strconv.Atoi(req.QueryParameter(name)); err == nil {
		return v
	}
	return otherwise
}

func (s *scim) listUsers(req *restful.Request, res *restful.Response) {
	list, err := s.ScimService.ListUsers(req.Request.Context(), req.QueryParameter("filter"), intParam(req, "startIndex", 1), intParam(req, "count", 0))
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScimRead(res, req.QueryParameter("attributes"), req.QueryParameter("excludedAttributes"), list)
}

func (s *scim) createUser(req *restful.Request, res *restful.Response) {
	var in apis.ScimUser
	if !readScim(req, res, &in) {
		return
	}
	user, err := s.ScimService.CreateUser(req.Request.Context(), in)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	res.Header().Set("Location", scimPrefix+"/Users/"+user.ID)
	writeScim(res, http.StatusCreated, user)
}

func (s *scim) getUser(req *restful.Request, res *restful.Response) {
	user, err := s.ScimService.GetUser(req.Request.Context(), req.PathParameter("id"))
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScimRead(res, req.QueryParameter("attributes"), req.QueryParameter("excludedAttributes"), user)
}

func (s *scim) replaceUser(req *restful.Request, res *restful.Response) {
	var in apis.ScimUser
	if !readScim(req, res, &in) {
		return
	}
	user, err := s.ScimService.ReplaceUser(req.Request.Context(), req.PathParameter("id"), in)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScim(res, http.StatusOK, user)
}

func (s *scim) patchUser(req *restful.Request, res *restful.Response) {
	var patch apis.ScimPatch
	if !readScim(req, res, &patch) {
		return
	}
	user, err := s.ScimService.PatchUser(req.Request.Context(), req.PathParameter("id"), patch)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScim(res, http.StatusOK, user)
}

func (s *scim) deleteUser(req *restful.Request, res *restful.Response) {
	if err := s.ScimService.DeleteUser(req.Request.Context(), req.PathParameter("id")); err != nil {
		writeScimFailure(res, err)
		return
	}
	res.WriteHeader(http.StatusNoContent)
}

const (
	scimResourceTypeSchema = "urn:ietf:params:scim:schemas:core:2.0:ResourceType"
	scimSchemaSchema       = "urn:ietf:params:scim:schemas:core:2.0:Schema"
)

// The attributes SCIM's own resources and responses share (RFC 7643).
const (
	scimSchemas     = "schemas"
	scimName        = "name"
	scimDescription = "description"
	scimSupported   = "supported"
	scimMeta        = "meta"
)

// scimUser and scimGroup are the resource types served.
const (
	scimUser  = "User"
	scimGroup = "Group"
)

// scimMetaOf is the meta attribute of a resource of resourceType at path under scimPrefix.
func scimMetaOf(resourceType, path string) map[string]string {
	return map[string]string{"resourceType": resourceType, "location": scimPrefix + path}
}

// scimResourceTypes is every resource type served, by name.
// scimResourceTypesFor is every resource type served, by name; User carries
// the enterprise extension where set keeps a department.
func scimResourceTypesFor(set model.ScimSettings) map[string]map[string]interface{} {
	user := map[string]interface{}{
		scimSchemas: []string{scimResourceTypeSchema}, "id": scimUser, scimName: scimUser, "endpoint": "/Users",
		scimDescription: "A person who signs in to VelaUX", "schema": apis.ScimUserSchema,
		scimMeta: scimMetaOf("ResourceType", "/ResourceTypes/User"),
	}
	if set.Stores(model.ScimFieldDepartment) {
		user["schemaExtensions"] = []map[string]interface{}{{"schema": apis.ScimEnterpriseUserSchema, "required": false}}
	}
	return map[string]map[string]interface{}{scimUser: user, scimGroup: scimGroupResourceType}
}

var scimGroupResourceType = map[string]interface{}{
	scimSchemas: []string{scimResourceTypeSchema}, "id": scimGroup, scimName: scimGroup, "endpoint": "/Groups",
	scimDescription: "A group whose members hold it in VelaUX", "schema": apis.ScimGroupSchema,
	scimMeta: scimMetaOf("ResourceType", "/ResourceTypes/Group"),
}

func (s *scim) searchEverything(_ *restful.Request, res *restful.Response) {
	writeScimError(res, http.StatusNotImplemented, "searching every resource type at once is not offered; search /Users/.search or /Groups/.search")
}

// readSearch reads a search body, with startIndex 1 where it gives none.
func readSearch(req *restful.Request, res *restful.Response) (apis.ScimSearchRequest, bool) {
	var in apis.ScimSearchRequest
	if !readScim(req, res, &in) {
		return in, false
	}
	if in.StartIndex == 0 {
		in.StartIndex = 1
	}
	return in, true
}

func (s *scim) searchUsers(req *restful.Request, res *restful.Response) {
	in, ok := readSearch(req, res)
	if !ok {
		return
	}
	list, err := s.ScimService.ListUsers(req.Request.Context(), in.Filter, in.StartIndex, in.Count)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScimRead(res, strings.Join(in.Attributes, ","), strings.Join(in.ExcludedAttributes, ","), list)
}

func (s *scim) searchGroups(req *restful.Request, res *restful.Response) {
	in, ok := readSearch(req, res)
	if !ok {
		return
	}
	excluded := strings.Join(in.ExcludedAttributes, ",")
	list, err := s.ScimService.ListGroups(req.Request.Context(), in.Filter, in.StartIndex, in.Count, !excludesMembers(excluded))
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScimRead(res, strings.Join(in.Attributes, ","), excluded, list)
}

// withMembers is whether a request leaves members in a group it reads.
func withMembers(req *restful.Request) bool {
	return !excludesMembers(req.QueryParameter("excludedAttributes"))
}

// excludesMembers is whether a comma-separated excludedAttributes leaves out members.
func excludesMembers(excluded string) bool {
	for _, a := range strings.Split(excluded, ",") {
		if strings.EqualFold(strings.TrimSpace(a), "members") {
			return true
		}
	}
	return false
}

func (s *scim) listGroups(req *restful.Request, res *restful.Response) {
	list, err := s.ScimService.ListGroups(req.Request.Context(), req.QueryParameter("filter"), intParam(req, "startIndex", 1), intParam(req, "count", 0), withMembers(req))
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScimRead(res, req.QueryParameter("attributes"), req.QueryParameter("excludedAttributes"), list)
}

func (s *scim) createGroup(req *restful.Request, res *restful.Response) {
	var in apis.ScimGroup
	if !readScim(req, res, &in) {
		return
	}
	group, err := s.ScimService.CreateGroup(req.Request.Context(), in)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	res.Header().Set("Location", scimPrefix+"/Groups/"+group.ID)
	writeScim(res, http.StatusCreated, group)
}

func (s *scim) getGroup(req *restful.Request, res *restful.Response) {
	group, err := s.ScimService.GetGroup(req.Request.Context(), req.PathParameter("id"), withMembers(req))
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScimRead(res, req.QueryParameter("attributes"), req.QueryParameter("excludedAttributes"), group)
}

func (s *scim) replaceGroup(req *restful.Request, res *restful.Response) {
	var in apis.ScimGroup
	if !readScim(req, res, &in) {
		return
	}
	group, err := s.ScimService.ReplaceGroup(req.Request.Context(), req.PathParameter("id"), in)
	if err != nil {
		writeScimFailure(res, err)
		return
	}
	writeScim(res, http.StatusOK, group)
}

// patchGroup answers with no body: a group's members can run to thousands,
// and providers take a 204.
func (s *scim) patchGroup(req *restful.Request, res *restful.Response) {
	var patch apis.ScimPatch
	if !readScim(req, res, &patch) {
		return
	}
	if _, err := s.ScimService.PatchGroup(req.Request.Context(), req.PathParameter("id"), patch); err != nil {
		writeScimFailure(res, err)
		return
	}
	res.WriteHeader(http.StatusNoContent)
}

func (s *scim) deleteGroup(req *restful.Request, res *restful.Response) {
	if err := s.ScimService.DeleteGroup(req.Request.Context(), req.PathParameter("id")); err != nil {
		writeScimFailure(res, err)
		return
	}
	res.WriteHeader(http.StatusNoContent)
}

func scimAttribute(name, kind string, required bool, more ...func(map[string]interface{})) map[string]interface{} {
	a := map[string]interface{}{scimName: name, "type": kind, "multiValued": false, "required": required,
		"caseExact": false, "mutability": "readWrite", "returned": "default", "uniqueness": "none"}
	for _, m := range more {
		m(a)
	}
	return a
}

func subAttributes(subs ...map[string]interface{}) func(map[string]interface{}) {
	return func(a map[string]interface{}) { a["subAttributes"] = subs }
}

// scimUserAttributes are the User attributes VelaUX keeps: the personal
// details only where set keeps them.
func scimUserAttributes(set model.ScimSettings) []map[string]interface{} {
	attrs := []map[string]interface{}{
		scimAttribute("userName", "string", true, func(a map[string]interface{}) { a["uniqueness"] = "server" }),
		scimAttribute("externalId", "string", false),
		scimAttribute("displayName", "string", false),
	}
	var name []map[string]interface{}
	for _, f := range []string{model.ScimFieldFormatted, model.ScimFieldGivenName, model.ScimFieldFamilyName} {
		if set.Stores(f) {
			name = append(name, scimAttribute(f, "string", false))
		}
	}
	if len(name) > 0 {
		attrs = append(attrs, scimAttribute("name", "complex", false, subAttributes(name...)))
	}
	if set.Stores(model.ScimFieldTitle) {
		attrs = append(attrs, scimAttribute("title", "string", false))
	}
	return append(attrs,
		scimAttribute("emails", "complex", true, func(a map[string]interface{}) { a["multiValued"] = true }, subAttributes(
			scimAttribute("value", "string", true),
			scimAttribute("type", "string", false),
			scimAttribute("primary", "boolean", false))),
		scimAttribute("active", "boolean", false))
}

// scimSchemasFor is the schema of every resource served, by URN: only the
// attributes VelaUX keeps under set.
func scimSchemasFor(set model.ScimSettings) map[string]map[string]interface{} {
	out := map[string]map[string]interface{}{
		apis.ScimUserSchema: {
			scimSchemas: []string{scimSchemaSchema}, "id": apis.ScimUserSchema, scimName: scimUser, scimDescription: "A person who signs in to VelaUX",
			"attributes": scimUserAttributes(set),
			scimMeta:     scimMetaOf("Schema", "/Schemas/"+apis.ScimUserSchema),
		},
		apis.ScimGroupSchema: scimGroupSchema,
	}
	if set.Stores(model.ScimFieldDepartment) {
		out[apis.ScimEnterpriseUserSchema] = map[string]interface{}{
			scimSchemas: []string{scimSchemaSchema}, "id": apis.ScimEnterpriseUserSchema, scimName: "EnterpriseUser", scimDescription: "Where a person works",
			"attributes": []map[string]interface{}{scimAttribute("department", "string", false)},
			scimMeta:     scimMetaOf("Schema", "/Schemas/"+apis.ScimEnterpriseUserSchema),
		}
	}
	return out
}

var scimGroupSchema = map[string]interface{}{
	scimSchemas: []string{scimSchemaSchema}, "id": apis.ScimGroupSchema, scimName: scimGroup, scimDescription: "A group whose members hold it in VelaUX",
	"attributes": []map[string]interface{}{
		scimAttribute("displayName", "string", true, func(a map[string]interface{}) { a["uniqueness"] = "server" }),
		scimAttribute("externalId", "string", false),
		scimAttribute("members", "complex", false, func(a map[string]interface{}) { a["multiValued"] = true }, subAttributes(
			scimAttribute("value", "string", true, func(a map[string]interface{}) { a["mutability"] = "immutable" }),
			scimAttribute("display", "string", false, func(a map[string]interface{}) { a["mutability"] = "readOnly" }),
			scimAttribute("$ref", "reference", false, func(a map[string]interface{}) {
				a["mutability"] = "immutable"
				a["referenceTypes"] = []string{scimUser}
			}))),
	},
	scimMeta: scimMetaOf("Schema", "/Schemas/"+apis.ScimGroupSchema),
}

func scimList(byKey map[string]map[string]interface{}) apis.ScimListResponse {
	keys := make([]string, 0, len(byKey))
	for k := range byKey {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	list := apis.ScimListResponse{Schemas: []string{apis.ScimListResponseSchema}, TotalResults: len(keys), StartIndex: 1, ItemsPerPage: len(keys)}
	for _, k := range keys {
		list.Resources = append(list.Resources, byKey[k])
	}
	return list
}

// settings are what SCIM keeps; the discovery endpoints describe them.
func (s *scim) settings(req *restful.Request, res *restful.Response) (model.ScimSettings, bool) {
	set, err := s.ScimService.Settings(req.Request.Context())
	if err != nil {
		writeScimFailure(res, err)
		return set, false
	}
	return set, true
}

func (s *scim) resourceTypes(req *restful.Request, res *restful.Response) {
	if set, ok := s.settings(req, res); ok {
		writeScim(res, http.StatusOK, scimList(scimResourceTypesFor(set)))
	}
}

func (s *scim) resourceType(req *restful.Request, res *restful.Response) {
	set, ok := s.settings(req, res)
	if !ok {
		return
	}
	if t, ok := scimResourceTypesFor(set)[req.PathParameter("name")]; ok {
		writeScim(res, http.StatusOK, t)
		return
	}
	writeScimError(res, http.StatusNotFound, "no such resource type")
}

func (s *scim) schemas(req *restful.Request, res *restful.Response) {
	if set, ok := s.settings(req, res); ok {
		writeScim(res, http.StatusOK, scimList(scimSchemasFor(set)))
	}
}

func (s *scim) schema(req *restful.Request, res *restful.Response) {
	set, ok := s.settings(req, res)
	if !ok {
		return
	}
	if t, ok := scimSchemasFor(set)[req.PathParameter("id")]; ok {
		writeScim(res, http.StatusOK, t)
		return
	}
	writeScimError(res, http.StatusNotFound, "no such schema")
}
