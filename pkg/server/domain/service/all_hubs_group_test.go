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
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// listHub answers every list read with body.
func listHub(t *testing.T, body interface{}) string {
	t.Helper()
	b, err := json.Marshal(body)
	require.NoError(t, err)
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write(b) }))
	t.Cleanup(s.Close)
	return s.URL
}

// webservice is a component definition whose template is template.
func webservice(template string, extra map[string]interface{}) map[string]interface{} {
	d := map[string]interface{}{
		"name": "webservice", "description": "Runs a service",
		"component": map[string]interface{}{
			"workload":  map[string]interface{}{"type": "deployments.apps"},
			"schematic": map[string]interface{}{"cue": map[string]interface{}{"template": template}},
		},
	}
	for k, v := range extra {
		d[k] = v
	}
	return d
}

func TestDefinitionsAreGroupedByVersionWithNoSpec(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	same := map[string]interface{}{"definitions": []interface{}{webservice("output: {}", nil)}}
	// The same spec, its keys in another order, is the same version.
	reordered := map[string]interface{}{"definitions": []interface{}{map[string]interface{}{
		"description": "Runs a service", "name": "webservice",
		"component": map[string]interface{}{
			"schematic": map[string]interface{}{"cue": map[string]interface{}{"template": "output: {}"}},
			"workload":  map[string]interface{}{"type": "deployments.apps"},
		},
	}}}
	changed := map[string]interface{}{"definitions": []interface{}{
		webservice("output: {replicas: 2}", nil),
		map[string]interface{}{"name": "worker", "component": map[string]interface{}{}},
	}}
	addLabelledHub(t, hubSvc, "eu", listHub(t, same), nil)
	addLabelledHub(t, hubSvc, "us", listHub(t, reordered), nil)
	addLabelledHub(t, hubSvc, "ap", listHub(t, changed), nil)

	resp, err := svc.PageList(context.Background(), "fionnuala", "definitions", map[string]string{"type": "component"}, HubRead{}, HubPage{Limit: 10, Group: true})
	require.NoError(t, err)
	assert.Empty(t, resp.Items, "grouped, not item by item")
	require.Len(t, resp.Groups, 2)
	assert.Equal(t, 2, resp.Page.Total)

	ws := resp.Groups[0]
	assert.Equal(t, "webservice", ws.Name)
	assert.NotContains(t, string(ws.Item), "component", "no spec on the page")
	assert.Contains(t, string(ws.Item), "Runs a service")
	require.Len(t, ws.Versions, 2)
	assert.Equal(t, []string{"eu", "us"}, ws.Versions[0].Hubs, "the version most hubs hold first")
	assert.Empty(t, ws.Versions[0].Differs)
	assert.Equal(t, []string{"ap"}, ws.Versions[1].Hubs)
	assert.Equal(t, []string{"component.schematic.cue.template"}, ws.Versions[1].Differs)
	assert.Len(t, ws.Versions[0].ID, 7)
	assert.NotEqual(t, ws.Versions[0].ID, ws.Versions[1].ID)

	again, err := svc.PageList(context.Background(), "fionnuala", "definitions", map[string]string{"type": "component"}, HubRead{}, HubPage{Limit: 10, Group: true})
	require.NoError(t, err)
	assert.Equal(t, ws.Versions[1].ID, again.Groups[0].Versions[1].ID, "the same id on any page")

	got, err := svc.ListVersion(context.Background(), "fionnuala", "definitions", map[string]string{"type": "component"}, "webservice", ws.Versions[1].ID, HubRead{}, HubPage{})
	require.NoError(t, err)
	assert.Equal(t, []string{"ap"}, got.Hubs)
	assert.JSONEq(t, `{"component":{"workload":{"type":"deployments.apps"},"schematic":{"cue":{"template":"output: {replicas: 2}"}}}}`, string(got.Spec))

	_, err = svc.ListVersion(context.Background(), "fionnuala", "definitions", map[string]string{"type": "component"}, "webservice", "0000000", HubRead{}, HubPage{})
	assert.Error(t, err, "no hub holds it")
}

func TestGroupsPageByName(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	defs := map[string]interface{}{"definitions": []interface{}{
		webservice("a", nil), map[string]interface{}{"name": "worker", "component": map[string]interface{}{}},
	}}
	addLabelledHub(t, hubSvc, "eu", listHub(t, defs), nil)
	addLabelledHub(t, hubSvc, "us", listHub(t, defs), nil)
	resp, err := svc.PageList(context.Background(), "fionnuala", "definitions", nil, HubRead{}, HubPage{Limit: 1, Group: true})
	require.NoError(t, err)
	require.Len(t, resp.Groups, 1)
	assert.Equal(t, []string{"eu", "us"}, resp.Groups[0].Versions[0].Hubs)
	require.NotEmpty(t, resp.Page.Next)
	resp, err = svc.PageList(context.Background(), "fionnuala", "definitions", nil, HubRead{}, HubPage{Limit: 1, Group: true, Cursor: resp.Page.Next})
	require.NoError(t, err)
	require.Len(t, resp.Groups, 1)
	assert.Equal(t, "worker", resp.Groups[0].Name)
	assert.Empty(t, resp.Page.Next)
}

func TestAddonsAreGroupedByTheirVersion(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	addon := func(v string) map[string]interface{} {
		return map[string]interface{}{"enabledAddons": []interface{}{map[string]interface{}{"name": "fluxcd", "version": v, "phase": "enabled"}}}
	}
	addLabelledHub(t, hubSvc, "eu", listHub(t, addon("1.3.0")), nil)
	addLabelledHub(t, hubSvc, "us", listHub(t, addon("1.3.0")), nil)
	addLabelledHub(t, hubSvc, "ap", listHub(t, addon("1.4.1")), nil)
	resp, err := svc.PageList(context.Background(), "fionnuala", "addons", nil, HubRead{}, HubPage{Limit: 10, Group: true})
	require.NoError(t, err)
	require.Len(t, resp.Groups, 1)
	v := resp.Groups[0].Versions
	require.Len(t, v, 2)
	assert.Equal(t, apisv1.HubVersion{ID: "1.3.0", Hubs: []string{"eu", "us"}}, v[0])
	assert.Equal(t, apisv1.HubVersion{ID: "1.4.1", Hubs: []string{"ap"}, Differs: []string{"version"}}, v[1])
}
