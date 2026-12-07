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
	"encoding/base64"
	"encoding/json"
	"sort"
	"strings"
	"time"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// hubPageWait is how long a page waits on hubs that have not answered
// recently before answering without them.
const hubPageWait = 3 * time.Second

// maxHubPage is the most items one page holds.
const maxHubPage = 500

// HubPage asks for one page of a read across hubs, filtered on the portal.
type HubPage struct {
	// Limit is the most items on the page, at most maxHubPage.
	Limit int
	// Cursor is the Next of the page before; empty is the first page.
	Cursor string
	// Query matches a name, alias or description, in any case.
	Query string
	// HubLabels reads only hubs carrying every one (key=value).
	HubLabels []string
	// Labels keeps applications carrying every one (key=value).
	Labels []string
	// Health keeps applications in that health; empty is all of them.
	Health string
	// Wait is how long to wait on hubs not answered yet; zero is hubPageWait.
	Wait time.Duration
	// ByName orders a list by name and then hub, for a page showing each name
	// once with the hubs holding it: Limit and Total count names, and a page
	// always ends on a whole name.
	ByName bool
	// Group is ByName with each name once, its hubs' copies told apart by
	// version, for a list that has versions.
	Group bool
}

// pageKey is where an item sorts in a read across hubs: by hub, then name;
// or with ByName, by name, then hub.
type pageKey struct {
	Hub    string `json:"h"`
	Name   string `json:"n"`
	ByName bool   `json:"b,omitempty"`
}

func (k pageKey) after(o pageKey) bool {
	first, second, ofirst, osecond := k.Hub, k.Name, o.Hub, o.Name
	if k.ByName {
		first, second, ofirst, osecond = k.Name, k.Hub, o.Name, o.Hub
	}
	if first != ofirst {
		return first > ofirst
	}
	return second > osecond
}

func (k pageKey) cursor() string {
	b, _ := json.Marshal(k)
	return base64.RawURLEncoding.EncodeToString(b)
}

func parseCursor(c string) (*pageKey, error) {
	if c == "" {
		return nil, nil
	}
	b, err := base64.RawURLEncoding.DecodeString(c)
	if err != nil {
		return nil, bcode.ErrAllHubsPage
	}
	var k pageKey
	if json.Unmarshal(b, &k) != nil || k.Hub == "" {
		return nil, bcode.ErrAllHubsPage
	}
	return &k, nil
}

func (p HubPage) limit() int {
	if p.Limit <= 0 || p.Limit > maxHubPage {
		return maxHubPage
	}
	return p.Limit
}

// query is the page's query, trimmed and in lower case, as searched texts are kept.
func (p HubPage) query() string {
	return strings.ToLower(strings.TrimSpace(p.Query))
}

