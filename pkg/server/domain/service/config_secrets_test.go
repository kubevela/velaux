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
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apiserver/pkg/endpoints/request"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	configv1alpha1 "github.com/oam-dev/kubevela/apis/config.oam.dev/v1alpha1"
	"github.com/oam-dev/kubevela/apis/types"
	"github.com/oam-dev/kubevela/pkg/config"
	common2 "github.com/oam-dev/kubevela/pkg/utils/common"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	apiserverutils "github.com/kubevela/velaux/pkg/server/utils"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

func secret(ns, name string, typ corev1.SecretType, labels map[string]string, keys ...string) *corev1.Secret {
	data := map[string][]byte{}
	for _, k := range keys {
		data[k] = []byte("value-of-" + k)
	}
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: ns, Labels: labels},
		Type:       typ,
		Data:       data,
	}
}

func secretsService(t *testing.T, funcs interceptor.Funcs, objs ...client.Object) *configServiceImpl {
	t.Helper()
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).WithObjects(objs...).WithInterceptorFuncs(funcs).Build()
	return &configServiceImpl{KubeClient: cli, Factory: config.NewConfigFactory(cli), ProjectService: shopProject{}}
}

func jsonSecret(ns, name string, typ corev1.SecretType, labels map[string]string, data map[string]string) *corev1.Secret {
	s := secret(ns, name, typ, labels)
	for k, v := range data {
		s.Data[k] = []byte(v)
	}
	return s
}

// A Config's properties may come from a Secret key holding them as a JSON object,
// so the form offers those keys where the Config is made: names, types and keys,
// never what they hold.
func TestListSecretsOffersTheConfigNamespacesSecrets(t *testing.T) {
	props := `{"registry":"ghcr.io"}`
	svc := secretsService(t, interceptor.Funcs{},
		jsonSecret("team-shop", "hf-credentials", corev1.SecretTypeOpaque, nil, map[string]string{"properties": props, "token": "abc", "list": `[1]`}),
		jsonSecret("team-shop", "ghcr-pull", corev1.SecretTypeDockerConfigJson, nil, map[string]string{corev1.DockerConfigJsonKey: `{"auths":{}}`}),
		jsonSecret("team-shop", "plain-token", corev1.SecretTypeOpaque, nil, map[string]string{"token": "abc"}),
		jsonSecret("team-shop", "sh.helm.release.v1.shop.v1", "helm.sh/release.v1", nil, map[string]string{"release": props}),
		jsonSecret("team-shop", "builder-token", corev1.SecretTypeServiceAccountToken, nil, map[string]string{"token": props}),
		jsonSecret("team-shop", "made-by-velaux", corev1.SecretTypeOpaque, map[string]string{types.LabelConfigCatalog: types.VelaCoreConfig}, map[string]string{"registry": props}),
		jsonSecret("team-other", "not-ours", corev1.SecretTypeOpaque, nil, map[string]string{"properties": props}),
		jsonSecret(types.DefaultKubeVelaNS, "shared-admin", corev1.SecretTypeOpaque, nil, map[string]string{"properties": props}),
		jsonSecret(types.DefaultKubeVelaNS, "signing-key", corev1.SecretTypeOpaque, nil, map[string]string{"key": "c2VjcmV0"}),
	)

	got, err := svc.ListSecrets(context.Background(), "shop")
	require.NoError(t, err)
	assert.Equal(t, []*apis.SecretSummary{
		{Name: "ghcr-pull", Type: string(corev1.SecretTypeDockerConfigJson), Keys: []string{corev1.DockerConfigJsonKey}},
		{Name: "hf-credentials", Type: string(corev1.SecretTypeOpaque), Keys: []string{"properties"}},
	}, got, "a project's Config offers its namespace's keys holding a JSON object, leaving out release records, tokens and Configs")

	got, err = svc.ListSecrets(context.Background(), NoProject)
	require.NoError(t, err)
	assert.Equal(t, []*apis.SecretSummary{
		{Name: "shared-admin", Type: string(corev1.SecretTypeOpaque), Keys: []string{"properties"}},
	}, got, "a shared Config offers the system namespace's")
}

// The list is read as the signed-in user, so Kubernetes decides what they see;
// a refusal reaches the form as one it can fall back from.
func TestListSecretsPassesOnARefusal(t *testing.T) {
	svc := secretsService(t, interceptor.Funcs{
		List: func(ctx context.Context, cli client.WithWatch, list client.ObjectList, opts ...client.ListOption) error {
			return apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, "", nil)
		},
	})

	_, err := svc.ListSecrets(context.Background(), NoProject)
	assert.ErrorIs(t, err, bcode.ErrSecretsForbidden)
}

func propertiesSecret(name, key, value string) *corev1.Secret {
	return &corev1.Secret{
		ObjectMeta: metav1.ObjectMeta{Name: name, Namespace: "team-shop"},
		Data:       map[string][]byte{key: []byte(value)},
	}
}

