/*
Copyright 2022 The KubeVela Authors.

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

	pkgconfig "github.com/oam-dev/kubevela/pkg/config"

	"github.com/kubevela/velaux/pkg/server/domain/service"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// Config returns config web service
func Config() Interface {
	return &config{}
}

type config struct {
	ConfigService service.ConfigService `inject:""`
	RbacService   service.RBACService   `inject:""`
}

func (s *config) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/configs").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for config management")

	tags := []string{"config"}

	ws.Route(ws.POST("/").To(s.createConfig).
		Doc("create or update a config").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("config", "create")).
		Reads(apis.CreateConfigRequest{}).
		Returns(200, "OK", apis.Config{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.Config{}))

	ws.Route(ws.GET("/").To(s.getConfigs).
		Doc("list all configs that belong to the system scope").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("config", "list")).
		Param(ws.QueryParameter("template", "the name of the template").DataType("string")).
		Returns(200, "OK", apis.ListConfigResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.ListConfigResponse{}))

	ws.Route(ws.GET("/{configName}").To(s.getConfig).
		Doc("detail a config").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("config", "detail")).
		Param(ws.PathParameter("configName", "identifier of the config").DataType("string")).
		Returns(200, "OK", []*apis.Config{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.Config{}))

	ws.Route(ws.PUT("/{configName}").To(s.updateConfig).
		Doc("update a config").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("config", "update")).
		Param(ws.PathParameter("configName", "identifier of the config").DataType("string")).
		Returns(200, "OK", []*apis.UpdateConfigRequest{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.UpdateConfigRequest{}))

	ws.Route(ws.DELETE("/{configName}").To(s.deleteConfig).
		Doc("delete a config").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(s.RbacService.CheckPerm("config", "delete")).
		Param(ws.PathParameter("configName", "identifier of the config").DataType("string")).
		Returns(200, "OK", apis.EmptyResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Returns(404, "Not Found", bcode.Bcode{}).
		Writes(apis.EmptyResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

// ConfigSecrets returns the web service listing the Secrets a shared config may read
func ConfigSecrets() Interface {
	return &configSecrets{}
}

type configSecrets struct {
	ConfigService service.ConfigService `inject:""`
	RbacService   service.RBACService   `inject:""`
}

func (s *configSecrets) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/config_secrets").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for the Secrets a shared config may read its properties from")

	ws.Route(ws.GET("/").To(s.listSecrets).
		Doc("list the Secrets of the system namespace, as the user may see them: names, types and keys").
		Metadata(restfulspec.KeyOpenAPITags, []string{"config"}).
		Filter(s.RbacService.CheckPerm("config", "create")).
		Returns(200, "OK", apis.ListSecretsResponse{}).
		Returns(403, "Forbidden", bcode.Bcode{}).
		Writes(apis.ListSecretsResponse{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (s *configSecrets) listSecrets(req *restful.Request, res *restful.Response) {
	writeSecrets(req, res, s.ConfigService, service.NoProject)
}

// writeSecrets lists the Secrets where a project's or a shared config is made.
func writeSecrets(req *restful.Request, res *restful.Response, svc service.ConfigService, project string) {
	secrets, err := svc.ListSecrets(req.Request.Context(), project)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.ListSecretsResponse{Secrets: secrets}); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

// ConfigTemplate returns config web service
func ConfigTemplate() Interface {
	return &configTemplate{}
}

type configTemplate struct {
	ConfigService service.ConfigService `inject:""`
	RbacService   service.RBACService   `inject:""`
}

func (s *configTemplate) GetWebServiceRoute() *restful.WebService {
	ws := new(restful.WebService)
	ws.Path(versionPrefix+"/config_templates").
		Consumes(restful.MIME_XML, restful.MIME_JSON).
		Produces(restful.MIME_JSON, restful.MIME_XML).
		Doc("api for config management")

	tags := []string{"config"}

	ws.Route(ws.GET("/").To(s.listConfigTemplates).
		Doc("List all config templates from the system namespace").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(templateCheck(s.RbacService, "", "list")).
		Returns(200, "OK", apis.ListConfigTemplateResponse{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes([]apis.ListConfigTemplateResponse{}))

	ws.Route(ws.GET("{templateName}").To(s.getConfigTemplate).
		Doc("Detail a template").
		Metadata(restfulspec.KeyOpenAPITags, tags).
		Filter(templateCheck(s.RbacService, "", "detail")).
		Param(ws.PathParameter("templateName", "identifier of the config template").DataType("string")).
		Param(ws.QueryParameter("namespace", "the name of the namespace").DataType("string")).
		Returns(200, "OK", apis.ConfigTemplateDetail{}).
		Returns(400, "Bad Request", bcode.Bcode{}).
		Writes(apis.ConfigTemplateDetail{}))

	ws.Filter(authCheckFilter)
	return ws
}

func (s *configTemplate) listConfigTemplates(req *restful.Request, res *restful.Response) {
	templates, err := s.ConfigService.ListTemplates(req.Request.Context(), "", "")
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	err = res.WriteEntity(apis.ListConfigTemplateResponse{Templates: templates})
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (s *configTemplate) getConfigTemplate(req *restful.Request, res *restful.Response) {
	t, err := s.ConfigService.GetTemplate(req.Request.Context(), pkgconfig.NamespacedName{
		Name:      req.PathParameter("templateName"),
		Namespace: req.QueryParameter("namespace"),
	})
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	err = res.WriteEntity(t)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (s *config) createConfig(req *restful.Request, res *restful.Response) {
	// Verify the validity of parameters
	var createReq apis.CreateConfigRequest
	if err := req.ReadEntity(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&createReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}

	config, err := s.ConfigService.CreateConfig(req.Request.Context(), "", createReq)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(config); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (s *config) updateConfig(req *restful.Request, res *restful.Response) {
	// Verify the validity of parameters
	var updateReq apis.UpdateConfigRequest
	if err := req.ReadEntity(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := validate.Struct(&updateReq); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}

	config, err := s.ConfigService.UpdateConfig(req.Request.Context(), "", req.PathParameter("configName"), updateReq)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(config); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (s *config) getConfigs(req *restful.Request, res *restful.Response) {
	values, err := readsValues(req, s.RbacService, "config")
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	configs, err := s.ConfigService.ListConfigs(req.Request.Context(), "", req.QueryParameter("template"), values)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	err = res.WriteEntity(apis.ListConfigResponse{Configs: configs})
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (s *config) getConfig(req *restful.Request, res *restful.Response) {
	t, err := s.ConfigService.GetConfig(req.Request.Context(), "", req.PathParameter("configName"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := withoutValuesUnlessRead(req, s.RbacService, "config", t); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	err = res.WriteEntity(t)
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

func (s *config) deleteConfig(req *restful.Request, res *restful.Response) {
	err := s.ConfigService.DeleteConfig(req.Request.Context(), "", req.PathParameter("configName"))
	if err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
	if err := res.WriteEntity(apis.EmptyResponse{}); err != nil {
		bcode.ReturnError(req, res, err)
		return
	}
}

// readsValues is whether a config read returns values: unless the caller
// asks properties=exclude, only to a caller holding properties on resource.
func readsValues(req *restful.Request, rbac service.RBACService, resource string) (bool, error) {
	if req.QueryParameter("properties") == "exclude" {
		return false, nil
	}
	return rbac.Allows(req.Request.Context(), resource, req.PathParameter, "properties")
}

// withoutValuesUnlessRead drops c's values unless readsValues allows them.
func withoutValuesUnlessRead(req *restful.Request, rbac service.RBACService, resource string, c *apis.Config) error {
	values, err := readsValues(req, rbac, resource)
	if err != nil {
		return err
	}
	if !values {
		c.Properties = nil
	}
	return nil
}

// templateCheck checks a config template read with the configTemplate action
// where the caller holds it, and with config's otherwise, which reads templates
// too. scope is "" for the platform or "project/".
func templateCheck(rbac service.RBACService, scope, action string) restful.FilterFunction {
	template := rbac.CheckPerm(scope+"configTemplate", action)
	config := rbac.CheckPerm(scope+"config", action)
	return func(req *restful.Request, res *restful.Response, chain *restful.FilterChain) {
		if ok, err := rbac.Allows(req.Request.Context(), scope+"configTemplate", req.PathParameter, action); err == nil && ok {
			template(req, res, chain)
			return
		}
		config(req, res, chain)
	}
}
