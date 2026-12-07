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

package server

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

func TestTheInstalledIntegrationsAreReadFromTheirConfigMap(t *testing.T) {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "velaux-token-integrations", Namespace: "vela-system"},
		Data: map[string]string{"integrations": `
- name: ci
  type: github
  issuer: https://token.actions.githubusercontent.com
  audience: velaux-portal
  rules:
    - claims:
        - {claim: repository, op: equals, value: acme/platform}
      account: hub-joiner
      permissions: [hubs-join]
`},
	}
	cli := fake.NewClientBuilder().WithObjects(cm).Build()

	ins, found, err := readInstalledIntegrations(context.Background(), cli, "velaux-token-integrations")
	require.NoError(t, err)
	assert.True(t, found)
	assert.Equal(t, []apisv1.TokenIntegration{{
		Name: "ci", Type: "github", Issuer: "https://token.actions.githubusercontent.com", Audience: "velaux-portal",
		Rules: []apisv1.TokenRule{{
			Claims:      []apisv1.ClaimMatch{{Claim: "repository", Op: "equals", Value: "acme/platform"}},
			Account:     "hub-joiner",
			Permissions: []string{"hubs-join"},
		}},
	}}, ins)

	_, found, err = readInstalledIntegrations(context.Background(), cli, "missing")
	require.NoError(t, err)
	assert.False(t, found, "a ConfigMap not there yet is not an install that declares none")
}

func TestAnInstalledIntegrationWithAFieldItDoesNotKnowIsRefused(t *testing.T) {
	cm := &corev1.ConfigMap{
		ObjectMeta: metav1.ObjectMeta{Name: "velaux-token-integrations", Namespace: "vela-system"},
		Data:       map[string]string{"integrations": "- name: ci\n  issuers: https://typo.example.com\n"},
	}
	cli := fake.NewClientBuilder().WithObjects(cm).Build()
	_, _, err := readInstalledIntegrations(context.Background(), cli, "velaux-token-integrations")
	assert.ErrorContains(t, err, "issuers")
}

func TestAConfigMapWithoutTheIntegrationsKeyIsRefused(t *testing.T) {
	for name, data := range map[string]map[string]string{
		"a misspelt key": {"integration": "- name: ci\n  type: github\n"},
		"no data":        nil,
	} {
		t.Run(name, func(t *testing.T) {
			cm := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "velaux-token-integrations", Namespace: "vela-system"}, Data: data}
			cli := fake.NewClientBuilder().WithObjects(cm).Build()
			_, found, err := readInstalledIntegrations(context.Background(), cli, "velaux-token-integrations")
			assert.True(t, found)
			assert.Error(t, err, "applying it would remove every installed integration")
		})
	}
}