// A config may take its properties from a Secret in its namespace, whose key
// holds them as a JSON object, as the Config webhook reads them.
func TestCreateConfigFromASecret(t *testing.T) {
	ctx := context.Background()
	svc, cli := configCRDService(t,
		propertiesSecret("cluster-props", "properties", `{"clusterName":"prod-eu-1","environment":"prod"}`),
		propertiesSecret("custom-key", "cfg", `{"clusterName":"dev-1","environment":"dev"}`),
		propertiesSecret("not-json", "properties", `clusterName: prod`),
		propertiesSecret("wrong-shape", "properties", `{"clusterName":"x","environment":"qa"}`),
		propertiesSecret("incomplete", "properties", `{"clusterName":"x"}`),
	)
	svc.ProjectService = shopProject{}
	from := func(name, key string) *apis.PropertiesFrom {
		return &apis.PropertiesFrom{SecretRef: apis.SecretKeyRef{Name: name, Key: key}}
	}
	create := func(name string, f *apis.PropertiesFrom) error {
		_, err := svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
			Name: name, Template: apis.NamespacedName{Name: "cluster-info"}, PropertiesFrom: f,
		})
		return err
	}

	require.NoError(t, create("eu", from("cluster-props", "")))
	got := &configv1alpha1.Config{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "team-shop", Name: "eu"}, got))
	assert.Nil(t, got.Spec.Properties, "the properties stay in the Secret")
	assert.Equal(t, &configv1alpha1.PropertiesReference{SecretRef: configv1alpha1.SecretKeySelector{Name: "cluster-props"}}, got.Spec.PropertiesFrom)

	assert.NoError(t, create("dev", from("custom-key", "cfg")), "a key other than properties")
	assert.ErrorIs(t, create("missing", from("no-such-secret", "")), bcode.ErrPropertiesSecretNotFound)
	assert.ErrorIs(t, create("nokey", from("custom-key", "")), bcode.ErrPropertiesSecretKey, "the default key is properties")
	assert.ErrorIs(t, create("yaml", from("not-json", "")), bcode.ErrPropertiesSecretKey, "the key holds a JSON object")
	assert.Error(t, create("qa", from("wrong-shape", "")), "the properties must suit the template")
	assert.Error(t, create("partial", from("incomplete", "")), "the properties must give every field the template requires")

	_, err := svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "both", Template: apis.NamespacedName{Name: "cluster-info"},
		Properties: `{"clusterName":"x","environment":"dev"}`, PropertiesFrom: from("cluster-props", ""),
	})
	assert.ErrorIs(t, err, bcode.ErrPropertiesTwice)

	_, err = svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "legacy", Template: apis.NamespacedName{Name: "image-registry"}, PropertiesFrom: from("cluster-props", ""),
	})
	assert.ErrorIs(t, err, bcode.ErrPropertiesFromNeedsConfig, "a legacy template's configs are Secrets VelaUX writes")
}

// The Secret is read as the signed-in user, so they may point a config only at
// a Secret they may read.
func TestCreateConfigFromASecretTheUserCannotRead(t *testing.T) {
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).
		WithObjects(propertiesSecret("cluster-props", "properties", `{}`),
			&configv1alpha1.ConfigTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "cluster-info", Namespace: types.DefaultKubeVelaNS},
				Spec:       configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "system"},
			}).
		WithInterceptorFuncs(interceptor.Funcs{
			Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
				if _, ok := obj.(*corev1.Secret); ok && key.Name == "cluster-props" {
					return apierrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, key.Name, nil)
				}
				return c.Get(ctx, key, obj, opts...)
			},
		}).Build()
	svc := &configServiceImpl{KubeClient: cli, Factory: config.NewConfigFactory(cli), ProjectService: shopProject{}}

	_, err := svc.CreateConfig(context.Background(), "shop", apis.CreateConfigRequest{
		Name: "eu", Template: apis.NamespacedName{Name: "cluster-info"},
		PropertiesFrom: &apis.PropertiesFrom{SecretRef: apis.SecretKeyRef{Name: "cluster-props"}},
	})
	assert.ErrorIs(t, err, bcode.ErrSecretsForbidden)
}

// A sensitive template's configs cannot be written inline from VelaUX, but may
// take their properties from a Secret.
func TestASensitiveTemplateTakesItsPropertiesFromASecret(t *testing.T) {
	ctx := context.Background()
	svc, _ := configCRDService(t,
		propertiesSecret("cluster-props", "properties", `{"clusterName":"prod-eu-1","environment":"prod"}`),
		&configv1alpha1.ConfigTemplate{
			ObjectMeta: metav1.ObjectMeta{Name: "secret-cluster-info", Namespace: types.DefaultKubeVelaNS},
			Spec:       configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "system", Sensitive: true},
		})
	svc.ProjectService = shopProject{}

	_, err := svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "inline", Template: apis.NamespacedName{Name: "secret-cluster-info"},
		Properties: `{"clusterName":"prod-eu-1","environment":"prod"}`,
	})
	assert.ErrorIs(t, err, bcode.ErrSensitiveConfigTemplate)

	_, err = svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "from-secret", Template: apis.NamespacedName{Name: "secret-cluster-info"},
		PropertiesFrom: &apis.PropertiesFrom{SecretRef: apis.SecretKeyRef{Name: "cluster-props"}},
	})
	assert.NoError(t, err)
}

