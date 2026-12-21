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
	"errors"
	"testing"

	"github.com/kubevela/velaux/pkg/server/utils/bcode"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	configv1alpha1 "github.com/oam-dev/kubevela/apis/config.oam.dev/v1alpha1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/config"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

const clusterInfoTemplate = `
metadata: {name: "cluster-info", alias: "Cluster info", scope: "system"}
template: {
	outputs: info: {apiVersion: "v1", kind: "ConfigMap", metadata: {name: "cluster-info", namespace: "vela-system"}, data: parameter}
	parameter: {
		clusterName: string
		environment: "dev" | "staging" | "prod"
	}
}
`

const legacyTemplate = `
metadata: {name: "image-registry", alias: "Image registry", scope: "system"}
template: {
	parameter: registry: string
}
`

func configCRDService(t *testing.T, objs ...client.Object) (*configServiceImpl, client.Client) {
	t.Helper()
	legacy := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: config.TemplateConfigMapNamePrefix + "image-registry", Namespace: types.DefaultKubeVelaNS,
			Labels:      map[string]string{types.LabelConfigCatalog: types.VelaCoreConfig, types.LabelConfigScope: "system"},
			Annotations: map[string]string{types.AnnotationConfigAlias: "Image registry"}},
		Data: map[string]string{config.SaveTemplateKey: legacyTemplate},
	}
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).
		WithStatusSubresource(&configv1alpha1.Config{}).
		WithObjects(append(objs, legacy,
			&configv1alpha1.ConfigTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "cluster-info", Namespace: types.DefaultKubeVelaNS},
				Spec:       configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "system", Alias: "Cluster info"},
			},
			&configv1alpha1.ConfigTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "source-cluster-info-1234", Namespace: types.DefaultKubeVelaNS,
					Labels: map[string]string{types.LabelSourceDefinitionName: "cluster-info"}},
				Spec: configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "system"},
			})...).Build()
	return &configServiceImpl{KubeClient: cli, Factory: config.NewConfigFactory(cli)}, cli
}

func TestListTemplatesMarksLegacy(t *testing.T) {
	svc, _ := configCRDService(t)
	templates, err := svc.ListTemplates(context.Background(), NoProject, "system")
	require.NoError(t, err)
	legacy := map[string]bool{}
	for _, tpl := range templates {
		legacy[tpl.Name] = tpl.Legacy
	}
	assert.Equal(t, map[string]bool{"cluster-info": false, "image-registry": true}, legacy,
		"a ConfigTemplate is listed, a ConfigMap template is legacy, and a source's generated template is not offered")
}

// The Config webhook refuses any change to templateRef, so an update has to
// leave it as written, even where it names the template's namespace only by
// default.
func TestUpdatingAConfigKeepsItsTemplateRef(t *testing.T) {
	ctx := context.Background()
	existing := &configv1alpha1.Config{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster-info", Namespace: types.DefaultKubeVelaNS},
		Spec: configv1alpha1.ConfigSpec{
			TemplateRef: &configv1alpha1.ConfigTemplateReference{Name: "cluster-info"},
			Properties:  &runtime.RawExtension{Raw: []byte(`{"clusterName":"a","environment":"dev"}`)},
		},
	}
	svc, cli := configCRDService(t, existing)
	_, err := svc.UpdateConfig(ctx, NoProject, "cluster-info", apis.UpdateConfigRequest{Properties: `{"clusterName":"a","environment":"prod"}`})
	require.NoError(t, err)
	got := &configv1alpha1.Config{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: "cluster-info"}, got))
	assert.Equal(t, configv1alpha1.ConfigTemplateReference{Name: "cluster-info"}, *got.Spec.TemplateRef)
}

// Migration adopts a config before its template, so a Config can stand on a template
// that is still a legacy ConfigMap; editing it resolves the template either way.
func TestAConfigOnALegacyTemplateCanBeUpdated(t *testing.T) {
	ctx := context.Background()
	existing := &configv1alpha1.Config{
		ObjectMeta: metav1.ObjectMeta{Name: "registry", Namespace: types.DefaultKubeVelaNS},
		Spec: configv1alpha1.ConfigSpec{
			TemplateRef: &configv1alpha1.ConfigTemplateReference{Name: "image-registry", Namespace: types.DefaultKubeVelaNS},
			Properties:  &runtime.RawExtension{Raw: []byte(`{"registry":"a.example.com"}`)},
		},
	}
	svc, cli := configCRDService(t, existing)
	_, err := svc.UpdateConfig(ctx, NoProject, "registry", apis.UpdateConfigRequest{Properties: `{"registry":"b.example.com"}`})
	require.NoError(t, err)
	got := &configv1alpha1.Config{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: "registry"}, got))
	assert.JSONEq(t, `{"registry":"b.example.com"}`, string(got.Spec.Properties.Raw))

	_, err = svc.UpdateConfig(ctx, NoProject, "registry", apis.UpdateConfigRequest{Properties: `{"registry":1}`})
	require.Error(t, err, "the legacy template still validates the properties")
}

