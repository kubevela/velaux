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
	"fmt"
	"sort"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
	"helm.sh/helm/v3/pkg/chart/loader"
	"helm.sh/helm/v3/pkg/chartutil"
	"helm.sh/helm/v3/pkg/engine"
	"sigs.k8s.io/yaml"
)

const chartDir = "../../charts/velaux"

// rendered is a chart's objects keyed "Kind/namespace/name".
type rendered map[string]map[string]any

func (r rendered) get(kind, ns, name string) map[string]any {
	return r[kind+"/"+ns+"/"+name]
}

func (r rendered) keys() []string {
	var out []string
	for k := range r {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

// render renders the chart into ns with values, as helm template would.
func render(values map[string]any, ns string) (rendered, error) {
	chrt, err := loader.Load(chartDir)
	if err != nil {
		return nil, err
	}
	vals, err := chartutil.ToRenderValues(chrt, values, chartutil.ReleaseOptions{Name: "velaux", Namespace: ns, IsInstall: true}, chartutil.DefaultCapabilities)
	if err != nil {
		return nil, err
	}
	files, err := engine.Render(chrt, vals)
	if err != nil {
		return nil, err
	}
	out := rendered{}
	for name, body := range files {
		if !strings.HasSuffix(name, ".yaml") {
			continue
		}
		for _, doc := range strings.Split(body, "\n---") {
			obj := map[string]any{}
			if err := yaml.Unmarshal([]byte(doc), &obj); err != nil {
				return nil, fmt.Errorf("%s: %w", name, err)
			}
			if len(obj) == 0 {
				continue
			}
			meta, _ := obj["metadata"].(map[string]any)
			ns, _ := meta["namespace"].(string)
			out[fmt.Sprintf("%s/%s/%s", obj["kind"], ns, meta["name"])] = obj
		}
	}
	return out, nil
}

func mustRender(t *testing.T, values map[string]any) rendered {
	t.Helper()
	r, err := render(values, "vela-system")
	require.NoError(t, err)
	return r
}

// at walks obj by keys and list indexes.
func at(obj any, path ...any) any {
	for _, p := range path {
		switch k := p.(type) {
		case string:
			m, _ := obj.(map[string]any)
			obj = m[k]
		case int:
			l, _ := obj.([]any)
			if k >= len(l) {
				return nil
			}
			obj = l[k]
		}
	}
	return obj
}

func container(r rendered, name string) map[string]any {
	c, _ := at(r.get("Deployment", "vela-system", name), "spec", "template", "spec", "containers", 0).(map[string]any)
	return c
}

func command(r rendered, name string) []string {
	var out []string
	for _, a := range at(container(r, name), "command").([]any) {
		out = append(out, a.(string))
	}
	return out
}