// hasAll is whether have holds every one of want.
func hasAll(have, want []string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			if h == w {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// pagedHubs is the hubs a page reads for user: read's, carrying the page's hub labels.
func (f *allHubsServiceImpl) pagedHubs(ctx context.Context, read HubRead, page HubPage, user string) ([]apisv1.HubBase, error) {
	all, err := f.hubsFor(ctx, read, user)
	if err != nil {
		return nil, err
	}
	hubs := all[:0:0]
	for _, h := range all {
		if carries(h.Labels, page.HubLabels) {
			hubs = append(hubs, h)
		}
	}
	sort.Slice(hubs, func(i, j int) bool { return hubs[i].Name < hubs[j].Name })
	return hubs, nil
}

// gather reads each of n hubs, waiting at most wait for those not answered
// yet. Hubs still being read then go on in the background, so their answers
// are cached for the next page; answered reports which were in time.
func gather[T any](ctx context.Context, n int, wait time.Duration, read func(ctx context.Context, i int) T) (got []T, answered []bool) {
	if wait <= 0 {
		wait = hubPageWait
	}
	type result struct {
		i int
		v T
	}
	results := make(chan result, n)
	bg := context.WithoutCancel(ctx)
	go eachHub(n, func(i int) { results <- result{i, read(bg, i)} })
	got, answered = make([]T, n), make([]bool, n)
	timer := time.NewTimer(wait)
	defer timer.Stop()
	for left := n; left > 0; left-- {
		select {
		case r := <-results:
			got[r.i], answered[r.i] = r.v, true
		case <-timer.C:
			return got, answered
		case <-ctx.Done():
			return got, answered
		}
	}
	return got, answered
}

// pending is the part of a hub not answered in time.
func pending(hub apisv1.HubBase) apisv1.HubPart {
	part := hubPart(hub)
	part.Pending = true
	return part
}

type hubApps struct {
	part  apisv1.HubPart
	apps  []apisv1.HubApplication
	found []appFound
}

// PageApplications is one page of every hub's applications matching page,
// by hub and then name, with counts of all that match.
func (f *allHubsServiceImpl) PageApplications(ctx context.Context, user string, read HubRead, page HubPage) (*apisv1.AllHubsApplicationsResponse, error) {
	after, err := parseCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	hubs, err := f.pagedHubs(ctx, read, page, user)
	if err != nil {
		return nil, err
	}
	got, answered := gather(ctx, len(hubs), page.Wait, func(ctx context.Context, i int) hubApps {
		part, apps, found := f.hubApplications(ctx, hubs[i], user, read.Fresh)
		return hubApps{part, apps, found}
	})
	resp := &apisv1.AllHubsApplicationsResponse{Hubs: make([]apisv1.HubPart, len(hubs)), Applications: []apisv1.HubApplication{}}
	info := &apisv1.HubPageInfo{Health: map[string]int{}}
	labels := map[string]bool{}
	var matched []apisv1.HubApplication
	q := page.query()
	for i, h := range hubs {
		if !answered[i] {
			resp.Hubs[i] = pending(h)
			continue
		}
		resp.Hubs[i] = got[i].part
		for j, a := range got[i].apps {
			found := got[i].found[j]
			if a.Application == nil || (q != "" && !strings.Contains(found.text, q)) {
				continue
			}
			for _, l := range found.labels {
				labels[l] = true
			}
			if !hasAll(found.labels, page.Labels) {
				continue
			}
			health := found.health
			info.Health["all"]++
			info.Health[health]++
			if page.Health == "" || page.Health == "all" || page.Health == health {
				matched = append(matched, a)
			}
		}
	}
	for l := range labels {
		info.Labels = append(info.Labels, l)
	}
	sort.Strings(info.Labels)
	sort.Slice(matched, func(i, j int) bool {
		return pageKey{Hub: matched[j].Hub, Name: matched[j].Application.Name}.after(pageKey{Hub: matched[i].Hub, Name: matched[i].Application.Name})
	})
	info.Total = len(matched)
	start := 0
	if after != nil {
		start = sort.Search(len(matched), func(i int) bool {
			return pageKey{Hub: matched[i].Hub, Name: matched[i].Application.Name}.after(*after)
		})
	}
	end := min(start+page.limit(), len(matched))
	resp.Applications = append(resp.Applications, matched[start:end]...)
	if end < len(matched) {
		last := matched[end-1]
		info.Next = pageKey{Hub: last.Hub, Name: last.Application.Name}.cursor()
	}
	resp.Page = info
	return resp, nil
}

// internalLabel is a label VelaUX keeps on an application for itself.
func internalLabel(key string) bool {
	return key == "app.oam.dev/source-of-truth" || strings.HasPrefix(key, "ux.oam.dev/")
}

type hubItems struct {
	part apisv1.HubPart
	hubListDerived
}

// itemText is what a page's query and order read from a listed item;
// search is its name, alias and description in lower case.
type itemText struct {
	Name        string `json:"name"`
	Alias       string `json:"alias"`
	Description string `json:"description"`
	search      string
}

// PageList is one page of a list read from every hub, matching page, by
// hub and then name.
func (f *allHubsServiceImpl) PageList(ctx context.Context, user, resource string, params map[string]string, read HubRead, page HubPage) (*apisv1.AllHubsListResponse, error) {
	list, ok := allHubsLists[resource]
	if !ok {
		return nil, bcode.ErrAllHubsListUnknown
	}
	path, err := list.pathWith(params)
	if err != nil {
		return nil, err
	}
	if page.Group {
		if list.versionBy == nil {
			return nil, bcode.ErrAllHubsPage
		}
		page.ByName = true
	}
	after, err := parseCursor(page.Cursor)
	if err != nil {
		return nil, err
	}
	hubs, err := f.pagedHubs(ctx, read, page, user)
	if err != nil {
		return nil, err
	}
	got, answered := gather(ctx, len(hubs), page.Wait, func(ctx context.Context, i int) hubItems {
		part, d := f.hubListAll(ctx, hubs[i], user, path, list, read.Fresh)
		return hubItems{part, d}
	})
	resp := &apisv1.AllHubsListResponse{Hubs: make([]apisv1.HubPart, len(hubs)), Items: []apisv1.HubItem{}}
	type keyed struct {
		key  pageKey
		item apisv1.HubItem
		v    *itemVersion
	}
	var matched []keyed
	q := page.query()
	for i, h := range hubs {
		if !answered[i] {
			resp.Hubs[i] = pending(h)
			continue
		}
		resp.Hubs[i] = got[i].part
		for j, item := range got[i].items {
			t := got[i].texts[j]
			if q == "" || strings.Contains(t.search, q) {
				k := keyed{key: pageKey{Hub: item.Hub, Name: t.Name, ByName: page.ByName}, item: item}
				if page.Group {
					k.v = &got[i].versions[j]
				}
				matched = append(matched, k)
			}
		}
	}
	if after != nil && after.ByName != page.ByName {
		return nil, bcode.ErrAllHubsPage
	}
	sort.SliceStable(matched, func(i, j int) bool { return matched[j].key.after(matched[i].key) })
	info := &apisv1.HubPageInfo{Total: len(matched)}
	start := 0
	if after != nil {
		start = sort.Search(len(matched), func(i int) bool { return matched[i].key.after(*after) })
	}
	end := min(start+page.limit(), len(matched))
	if page.ByName {
		info.Total = 0
		for i := range matched {
			if i == 0 || matched[i].key.Name != matched[i-1].key.Name {
				info.Total++
			}
		}
		end = start
		for names := 0; end < len(matched); end++ {
			if end == start || matched[end].key.Name != matched[end-1].key.Name {
				if names == page.limit() {
					break
				}
				names++
			}
		}
	}
	if page.Group {
		for i := start; i < end; {
			var held []heldBy
			j := i
			for ; j < end && matched[j].key.Name == matched[i].key.Name; j++ {
				held = append(held, heldBy{hub: matched[j].key.Hub, v: matched[j].v})
			}
			resp.Groups = append(resp.Groups, f.group(matched[i].key.Name, held))
			i = j
		}
	} else {
		for _, m := range matched[start:end] {
			resp.Items = append(resp.Items, m.item)
		}
	}
	if end < len(matched) {
		info.Next = matched[end-1].key.cursor()
	}
	resp.Page = info
	return resp, nil
}
