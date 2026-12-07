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
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"sort"
	"sync"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// versionBy is how a list tells one hub's copy of a name from another's:
// by the fields in spec, compared whole, or by the version the field named
// gives.
type versionBy struct {
	spec  []string
	named string
}

// itemVersion is one hub's copy of an item as a page grouped by name sees
// it: the version it is, what that version holds in canonical form, and the
// item with that left out.
type itemVersion struct {
	// id is shown and asked for; key tells versions apart.
	id, key string
	spec    json.RawMessage
	summary json.RawMessage
}

func (b *versionBy) of(item json.RawMessage) itemVersion {
	var fields map[string]json.RawMessage
	if err := json.Unmarshal(item, &fields); err != nil {
		return itemVersion{summary: item}
	}
	if b.named != "" {
		var v string
		_ = json.Unmarshal(fields[b.named], &v)
		spec, _ := json.Marshal(map[string]string{b.named: v})
		return itemVersion{id: v, key: v, spec: spec, summary: item}
	}
	spec := map[string]json.RawMessage{}
	for _, f := range b.spec {
		if v, ok := fields[f]; ok {
			spec[f] = v
			delete(fields, f)
		}
	}
	raw, _ := json.Marshal(spec)
	c := canonicalJSON(raw)
	sum := sha256.Sum256(c)
	key := hex.EncodeToString(sum[:])
	summary, _ := json.Marshal(fields)
	return itemVersion{id: key[:7], key: key, spec: c, summary: summary}
}

// canonicalJSON is raw with object keys sorted and no spacing, so the same
// value is always the same bytes; numbers stay as written.
func canonicalJSON(raw json.RawMessage) json.RawMessage {
	v, err := decodeJSON(raw)
	if err != nil {
		return raw
	}
	out, err := json.Marshal(v)
	if err != nil {
		return raw
	}
	return out
}

func decodeJSON(raw json.RawMessage) (interface{}, error) {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v interface{}
	err := dec.Decode(&v)
	return v, err
}

// differingPaths is the dotted paths where a and b differ, sorted; an object
// is compared field by field, anything else whole.
func differingPaths(a, b interface{}, prefix string) []string {
	ao, aok := a.(map[string]interface{})
	bo, bok := b.(map[string]interface{})
	if !aok || !bok {
		x, _ := json.Marshal(a)
		y, _ := json.Marshal(b)
		if bytes.Equal(x, y) {
			return nil
		}
		return []string{prefix}
	}
	keys := map[string]bool{}
	for k := range ao {
		keys[k] = true
	}
	for k := range bo {
		keys[k] = true
	}
	sorted := make([]string, 0, len(keys))
	for k := range keys {
		sorted = append(sorted, k)
	}
	sort.Strings(sorted)
	var out []string
	for _, k := range sorted {
		p := k
		if prefix != "" {
			p = prefix + "." + k
		}
		out = append(out, differingPaths(ao[k], bo[k], p)...)
	}
	return out
}

// maxDiffs bounds the pairs of versions diffMemo keeps.
const maxDiffs = 10000

// diffMemo keeps where two versions differ. A version's key is what it
// holds, so what is kept never goes stale; past maxDiffs it starts again.
type diffMemo struct {
	mu sync.Mutex
	m  map[[2]string][]string
}

func (d *diffMemo) between(a, b itemVersion) []string {
	pair := [2]string{a.key, b.key}
	d.mu.Lock()
	got, ok := d.m[pair]
	d.mu.Unlock()
	if ok {
		return got
	}
	av, _ := decodeJSON(a.spec)
	bv, _ := decodeJSON(b.spec)
	got = differingPaths(av, bv, "")
	d.mu.Lock()
	if d.m == nil || len(d.m) >= maxDiffs {
		d.m = map[[2]string][]string{}
	}
	d.m[pair] = got
	d.mu.Unlock()
	return got
}

// heldBy is one hub's copy of a name.
type heldBy struct {
	hub string
	v   *itemVersion
}

// group is a name's copies as one entry: each version with the hubs holding
// it, the version most hubs hold first, then by id; each later one with where
// it differs from the first.
func (f *allHubsServiceImpl) group(name string, held []heldBy) apisv1.HubGroup {
	type version struct {
		v    *itemVersion
		hubs []string
	}
	var versions []*version
	byKey := map[string]*version{}
	for _, h := range held {
		v, ok := byKey[h.v.key]
		if !ok {
			v = &version{v: h.v}
			byKey[h.v.key] = v
			versions = append(versions, v)
		}
		v.hubs = append(v.hubs, h.hub)
	}
	sort.SliceStable(versions, func(i, j int) bool {
		if len(versions[i].hubs) != len(versions[j].hubs) {
			return len(versions[i].hubs) > len(versions[j].hubs)
		}
		return versions[i].v.id < versions[j].v.id
	})
	g := apisv1.HubGroup{Name: name, Item: versions[0].v.summary, Versions: make([]apisv1.HubVersion, len(versions))}
	for i, v := range versions {
		g.Versions[i] = apisv1.HubVersion{ID: v.v.id, Hubs: v.hubs}
		if i > 0 {
			g.Versions[i].Differs = f.diffs.between(*versions[0].v, *v.v)
		}
	}
	return g
}

// ListVersion is one version of a name in a grouped list: what it holds and
// the hubs, of those answering in time, that hold it.
func (f *allHubsServiceImpl) ListVersion(ctx context.Context, user, resource string, params map[string]string, name, id string, read HubRead, page HubPage) (*apisv1.HubVersionSpec, error) {
	list, ok := allHubsLists[resource]
	if !ok || list.versionBy == nil {
		return nil, bcode.ErrAllHubsListUnknown
	}
	path, err := list.pathWith(params)
	if err != nil {
		return nil, err
	}
	hubs, err := f.pagedHubs(ctx, read, page, user)
	if err != nil {
		return nil, err
	}
	got, answered := gather(ctx, len(hubs), page.Wait, func(ctx context.Context, i int) hubListDerived {
		_, d := f.hubListAll(ctx, hubs[i], user, path, list, read.Fresh)
		return d
	})
	var out *apisv1.HubVersionSpec
	for i, h := range hubs {
		if !answered[i] {
			continue
		}
		for j, t := range got[i].texts {
			v := got[i].versions[j]
			if t.Name != name || v.id != id {
				continue
			}
			if out == nil {
				out = &apisv1.HubVersionSpec{ID: id, Spec: v.spec}
			}
			out.Hubs = append(out.Hubs, h.Name)
		}
	}
	if out == nil {
		return nil, bcode.ErrAllHubsVersionNotFound
	}
	sort.Strings(out.Hubs)
	return out, nil
}
