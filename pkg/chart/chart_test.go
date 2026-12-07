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

package chart

import (
	"slices"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestTheChartInstallsIntoVelaSystemOnly(t *testing.T) {
	_, err := render(nil, "default")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "install VelaUX into vela-system")
}

func TestAHubIsTheDefault(t *testing.T) {
	r := mustRender(t, nil)
	assert.NotNil(t, r.get("Deployment", "vela-system", "velaux-server"))
	assert.Nil(t, r.get("Role", "vela-system", "kubevela:ux:portal"))
	assert.Equal(t, "oamdev/velaux:v1.9.5", container(r, "velaux-server")["image"], "the chart's appVersion")
	assert.Equal(t, "velaux-server", at(r.get("Service", "vela-system", "velaux-server"), "metadata", "name"),
		"a Global Portal on this cluster reaches the hub at this Service's name")
}

func TestAPortalReadsOnlyTheSecretsInVelaSystemItNames(t *testing.T) {
	r := mustRender(t, map[string]any{"mode": "portal", "localHub": true, "initAdminSecret": "portal-admin"})
	rules := at(r.get("Role", "vela-system", "kubevela:ux:portal"), "rules").([]any)
	var secrets []any
	for _, rule := range rules {
		if at(rule, "resources", 0) == "secrets" {
			secrets = append(secrets, rule)
		}
	}
	assert.Equal(t, []any{
		map[string]any{"apiGroups": []any{""}, "resources": []any{"secrets"}, "verbs": []any{"get", "update"},
			"resourceNames": []any{"velaux-portal-dex-config", "velaux-portal-server-tls", "velaux-local-hub-join", "portal-admin"}},
	}, secrets, "no create: it could mint a token for any ServiceAccount in vela-system")
	assert.Nil(t, r.get("ClusterRoleBinding", "", "kubevela:ux:admin"), "a portal has no cluster-wide grant")
}

func TestTheDatastoreNamespaceOutlivesTheRelease(t *testing.T) {
	r := mustRender(t, nil)
	assert.Equal(t, "keep", at(r.get("Namespace", "", "kubevela"), "metadata", "annotations", "helm.sh/resource-policy"))

	r = mustRender(t, map[string]any{"createStoreNamespace": false})
	assert.Nil(t, r.get("Namespace", "", "kubevela"), "left to whoever made it, such as the velaux addon")
	assert.NotNil(t, r.get("Role", "kubevela", "kubevela:ux:store"))
}

func TestTheIngressServesTLSWhateverItsClass(t *testing.T) {
	r := mustRender(t, map[string]any{"domain": "ux.example.com", "secretName": "ux-tls"})
	ing := r.get("Ingress", "vela-system", "velaux-server")
	assert.Equal(t, "nginx", at(ing, "spec", "ingressClassName"))
	assert.Equal(t, []any{map[string]any{"hosts": []any{"ux.example.com"}, "secretName": "ux-tls"}}, at(ing, "spec", "tls"))
}

func TestAPEMBundleIsOneArgument(t *testing.T) {
	pem := "-----BEGIN CERTIFICATE-----\nMIIB: x\n-----END CERTIFICATE-----\n"
	r := mustRender(t, map[string]any{"portal": map[string]any{
		"url": "https://portal.example.com", "hubName": "eu-1", "hubURL": "https://eu-1.example.com",
		"joinTokenSecret": "portal-join", "hubCABundle": pem,
	}})
	assert.Contains(t, command(r, "velaux-server"), "--hub-ca-bundle="+pem)
}

func TestValuesForTheOtherModeAreRefused(t *testing.T) {
	for name, values := range map[string]map[string]any{
		"localHub on a hub":         {"localHub": true},
		"hubKeyRenewAt on a hub":    {"hubKeyRenewAt": 50},
		"joinLocalPortal on portal": {"mode": "portal", "joinLocalPortal": true},
		"portal on a portal":        {"mode": "portal", "portal": map[string]any{"url": "https://p"}},
		"both ways of joining":      {"joinLocalPortal": true, "portal": map[string]any{"url": "https://p", "hubName": "h", "hubURL": "https://h", "joinTokenSecret": "s"}},
		"a join missing its token":  {"portal": map[string]any{"url": "https://p", "hubName": "h", "hubURL": "https://h"}},
		"an unknown mode":           {"mode": "spoke"},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := render(values, "vela-system")
			assert.Error(t, err)
		})
	}
}

func TestValuesOfTheWrongTypeAreRefused(t *testing.T) {
	for name, values := range map[string]map[string]any{
		"a quoted boolean":              {"sso": "false"},
		"a fraction for a burst":        {"rateLimits": map[string]any{"callBurst": 1.5}},
		"an empty rate":                 {"rateLimits": map[string]any{"sourceSignIns": nil}},
		"a hub label that is no string": {"portal": map[string]any{"hubLabels": map[string]any{"tier": 1}}},
		"a numeric image tag":           {"image": map[string]any{"tag": 1.1}},
		"a renewal point out of range":  {"mode": "portal", "hubKeyRenewAt": 0},
		"a misspelt service type":       {"serviceType": "Nodeport"},
		"a node port out of range":      {"nodePort": 99999},
		"an empty local hub name":       {"localHubName": ""},
		"an unknown token integration":  {"tokenIntegrations": []any{map[string]any{"name": "x", "type": "foo", "issuer": "https://i", "audience": "a", "rules": []any{}}}},
		"a pull secret with no name":    {"imagePullSecrets": []any{map[string]any{"nm": "x"}}},
	} {
		t.Run(name, func(t *testing.T) {
			_, err := render(values, "vela-system")
			assert.Error(t, err)
		})
	}
}

