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
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"

	"github.com/kubevela/pkg/cue/cuex"
	"github.com/oam-dev/kubevela/pkg/definition/cuetest"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"sigs.k8s.io/yaml"
)

// addonsDirEnv names the catalog's addons/ directory, holding velaux and
// velaux-portal. The parity test is skipped without it.
const addonsDirEnv = "VELAUX_ADDONS_DIR"

var joinValues = map[string]any{
	"url": "https://portal.example.com", "hubName": "eu-1", "hubURL": "https://eu-1.example.com", "hubAlias": "EU 1",
	"hubLabels": map[string]any{"env": "prod", "region": "eu"}, "keyAllowedFrom": []any{"203.0.113.0/24"},
	"joinTokenSecret": "portal-join", "hubCABundle": "-----BEGIN CERTIFICATE-----\nMIIB\n-----END CERTIFICATE-----\n",
	"portalCASecret": "portal-ca",
}

var sharedValues = map[string]any{
	"dbType":               "mongodb",
	"dbURL":                "mongodb://db.example.com:27017",
	"database":             "velaux",
	"trustedProxies":       []any{"10.0.0.0/8"},
	"serviceKeyLifetime":   "720h",
	"enableRollouts":       true,
	"rateLimits":           map[string]any{"calls": 0.5, "callBurst": 40, "signIns": 1, "signInBurst": 5, "sourceSignIns": 2, "sourceSignInBurst": 10},
	"sso":                  true,
	"disablePasswordLogin": false,
	"publicURL":            "https://ux.example.com",
	"initAdminSecret":      "first-admin",
	"platformRoles":        map[string]any{"platform-team": []any{"admin"}, "auditors": []any{"viewer"}},
	"repo":                 "registry.example.com",
	"imagePullSecrets":     []any{"mirror-pull"},
	"serviceType":          "NodePort",
	"replicas":             3,
	"serviceAccountName":   "ux-sa",
}

var tokenIntegrations = []any{map[string]any{
	"name": "ci", "type": "github", "issuer": "https://token.actions.githubusercontent.com", "audience": "velaux",
	"rules": []any{map[string]any{
		"claims":      []any{map[string]any{"claim": "repository", "value": "acme/platform"}, map[string]any{"claim": "ref", "op": "prefix", "value": "refs/heads/"}},
		"account":     "hub-joiner",
		"permissions": []any{"hubs-join"},
	}},
}}

// parityCases are the values both the chart and the addon are given; mode
// picks the addon.
var parityCases = map[string]map[string]any{
	"hub defaults":                   {},
	"hub serving https":              {"serviceTLS": true},
	"hub joining a portal":           {"portal": joinValues, "portalAllowedConnectors": []any{"okta"}, "portalRequiredGroups": []any{"eu"}},
	"hub beside a portal":            {"joinLocalPortal": true, "localHubName": "this-cluster"},
	"hub without impersonate":        {"enableImpersonation": false},
	"hub shared values":              sharedValues,
	"hub on another namespace":       {"database": "ux-records", "nodePort": 31000, "serviceType": "NodePort"},
	"portal defaults":                {"mode": "portal"},
	"portal serving https":           {"mode": "portal", "serviceTLS": true},
	"portal with a local hub":        {"mode": "portal", "localHub": true, "localHubName": "this-cluster", "initAdminSecret": "portal-admin"},
	"portal tuning":                  {"mode": "portal", "hubKeyRenewAt": 50, "allHubsCacheSize": 128},
	"portal shared values":           merge(sharedValues, map[string]any{"mode": "portal"}),
	"hub with token integrations":    {"tokenIntegrations": tokenIntegrations},
	"portal with token integrations": {"mode": "portal", "tokenIntegrations": tokenIntegrations},
	"hub with its own Dex":           {"dexServer": "http://sso-dex.identity:5556", "dexConfigSecret": "sso-dex"},
	"portal with its own Dex":        {"mode": "portal", "dexServer": "http://sso-dex.identity:5556", "dexConfigSecret": "sso-dex"},
}

func merge(a, b map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range a {
		out[k] = v
	}
	for k, v := range b {
		out[k] = v
	}
	return out
}

// TestTheChartInstallsWhatTheAddonsDo renders each case through the chart and
// through the addon, and compares every object the addon installs as is, and
// the server it describes as a webservice. The Ingress is left out: the
// chart's serves TLS with any class.
func TestTheChartInstallsWhatTheAddonsDo(t *testing.T) {
	dir := os.Getenv(addonsDirEnv)
	if dir == "" {
		t.Skipf("%s is not set to the catalog's addons/ directory", addonsDirEnv)
	}
	cuex.EnableExternalPackageForDefaultCompiler = false
	for name, values := range parityCases {
		t.Run(name, func(t *testing.T) {
			addonName, parameter := "velaux", map[string]any{}
			for k, v := range values {
				if k == "mode" {
					if v == "portal" {
						addonName = "velaux-portal"
					}
					continue
				}
				parameter[k] = v
			}
			addon, err := cuetest.RenderAddon(filepath.Join(dir, addonName), parameter)
			require.NoError(t, err)
			chart := mustRender(t, values)

			server := addonName + "-server"
			want, wantServer := addonObjects(t, addon, server)
			got := rendered{}
			for k, obj := range chart {
				switch obj["kind"] {
				case "Deployment", "Service", "Ingress":
				default:
					got[k] = comparable(obj)
				}
			}
			assert.Equal(t, want.keys(), got.keys(), "the same objects")
			for _, k := range want.keys() {
				assert.Equal(t, want[k], got[k], k)
			}
			assert.Equal(t, wantServer, chartServer(chart, server), "the same server")
		})
	}
}

