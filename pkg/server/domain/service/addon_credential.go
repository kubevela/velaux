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

package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"

	"cuelang.org/go/cue"
	"github.com/oam-dev/kubevela/apis/types"
	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/config"
	icontext "github.com/oam-dev/kubevela/pkg/config/context"
	velautils "github.com/oam-dev/kubevela/pkg/utils"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/klog/v2"
	"sigs.k8s.io/controller-runtime/pkg/client"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// systemScope is a Config template's scope for configs kept in vela-system.
const systemScope = "system"

// addonSystemTemplates parses the system Config templates an addon version
// ships. These are the ones written to vela-system, where an addon's
// credentials are made before it is enabled.
func (u *addonServiceImpl) addonSystemTemplates(ctx context.Context, name, registry, version string) ([]*config.Template, error) {
	addon, from, err := u.registryAddon(ctx, name, registry, version)
	if err != nil {
		return nil, err
	}
	// The templates are read from the package the installer applies: a
	// versioned registry leaves them out of an addon's UI data.
	pkg, err := pkgaddon.LoadInstallPackage(utils.AsVelaUXAdmin(ctx), u.KubeClient, from, u.addonRegistryCache, name, addon.Version)
	if err != nil {
		return nil, err
	}
	return u.systemTemplates(ctx, name, pkg.ConfigTemplates), nil
}

// systemTemplates parses an addon's config template files, keeping the
// system ones. A file that does not parse is left out, as the installer would
// fail on it too.
func (u *addonServiceImpl) systemTemplates(ctx context.Context, name string, files []pkgaddon.ElementFile) []*config.Template {
	var templates []*config.Template
	for _, f := range files {
		t, err := u.ConfigFactory.ParseTemplate(ctx, "", []byte(f.Data))
		if err != nil {
			klog.Warningf("config template %s of addon %s not offered: %s", velautils.Sanitize(f.Name), velautils.Sanitize(name), velautils.Sanitize(err.Error()))
			continue
		}
		if t.Scope != systemScope {
			continue
		}
		t.Namespace = types.DefaultKubeVelaNS
		templates = append(templates, t)
	}
	return templates
}

// ListAddonConfigTemplates lists the system Config templates an addon version
// ships, as its registry serves them.
func (u *addonServiceImpl) ListAddonConfigTemplates(ctx context.Context, name, registry, version string) ([]*apis.AddonConfigTemplate, error) {
	templates, err := u.addonSystemTemplates(ctx, name, registry, version)
	if err != nil {
		return nil, err
	}
	return u.describeTemplates(ctx, templates)
}

// describeTemplates gives each template's form, and whether the cluster
// already has a template of that name.
func (u *addonServiceImpl) describeTemplates(ctx context.Context, templates []*config.Template) ([]*apis.AddonConfigTemplate, error) {
	list := []*apis.AddonConfigTemplate{}
	for _, t := range templates {
		_, err := u.ConfigFactory.LoadTemplate(utils.AsVelaUXAdmin(ctx), t.Name, t.Namespace)
		if err != nil && !errors.Is(err, config.ErrTemplateNotFound) {
			return nil, err
		}
		list = append(list, &apis.AddonConfigTemplate{
			ConfigTemplate: apis.ConfigTemplate{
				Alias:       t.Alias,
				Name:        t.Name,
				Namespace:   t.Namespace,
				Description: t.Description,
				Scope:       t.Scope,
				Sensitive:   t.Sensitive,
			},
			Installed: err == nil,
			UISchema:  configTemplateUISchema(ctx, t),
		})
	}
	return list, nil
}

// CreateAddonCredential renders an addon's system Config template from its
// registry and creates the Secret it outputs in vela-system, as the user. The
// Secret is labelled as a config of that template, so once the addon has
// installed the template it is listed with the rest.
func (u *addonServiceImpl) CreateAddonCredential(ctx context.Context, name string, req apis.CreateAddonCredentialRequest) (*apis.AddonCredential, error) {
	templates, err := u.addonSystemTemplates(ctx, name, req.Registry, req.Version)
	if err != nil {
		return nil, err
	}
	return u.writeCredential(ctx, templates, req)
}

