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
	"testing"

	"github.com/oam-dev/kubevela/apis/types"
	pkgaddon "github.com/oam-dev/kubevela/pkg/addon"
	"github.com/oam-dev/kubevela/pkg/config"
	velacommon "github.com/oam-dev/kubevela/pkg/utils/common"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	kerrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"sigs.k8s.io/controller-runtime/pkg/client/interceptor"

	apis "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

const kargoAdminTemplate = `
metadata: {
	name:        "kargo-admin"
	alias:       "Kargo Admin Account"
	description: "The Kargo admin account"
	sensitive:   true
	scope:       "system"
}
template: {
	output: {
		apiVersion: "v1"
		kind:       "Secret"
		metadata: {name: context.name, namespace: context.namespace}
		type: "Opaque"
		stringData: {
			ADMIN_ACCOUNT_PASSWORD_HASH:     parameter.passwordHash
			ADMIN_ACCOUNT_TOKEN_SIGNING_KEY: parameter.tokenSigningKey
		}
	}
	parameter: {
		// +ui:type=Password
		passwordHash: string
		tokenSigningKey: =~"^.{32,}$"
	}
}
`

const projectTemplate = `
metadata: {name: "kargo-credentials", scope: "project", sensitive: true}
template: {
	output: {apiVersion: "v1", kind: "Secret", stringData: password: parameter.password}
	parameter: password: string
}
`

const checkedTemplate = `
metadata: {name: "checked", scope: "system"}
template: {
	output: {apiVersion: "v1", kind: "Secret", stringData: token: parameter.token}
	validation: $returns: {
		result:  parameter.token != "nope"
		if !result {message: "the token is refused"}
	}
	parameter: token: string
}
`

const outputsTemplate = `
metadata: {name: "with-outputs", scope: "system"}
template: {
	output: {apiVersion: "v1", kind: "Secret", stringData: a: parameter.a}
	outputs: cm: {apiVersion: "v1", kind: "ConfigMap", metadata: {name: "x", namespace: "vela-system"}}
	parameter: a: string
}
`

const kargoProperties = `{"passwordHash": "$2y$10$abc", "tokenSigningKey": "0123456789abcdef0123456789abcdef"}`

func credentialService(t *testing.T, c client.Client) (*addonServiceImpl, []*config.Template) {
	t.Helper()
	u := &addonServiceImpl{KubeClient: c, ConfigFactory: config.NewConfigFactory(c)}
	templates := u.systemTemplates(context.Background(), "kargo", []pkgaddon.ElementFile{
		{Name: "kargo-admin.cue", Data: kargoAdminTemplate},
		{Name: "kargo-credentials.cue", Data: projectTemplate},
		{Name: "checked.cue", Data: checkedTemplate},
		{Name: "with-outputs.cue", Data: outputsTemplate},
		{Name: "broken.cue", Data: "metadata: {"},
	})
	return u, templates
}

func properties(t *testing.T, s string) map[string]interface{} {
	t.Helper()
	p := map[string]interface{}{}
	require.NoError(t, json.Unmarshal([]byte(s), &p))
	return p
}

func TestAddonSystemTemplatesKeepOnlyTheSystemOnesThatParse(t *testing.T) {
	_, templates := credentialService(t, fake.NewClientBuilder().WithScheme(velacommon.Scheme).Build())
	var names []string
	for _, tp := range templates {
		names = append(names, tp.Name)
		assert.Equal(t, types.DefaultKubeVelaNS, tp.Namespace)
	}
	assert.Equal(t, []string{"kargo-admin", "checked", "with-outputs"}, names)
}

func TestAddonConfigTemplatesSayWhetherTheClusterHasThem(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(velacommon.Scheme).Build()
	u, templates := credentialService(t, c)
	// The installer writes the template it parses, as a legacy ConfigMap.
	installed := templates[1].ConfigMap.DeepCopy()
	installed.Namespace = types.DefaultKubeVelaNS
	require.NoError(t, c.Create(context.Background(), installed))
	list, err := u.describeTemplates(context.Background(), templates)
	require.NoError(t, err)
	require.Len(t, list, 3)
	assert.Equal(t, "kargo-admin", list[0].Name)
	assert.Equal(t, "Kargo Admin Account", list[0].Alias)
	assert.True(t, list[0].Sensitive)
	assert.False(t, list[0].Installed)
	assert.True(t, list[1].Installed)
	var keys []string
	for _, p := range list[0].UISchema {
		keys = append(keys, p.JSONKey)
	}
	assert.ElementsMatch(t, []string{"passwordHash", "tokenSigningKey"}, keys)
}