// addonObjects is what the addon installs, k8s-objects as they are applied,
// and its webservice in the shape chartServer gives the chart's.
func addonObjects(t *testing.T, addon *cuetest.RenderedAddon, server string) (rendered, map[string]any) {
	objs := rendered{}
	var srv map[string]any
	for name, comp := range addon.Components {
		switch comp["type"] {
		case "k8s-objects":
			for _, o := range at(comp, "properties", "objects").([]any) {
				obj := comparable(o.(map[string]any))
				meta := obj["metadata"].(map[string]any)
				ns, _ := meta["namespace"].(string)
				objs[fmt.Sprintf("%s/%s/%s", obj["kind"], ns, meta["name"])] = obj
			}
		case "webservice":
			require.Equal(t, server, name)
			srv = webservice(t, comp)
		default:
			t.Fatalf("component %s of type %v has no counterpart in the chart", name, comp["type"])
		}
	}
	return objs, srv
}

func webservice(t *testing.T, comp map[string]any) map[string]any {
	p := comp["properties"].(map[string]any)
	srv := map[string]any{"command": p["cmd"], "image": p["image"], "serviceType": p["exposeType"]}
	if v, ok := p["imagePullSecrets"]; ok {
		srv["imagePullSecrets"] = v
	}
	if v, ok := p["env"]; ok {
		srv["env"] = v
	}
	var ports []any
	for _, port := range p["ports"].([]any) {
		pm := port.(map[string]any)
		entry := map[string]any{"port": pm["port"]}
		if np, ok := pm["nodePort"]; ok {
			entry["nodePort"] = np
		}
		ports = append(ports, entry)
	}
	srv["ports"] = ports
	if mounts, ok := at(p, "volumeMounts", "secret").([]any); ok {
		var out []any
		for _, m := range mounts {
			mm := m.(map[string]any)
			entry := map[string]any{"name": mm["name"], "mountPath": mm["mountPath"], "secretName": mm["secretName"]}
			if items, ok := mm["items"]; ok {
				entry["items"] = items
			}
			out = append(out, entry)
		}
		srv["secretMounts"] = out
	}
	for _, tr := range comp["traits"].([]any) {
		switch at(tr, "type") {
		case "service-account":
			srv["serviceAccountName"] = at(tr, "properties", "name")
		case "scaler":
			srv["replicas"] = at(tr, "properties", "replicas")
		}
	}
	return normalise(t, srv)
}

// chartServer reads the chart's Deployment and Service into webservice's terms.
func chartServer(r rendered, name string) map[string]any {
	dep := r.get("Deployment", "vela-system", name)
	svc := r.get("Service", "vela-system", name)
	pod := at(dep, "spec", "template", "spec").(map[string]any)
	c := container(r, name)
	srv := map[string]any{
		"command": c["command"], "image": c["image"], "serviceType": at(svc, "spec", "type"),
		"serviceAccountName": pod["serviceAccountName"], "replicas": at(dep, "spec", "replicas"),
	}
	if ips, ok := pod["imagePullSecrets"].([]any); ok {
		var names []any
		for _, s := range ips {
			names = append(names, at(s, "name"))
		}
		srv["imagePullSecrets"] = names
	}
	if env, ok := c["env"]; ok {
		srv["env"] = env
	}
	var ports []any
	for _, port := range at(svc, "spec", "ports").([]any) {
		pm := port.(map[string]any)
		entry := map[string]any{"port": pm["port"]}
		if np, ok := pm["nodePort"]; ok {
			entry["nodePort"] = np
		}
		ports = append(ports, entry)
	}
	srv["ports"] = ports
	if mounts, ok := c["volumeMounts"].([]any); ok {
		volumes := map[any]any{}
		for _, v := range pod["volumes"].([]any) {
			volumes[at(v, "name")] = at(v, "secret")
		}
		var out []any
		for _, m := range mounts {
			sec := volumes[at(m, "name")].(map[string]any)
			entry := map[string]any{"name": at(m, "name"), "mountPath": at(m, "mountPath"), "secretName": sec["secretName"]}
			if items, ok := sec["items"]; ok {
				entry["items"] = items
			}
			out = append(out, entry)
		}
		srv["secretMounts"] = out
	}
	return normaliseOrPanic(srv)
}

// comparable drops what only Helm adds: its labels, and the annotation that
// keeps the datastore namespace. platformRoles and integrations are compared as YAML, which
// CUE and Helm indent differently.
func comparable(obj map[string]any) map[string]any {
	out := normaliseOrPanic(obj)
	meta := out["metadata"].(map[string]any)
	delete(meta, "labels")
	if ann, ok := meta["annotations"].(map[string]any); ok {
		delete(ann, "helm.sh/resource-policy")
		if len(ann) == 0 {
			delete(meta, "annotations")
		}
	}
	if ins, ok := at(out, "data", "integrations").(string); ok {
		var parsed any
		if err := yaml.Unmarshal([]byte(ins), &parsed); err != nil {
			panic(err)
		}
		out["data"].(map[string]any)["integrations"] = parsed
	}
	if roles, ok := at(out, "data", "platformRoles").(string); ok {
		var parsed any
		if err := yaml.Unmarshal([]byte(roles), &parsed); err != nil {
			panic(err)
		}
		out["data"].(map[string]any)["platformRoles"] = parsed
	}
	return out
}

// normalise round-trips v through JSON, so numbers and maps compare alike
// whichever renderer made them.
func normalise(t *testing.T, v map[string]any) map[string]any {
	out, err := roundTrip(v)
	require.NoError(t, err)
	return out
}

func normaliseOrPanic(v map[string]any) map[string]any {
	out, err := roundTrip(v)
	if err != nil {
		panic(err)
	}
	return out
}

func roundTrip(v map[string]any) (map[string]any, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	out := map[string]any{}
	return out, json.Unmarshal(b, &out)
}