// writeCredential creates the Secret the named template renders.
func (u *addonServiceImpl) writeCredential(ctx context.Context, templates []*config.Template, req apis.CreateAddonCredentialRequest) (*apis.AddonCredential, error) {
	var template *config.Template
	for _, t := range templates {
		if t.Name == req.Template {
			template = t
		}
	}
	if template == nil {
		return nil, bcode.ErrAddonConfigTemplateNotExist
	}
	secret, err := renderCredentialSecret(ctx, template, req)
	if err != nil {
		return nil, err
	}
	// Whether the name is taken is VelaUX's own check; the write is the user's.
	var existing corev1.Secret
	err = u.KubeClient.Get(utils.AsVelaUXAdmin(ctx), client.ObjectKey{Namespace: secret.Namespace, Name: secret.Name}, &existing)
	if err == nil {
		return nil, bcode.ErrAddonCredentialExist
	}
	if !kerrors.IsNotFound(err) {
		return nil, err
	}
	if err := u.KubeClient.Create(ctx, secret); err != nil {
		switch {
		case kerrors.IsAlreadyExists(err):
			return nil, bcode.ErrAddonCredentialExist
		case kerrors.IsForbidden(err):
			return nil, bcode.ErrAddonCredentialForbidden
		}
		return nil, err
	}
	keys := []string{}
	for k := range secret.StringData {
		keys = append(keys, k)
	}
	for k := range secret.Data {
		if k != config.SaveInputPropertiesKey {
			keys = append(keys, k)
		}
	}
	sort.Strings(keys)
	return &apis.AddonCredential{Secret: secret.Namespace + "/" + secret.Name, Keys: keys}, nil
}

// renderCredentialSecret renders the Secret a system Config template outputs,
// labelled and annotated as the config factory writes a config's Secret. A
// template that writes anything beside its Secret is refused: those objects
// are the Configs API's to make once the addon is enabled.
func renderCredentialSecret(ctx context.Context, template *config.Template, req apis.CreateAddonCredentialRequest) (*corev1.Secret, error) {
	if template.ExpandedWriter.Nacos != nil {
		return nil, bcode.ErrAddonConfigTemplateNotSecret
	}
	properties := req.Properties
	if properties == nil {
		properties = map[string]interface{}{}
	}
	renderCtx := icontext.ConfigRenderContext{Name: req.Name, Namespace: template.Namespace}
	val, err := config.RenderTemplate(ctx, template.Template, template.ExpandedWriter, renderCtx, properties)
	if err != nil {
		return nil, bcode.ErrAddonCredentialInvalid.SetMessage(err.Error())
	}
	if val.LookupPath(cue.ParsePath(config.TemplateOutputs)).Exists() {
		return nil, bcode.ErrAddonConfigTemplateNotSecret
	}
	var validation config.Validation
	if v := val.LookupPath(cue.ParsePath(config.TemplateValidationReturns)); v.Exists() {
		if err := v.Decode(&validation); err != nil {
			return nil, fmt.Errorf("the validation.$returns of config template %s is not a validation: %w", template.Name, err)
		}
	}
	if validation.Message != "" {
		return nil, bcode.ErrAddonCredentialInvalid.SetMessage(validation.Message)
	}
	output := val.LookupPath(cue.ParsePath(config.TemplateOutput))
	if !output.Exists() {
		return nil, bcode.ErrAddonConfigTemplateNotSecret
	}
	secret := &corev1.Secret{}
	if err := output.Decode(secret); err != nil {
		return nil, fmt.Errorf("the output of config template %s is not a Secret: %w", template.Name, err)
	}
	if secret.Kind != "" && secret.Kind != "Secret" {
		return nil, bcode.ErrAddonConfigTemplateNotSecret
	}
	secret.Name, secret.Namespace = req.Name, template.Namespace
	if secret.Type == "" {
		secret.Type = corev1.SecretType("/" + template.Name)
	}
	if secret.Labels == nil {
		secret.Labels = map[string]string{}
	}
	secret.Labels[types.LabelConfigCatalog] = types.VelaCoreConfig
	secret.Labels[types.LabelConfigType] = template.Name
	secret.Labels[types.LabelConfigScope] = template.Scope
	if secret.Annotations == nil {
		secret.Annotations = map[string]string{}
	}
	delete(secret.Annotations, types.AnnotationConfigNacosEndpoint)
	secret.Annotations[types.AnnotationConfigSensitive] = fmt.Sprintf("%t", template.Sensitive)
	secret.Annotations[types.AnnotationConfigTemplateNamespace] = template.Namespace
	secret.Annotations[types.AnnotationConfigAlias] = req.Alias
	secret.Annotations[types.AnnotationConfigDescription] = req.Description
	pp, err := json.Marshal(properties)
	if err != nil {
		return nil, err
	}
	if secret.Data == nil {
		secret.Data = map[string][]byte{}
	}
	secret.Data[config.SaveInputPropertiesKey] = pp
	return secret, nil
}