func TestConfigsOfATemplateCRDAreConfigCRs(t *testing.T) {
	ctx := context.Background()
	svc, cli := configCRDService(t)

	created, err := svc.CreateConfig(ctx, NoProject, apis.CreateConfigRequest{
		Name:       "cluster-info",
		Template:   apis.NamespacedName{Name: "cluster-info"},
		Properties: `{"clusterName":"prod-eu-1","environment":"dev"}`,
	})
	require.NoError(t, err)
	assert.False(t, created.Legacy)

	cr := &configv1alpha1.Config{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: "cluster-info"}, cr))
	assert.Equal(t, "cluster-info", cr.Spec.TemplateRef.Name)
	assert.JSONEq(t, `{"clusterName":"prod-eu-1","environment":"dev"}`, string(cr.Spec.Properties.Raw))

	_, err = svc.CreateConfig(ctx, NoProject, apis.CreateConfigRequest{
		Name: "broken", Template: apis.NamespacedName{Name: "cluster-info"}, Properties: `{"clusterName":"x","environment":"qa"}`,
	})
	assert.Error(t, err, "properties the template refuses are refused before a Config is written")

	cr.Status.Phase = configv1alpha1.ConfigPhase("Available")
	require.NoError(t, cli.Status().Update(ctx, cr))
	configs, err := svc.ListConfigs(ctx, NoProject, "", true)
	require.NoError(t, err)
	require.Len(t, configs, 1)
	assert.Equal(t, "cluster-info", configs[0].Name)
	assert.Equal(t, "Available", configs[0].Phase)
	assert.Equal(t, "prod-eu-1", configs[0].Properties["clusterName"])

	_, err = svc.UpdateConfig(ctx, NoProject, "cluster-info", apis.UpdateConfigRequest{Properties: `{"clusterName":"prod-eu-1","environment":"prod"}`})
	require.NoError(t, err)
	got, err := svc.GetConfig(ctx, NoProject, "cluster-info")
	require.NoError(t, err)
	assert.Equal(t, "prod", got.Properties["environment"])

	require.NoError(t, svc.DeleteConfig(ctx, NoProject, "cluster-info"))
	assert.Error(t, cli.Get(ctx, client.ObjectKey{Namespace: types.DefaultKubeVelaNS, Name: "cluster-info"}, &configv1alpha1.Config{}))
}

func TestSourceCacheConfigsAreNotListed(t *testing.T) {
	ctx := context.Background()
	cached := &configv1alpha1.Config{
		ObjectMeta: metav1.ObjectMeta{Name: "cluster-info-5bdee5ba", Namespace: types.DefaultKubeVelaNS,
			Labels: map[string]string{types.LabelSourceDefinitionName: "cluster-info"}},
		Spec: configv1alpha1.ConfigSpec{TemplateRef: &configv1alpha1.ConfigTemplateReference{Name: "source-cluster-info-1234"}},
	}
	svc, _ := configCRDService(t, cached)
	_, err := svc.CreateConfig(ctx, NoProject, apis.CreateConfigRequest{
		Name:       "cluster-info",
		Template:   apis.NamespacedName{Name: "cluster-info"},
		Properties: `{"clusterName":"prod-eu-1","environment":"dev"}`,
	})
	require.NoError(t, err)

	configs, err := svc.ListConfigs(ctx, NoProject, "", false)
	require.NoError(t, err)
	var names []string
	for _, c := range configs {
		names = append(names, c.Name)
	}
	assert.Equal(t, []string{"cluster-info"}, names, "a source's cached value is not a config anyone wrote")
}

func TestProjectTemplateUISchemaIsItsOwn(t *testing.T) {
	uiSchema := func(namespace, label string) *corev1.ConfigMap {
		return &corev1.ConfigMap{
			ObjectMeta: metav1.ObjectMeta{Name: "config-uischema-team-info", Namespace: namespace},
			Data:       map[string]string{types.UISchema: `[{"jsonKey":"clusterName","label":"` + label + `"}]`},
		}
	}
	svc, _ := configCRDService(t,
		&configv1alpha1.ConfigTemplate{
			ObjectMeta: metav1.ObjectMeta{Name: "team-info", Namespace: "shop"},
			Spec:       configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "project", Alias: "Team info"},
		},
		uiSchema("shop", "Shop's cluster"),
		uiSchema(types.DefaultKubeVelaNS, "Someone else's"),
	)
	detail, err := svc.GetTemplate(context.Background(), config.NamespacedName{Name: "team-info", Namespace: "shop"})
	require.NoError(t, err)
	labels := map[string]string{}
	for _, p := range detail.UISchema {
		labels[p.JSONKey] = p.Label
	}
	assert.Equal(t, "Shop's cluster", labels["clusterName"], "the UI schema beside the template, in its namespace")
}