// An update may move a config's properties into a Secret, or back.
func TestUpdateConfigMovesPropertiesToASecretAndBack(t *testing.T) {
	ctx := context.Background()
	svc, cli := configCRDService(t,
		propertiesSecret("cluster-props", "properties", `{"clusterName":"prod-eu-1","environment":"prod"}`))
	svc.ProjectService = shopProject{}
	_, err := svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "eu", Template: apis.NamespacedName{Name: "cluster-info"}, Properties: `{"clusterName":"a","environment":"dev"}`,
	})
	require.NoError(t, err)

	_, err = svc.UpdateConfig(ctx, "shop", "eu", apis.UpdateConfigRequest{
		PropertiesFrom: &apis.PropertiesFrom{SecretRef: apis.SecretKeyRef{Name: "cluster-props"}},
	})
	require.NoError(t, err)
	got := &configv1alpha1.Config{}
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "team-shop", Name: "eu"}, got))
	assert.Nil(t, got.Spec.Properties)
	require.NotNil(t, got.Spec.PropertiesFrom)

	out, err := svc.UpdateConfig(ctx, "shop", "eu", apis.UpdateConfigRequest{Properties: `{"clusterName":"b","environment":"dev"}`})
	require.NoError(t, err)
	require.NoError(t, cli.Get(ctx, client.ObjectKey{Namespace: "team-shop", Name: "eu"}, got))
	assert.Nil(t, got.Spec.PropertiesFrom)
	assert.Nil(t, out.PropertiesFrom)
}

// onlyVelaUXReadsTemplates refuses a ConfigTemplate to anyone but VelaUX itself,
// as the cluster refuses a project's members the system namespace's.
func onlyVelaUXReadsTemplates() interceptor.Funcs {
	asVelaUX := func(ctx context.Context) bool {
		u, ok := request.UserFrom(apiserverutils.ContextWithUserInfo(ctx))
		if !ok || u == nil {
			return true
		}
		for _, g := range u.GetGroups() {
			if g == apiserverutils.UXAdminGroup {
				return true
			}
		}
		return false
	}
	return interceptor.Funcs{
		Get: func(ctx context.Context, c client.WithWatch, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
			if _, ok := obj.(*configv1alpha1.ConfigTemplate); ok && !asVelaUX(ctx) {
				return apierrors.NewForbidden(schema.GroupResource{Group: "config.oam.dev", Resource: "configtemplates"}, key.Name, nil)
			}
			return c.Get(ctx, key, obj, opts...)
		},
	}
}

// VelaUX offers the system namespace's templates to every project and renders
// them as itself, so a project member makes and changes configs of them
// without reading templates themselves.
func TestAProjectMemberMakesAConfigOfASystemTemplate(t *testing.T) {
	cli := fake.NewClientBuilder().WithScheme(common2.Scheme).
		WithObjects(propertiesSecret("cluster-props", "properties", `{"clusterName":"prod-eu-1","environment":"prod"}`),
			&configv1alpha1.ConfigTemplate{
				ObjectMeta: metav1.ObjectMeta{Name: "cluster-info", Namespace: types.DefaultKubeVelaNS},
				Spec:       configv1alpha1.ConfigTemplateSpec{Template: clusterInfoTemplate, Scope: "system"},
			}).
		WithInterceptorFuncs(onlyVelaUXReadsTemplates()).Build()
	svc := &configServiceImpl{KubeClient: cli, Factory: config.NewConfigFactory(cli), ProjectService: shopProject{}}
	ctx := apiserverutils.WithProject(apiserverutils.WithUsername(context.Background(), "dev"), "shop")

	_, err := svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "inline", Template: apis.NamespacedName{Name: "cluster-info"}, Properties: `{"clusterName":"a","environment":"dev"}`,
	})
	require.NoError(t, err)
	_, err = svc.CreateConfig(ctx, "shop", apis.CreateConfigRequest{
		Name: "from-secret", Template: apis.NamespacedName{Name: "cluster-info"},
		PropertiesFrom: &apis.PropertiesFrom{SecretRef: apis.SecretKeyRef{Name: "cluster-props"}},
	})
	require.NoError(t, err)
	_, err = svc.UpdateConfig(ctx, "shop", "inline", apis.UpdateConfigRequest{Properties: `{"clusterName":"b","environment":"dev"}`})
	require.NoError(t, err)
}

// A template's detail says whether it is legacy, so the form offers a Secret for
// the properties only where a Config could read one.
func TestTemplateDetailSaysWhetherItIsLegacy(t *testing.T) {
	svc, _ := configCRDService(t)
	legacy, err := svc.GetTemplate(context.Background(), config.NamespacedName{Name: "image-registry"})
	require.NoError(t, err)
	assert.True(t, legacy.Legacy)
	current, err := svc.GetTemplate(context.Background(), config.NamespacedName{Name: "cluster-info"})
	require.NoError(t, err)
	assert.False(t, current.Legacy)
}