func TestNumbersAreWrittenAsTheAddonWritesThem(t *testing.T) {
	cmd := command(mustRender(t, map[string]any{"rateLimits": map[string]any{"calls": float64(1000000), "signIns": 2.5, "sourceSignIns": 2.5e3}}), "velaux-server")
	assert.Contains(t, cmd, "--rate-limit-calls=1000000")
	assert.Contains(t, cmd, "--rate-limit-sign-ins=2.5")
	assert.Contains(t, cmd, "--rate-limit-source-sign-ins=2500")
}

func TestPullSecretsAreTakenByNameOrAsHelmWritesThem(t *testing.T) {
	r := mustRender(t, map[string]any{"imagePullSecrets": []any{"plain", map[string]any{"name": "regcred"}}})
	assert.Equal(t, []any{map[string]any{"name": "plain"}, map[string]any{"name": "regcred"}},
		at(r.get("Deployment", "vela-system", "velaux-server"), "spec", "template", "spec", "imagePullSecrets"))
}

func TestPlatformRolesHaveAConfigMapOfTheirOwn(t *testing.T) {
	r := mustRender(t, nil)
	assert.Equal(t, "{}\n", at(r.get("ConfigMap", "vela-system", "velaux-platform-roles"), "data", "platformRoles"),
		"always made, so dropping platformRoles empties it rather than deleting it")
	assert.Nil(t, r.get("ConfigMap", "vela-system", "velaux-rbac-cm"), "the UI's group mappings are the server's, never the chart's")
	assert.Contains(t, command(r, "velaux-server"), "--platform-roles-configmap=velaux-platform-roles")
}

func TestAPortalsDatastoreIsNeverVelaSystem(t *testing.T) {
	_, err := render(map[string]any{"mode": "portal", "database": "vela-system"}, "vela-system")
	assert.Error(t, err)
}

func TestAPortalCreatesNothingInVelaSystem(t *testing.T) {
	r := mustRender(t, map[string]any{"mode": "portal", "localHub": true, "serviceTLS": true})
	for _, rule := range at(r.get("Role", "vela-system", "kubevela:ux:portal"), "rules").([]any) {
		assert.NotContains(t, at(rule, "verbs"), "create", "%v", rule)
	}
	for _, name := range []string{"velaux-portal-dex-config", "velaux-portal-server-tls", "velaux-local-hub-join"} {
		sec := r.get("Secret", "vela-system", name)
		require.NotNil(t, sec, "the chart makes %s for the portal to fill", name)
		assert.Nil(t, sec["data"], "no data, so an upgrade never resets what the portal wrote")
		assert.Equal(t, "keep", at(sec, "metadata", "annotations", "helm.sh/resource-policy"))
	}
	assert.NotNil(t, r.get("ConfigMap", "vela-system", "velaux-portal-configuration"))
	assert.NotNil(t, r.get("Lease", "vela-system", "apiserver-lock-release-watches"))
}

func TestAPortalShipsNoLongLivedToken(t *testing.T) {
	r := mustRender(t, map[string]any{"mode": "portal"})
	assert.Nil(t, r.get("Secret", "vela-system", "kubevela-ux-portal-token"))
}

func TestThePodIsReadyOnceItServes(t *testing.T) {
	plain := mustRender(t, map[string]any{"serviceTLS": false})
	assert.Equal(t, float64(8000), at(container(plain, "velaux-server"), "readinessProbe", "tcpSocket", "port"))

	tls := mustRender(t, map[string]any{"serviceTLS": true})
	assert.Equal(t, float64(8000), at(container(tls, "velaux-server"), "readinessProbe", "tcpSocket", "port"), "a probe on the https port logs a handshake error at every check")
}

func TestAHubJoiningThePortalHereStartsBeforeThePortalIsInstalled(t *testing.T) {
	r := mustRender(t, map[string]any{"joinLocalPortal": true})

	assert.Nil(t, at(r.get("Deployment", "vela-system", "velaux-server"), "spec", "template", "spec", "volumes"),
		"a mounted Secret the portal has not made yet holds the pod in ContainerCreating")
	cmd := command(r, "velaux-server")
	assert.Contains(t, cmd, "--portal-join-token-secret=velaux-local-hub-join")
	assert.Contains(t, cmd, "--portal-ca-secret=velaux-portal-server-tls")

	var names []any
	for _, rule := range at(r.get("Role", "vela-system", "kubevela:ux:server"), "rules").([]any) {
		if n, ok := rule.(map[string]any)["resourceNames"].([]any); ok && slices.Contains(rule.(map[string]any)["verbs"].([]any), any("get")) {
			names = append(names, n...)
		}
	}
	assert.Subset(t, names, []any{"velaux-local-hub-join", "velaux-portal-server-tls"})
}