// A Config rendered from a sensitive template, whether a ConfigTemplate or a
// legacy ConfigMap template, is listed and read without its properties.
func TestSensitiveConfigCRsAreReadWithoutProperties(t *testing.T) {
	ctx := context.Background()
	secretTemplate := &configv1alpha1.ConfigTemplate{
		ObjectMeta: metav1.ObjectMeta{Name: "db-password", Namespace: types.DefaultKubeVelaNS},
		Spec:       configv1alpha1.ConfigTemplateSpec{Template: legacyTemplate, Scope: "system", Sensitive: true},
	}
	legacySecretTemplate := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: config.TemplateConfigMapNamePrefix + "api-token", Namespace: types.DefaultKubeVelaNS,
			Labels:      map[string]string{types.LabelConfigCatalog: types.VelaCoreConfig, types.LabelConfigScope: "system"},
			Annotations: map[string]string{types.AnnotationConfigSensitive: "true"}},
		Data: map[string]string{config.SaveTemplateKey: legacyTemplate},
	}
	cr := func(name, template string) *configv1alpha1.Config {
		return &configv1alpha1.Config{
			ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: types.DefaultKubeVelaNS},
			Spec: configv1alpha1.ConfigSpec{
				TemplateRef: &configv1alpha1.ConfigTemplateReference{Name: template},
				Properties:  &runtime.RawExtension{Raw: []byte(`{"registry":"hunter2"}`)},
			},
		}
	}
	svc, _ := configCRDService(t, secretTemplate, legacySecretTemplate,
		cr("prod-db", "db-password"), cr("ci-token", "api-token"), cr("plain", "image-registry"))

	configs, err := svc.ListConfigs(ctx, NoProject, "", true)
	require.NoError(t, err)
	got := map[string]bool{}
	for _, c := range configs {
		got[c.Name] = c.Sensitive
		if c.Sensitive {
			assert.Nil(t, c.Properties, "%s is listed without its properties", c.Name)
		}
	}
	assert.Equal(t, map[string]bool{"prod-db": true, "ci-token": true, "plain": false}, got)

	for _, name := range []string{"prod-db", "ci-token"} {
		one, err := svc.GetConfig(ctx, NoProject, name)
		require.NoError(t, err)
		assert.True(t, one.Sensitive)
		assert.Nil(t, one.Properties, "%s is read without its properties", name)
	}
	plain, err := svc.GetConfig(ctx, NoProject, "plain")
	require.NoError(t, err)
	assert.Equal(t, "hunter2", plain.Properties["registry"])
}

// shopProject answers GetProject for the "shop" project, in namespace "team-shop".
type shopProject struct{ ProjectService }

func (shopProject) GetProject(_ context.Context, name string) (*model.Project, error) {
	return &model.Project{Name: name, Namespace: "team-shop"}, nil
}

// A config is rendered with VelaUX's own identity, so it may use only the templates VelaUX
// offers: the system namespace's, and for a project config the project namespace's.
func TestCreateConfigRefusesATemplateFromAnotherNamespace(t *testing.T) {
	ctx := context.Background()
	template := func(ns string) *configv1alpha1.ConfigTemplate {
		return &configv1alpha1.ConfigTemplate{
			ObjectMeta: metav1.ObjectMeta{Name: "cluster-info", Namespace: ns},
			Spec:       configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "project"},
		}
	}
	svc, _ := configCRDService(t, template("team-shop"), template("team-other"))
	svc.ProjectService = shopProject{}
	properties := `{"clusterName":"prod-eu-1","environment":"dev"}`

	_, err := svc.CreateConfig(ctx, NoProject, apis.CreateConfigRequest{
		Name: "global", Template: apis.NamespacedName{Name: "cluster-info", Namespace: "team-other"}, Properties: properties,
	})
	assert.ErrorIs(t, err, bcode.ErrTemplateNamespaceNotAllowed, "a global config uses only the system namespace's templates")

	_, err = svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "foreign", Template: apis.NamespacedName{Name: "cluster-info", Namespace: "team-other"}, Properties: properties,
	})
	assert.ErrorIs(t, err, bcode.ErrTemplateNamespaceNotAllowed, "another project's template is refused")

	_, err = svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "own", Template: apis.NamespacedName{Name: "cluster-info", Namespace: "team-shop"}, Properties: properties,
	})
	assert.NoError(t, err, "the project's own template is allowed")

	_, err = svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "system", Template: apis.NamespacedName{Name: "cluster-info"}, Properties: properties,
	})
	assert.NoError(t, err, "a system template is allowed")
}

// A config with no template is a legacy Secret, also where the ConfigTemplate kind is served.
func TestCreateConfigWithoutATemplateWhereConfigTemplatesAreServed(t *testing.T) {
	ctx := context.Background()
	svc, cli := configCRDService(t)
	// client-go refuses a Get with no name before it reaches the API server; the fake does not.
	svc.KubeClient = interceptor.NewClient(cli.(client.WithWatch), interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if key.Name == "" {
				return errors.New("resource name may not be empty")
			}
			return c.Get(ctx, key, obj, opts...)
		},
	})

	created, err := svc.CreateConfig(ctx, NoProject, apis.CreateConfigRequest{
		Name:       "no-template",
		Properties: `{"url":"kubevela.test.com"}`,
	})
	require.NoError(t, err)
	assert.Equal(t, "kubevela.test.com", created.Properties["url"])
}