func TestAddonCredentialIsTheTemplatesSecretLabelledAsItsConfig(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(velacommon.Scheme).Build()
	u, templates := credentialService(t, c)
	cred, err := u.writeCredential(context.Background(), templates, apis.CreateAddonCredentialRequest{
		Template: "kargo-admin", Name: "kargo-admin", Alias: "Kargo admin", Properties: properties(t, kargoProperties),
	})
	require.NoError(t, err)
	assert.Equal(t, "vela-system/kargo-admin", cred.Secret)
	assert.Equal(t, []string{"ADMIN_ACCOUNT_PASSWORD_HASH", "ADMIN_ACCOUNT_TOKEN_SIGNING_KEY"}, cred.Keys)

	var s corev1.Secret
	require.NoError(t, c.Get(context.Background(), client.ObjectKey{Namespace: "vela-system", Name: "kargo-admin"}, &s))
	assert.Equal(t, corev1.SecretTypeOpaque, s.Type)
	assert.Equal(t, "$2y$10$abc", string(s.Data["ADMIN_ACCOUNT_PASSWORD_HASH"])+s.StringData["ADMIN_ACCOUNT_PASSWORD_HASH"])
	assert.Equal(t, map[string]string{
		types.LabelConfigCatalog: types.VelaCoreConfig,
		types.LabelConfigType:    "kargo-admin",
		types.LabelConfigScope:   "system",
	}, s.Labels)
	assert.Equal(t, "true", s.Annotations[types.AnnotationConfigSensitive])
	assert.Equal(t, "Kargo admin", s.Annotations[types.AnnotationConfigAlias])

	// The config factory reads it as a config of the template, once that is installed.
	read, err := config.SecretInputProperties(&s)
	require.NoError(t, err)
	assert.Equal(t, "0123456789abcdef0123456789abcdef", read["tokenSigningKey"])
}

func TestAddonCredentialRefusals(t *testing.T) {
	existing := &corev1.Secret{ObjectMeta: metav1.ObjectMeta{Name: "taken", Namespace: "vela-system"}}
	for name, tc := range map[string]struct {
		req  apis.CreateAddonCredentialRequest
		want *bcode.Bcode
		msg  string
	}{
		"a template the addon does not ship": {
			req:  apis.CreateAddonCredentialRequest{Template: "other", Name: "x"},
			want: bcode.ErrAddonConfigTemplateNotExist,
		},
		"a project template": {
			req:  apis.CreateAddonCredentialRequest{Template: "kargo-credentials", Name: "x", Properties: map[string]interface{}{"password": "p"}},
			want: bcode.ErrAddonConfigTemplateNotExist,
		},
		"a value the parameter refuses": {
			req:  apis.CreateAddonCredentialRequest{Template: "kargo-admin", Name: "x", Properties: map[string]interface{}{"passwordHash": "h", "tokenSigningKey": "short"}},
			want: bcode.ErrAddonCredentialInvalid,
			msg:  "tokenSigningKey",
		},
		"a value the template's validation refuses": {
			req:  apis.CreateAddonCredentialRequest{Template: "checked", Name: "x", Properties: map[string]interface{}{"token": "nope"}},
			want: bcode.ErrAddonCredentialInvalid,
			msg:  "the token is refused",
		},
		"a template that writes more than its Secret": {
			req:  apis.CreateAddonCredentialRequest{Template: "with-outputs", Name: "x", Properties: map[string]interface{}{"a": "b"}},
			want: bcode.ErrAddonConfigTemplateNotSecret,
		},
		"a name already taken in vela-system": {
			req:  apis.CreateAddonCredentialRequest{Template: "checked", Name: "taken", Properties: map[string]interface{}{"token": "t"}},
			want: bcode.ErrAddonCredentialExist,
		},
	} {
		t.Run(name, func(t *testing.T) {
			c := fake.NewClientBuilder().WithScheme(velacommon.Scheme).WithObjects(existing).Build()
			u, templates := credentialService(t, c)
			_, err := u.writeCredential(context.Background(), templates, tc.req)
			var got *bcode.Bcode
			require.ErrorAs(t, err, &got)
			assert.Equal(t, tc.want.BusinessCode, got.BusinessCode)
			assert.Contains(t, got.Message, tc.msg)
			var secrets corev1.SecretList
			require.NoError(t, c.List(context.Background(), &secrets))
			assert.Len(t, secrets.Items, 1, "nothing is written")
		})
	}
}

func TestAddonCredentialRefusedToTheUserIsForbidden(t *testing.T) {
	c := fake.NewClientBuilder().WithScheme(velacommon.Scheme).WithInterceptorFuncs(interceptor.Funcs{
		Create: func(ctx context.Context, c client.WithWatch, obj client.Object, opts ...client.CreateOption) error {
			return kerrors.NewForbidden(schema.GroupResource{Resource: "secrets"}, obj.GetName(), nil)
		},
	}).Build()
	u, templates := credentialService(t, c)
	_, err := u.writeCredential(context.Background(), templates, apis.CreateAddonCredentialRequest{
		Template: "kargo-admin", Name: "kargo-admin", Properties: properties(t, kargoProperties),
	})
	assert.Equal(t, bcode.ErrAddonCredentialForbidden, err)
}
