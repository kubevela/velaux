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
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// hubReadTimeout bounds one hub's part of a read across hubs, so a slow hub holds up no other.
const hubReadTimeout = 15 * time.Second

// maxHubReads is how many hubs a read across hubs calls at once.
const maxHubReads = 25

const (
	// hubReadFreshFor is how long a hub's answer to a user is reused as it is.
	hubReadFreshFor = 30 * time.Second
	// hubReadStaleFor is how long an answer is still served, at once, while
	// the hub is read again in the background. Nothing older is ever shown.
	hubReadStaleFor = time.Minute
	// hubReadRefreshAfter is when an answer in use is read again in the
	// background, so a page asking for it rarely waits on a hub.
	hubReadRefreshAfter = 30 * time.Second
	// hubReadKeepWarmFor is how long after a user last asked for an answer it
	// is kept fresh in the background.
	hubReadKeepWarmFor = 10 * time.Minute
	// hubReadOnScreenFor is how recently an answer was asked for to count as
	// on screen: an open page asks again every 30 seconds. These refresh first.
	hubReadOnScreenFor = 45 * time.Second
	// hubReadFailedFor is how long a failed read is reused, so a broken hub
	// holds up no page.
	hubReadFailedFor = 30 * time.Second
	// hubFreshEvery is how soon after reading a hub for a user a fresh read
	// reads it again; sooner, the answer just read is served, so refreshing
	// over and over costs the hubs nothing.
	hubFreshEvery = 10 * time.Second
)

// reason is an error as a person reads it: a business code's message alone.
func reason(err error) string {
	var b *bcode.Bcode
	if errors.As(err, &b) {
		return b.Message
	}
	return err.Error()
}

// errNoPermission is a hub refusing the signed-in user, whose own roles there
// decide; a refusal giving a reason of its own carries that instead.
var errNoPermission = errors.New("your roles on this hub do not allow it")

// HubRead narrows a read across hubs.
type HubRead struct {
	// Hub reads only this hub, when set.
	Hub string
	// Fresh reads every hub again rather than reuse an earlier answer.
	Fresh bool
}

// AllHubsService reads across every hub a portal serves, as the signed-in user.
type AllHubsService interface {
	// PageApplications is one page of every hub's applications, filtered and
	// counted on the portal, without waiting long on a hub not answered yet.
	PageApplications(ctx context.Context, user string, read HubRead, page HubPage) (*apisv1.AllHubsApplicationsResponse, error)
	// PageList is one page of one of allHubsLists from every hub.
	PageList(ctx context.Context, user, resource string, params map[string]string, read HubRead, page HubPage) (*apisv1.AllHubsListResponse, error)
	// List reads one of allHubsLists from every hub; params fill its query.
	List(ctx context.Context, user, resource string, params map[string]string, read HubRead) (*apisv1.AllHubsListResponse, error)
	// ListVersion is one version of a name in a list grouped by name: what it holds and the hubs holding it.
	ListVersion(ctx context.Context, user, resource string, params map[string]string, name, id string, read HubRead, page HubPage) (*apisv1.HubVersionSpec, error)
	// StreamList is List, handing each hub's part to emit as that hub answers.
	StreamList(ctx context.Context, user, resource string, params map[string]string, read HubRead, emit func(*apisv1.AllHubsListResponse)) error
	AllHubsApplications(ctx context.Context, user string, read HubRead) (*apisv1.AllHubsApplicationsResponse, error)
	// RunRefresh keeps the answers users are asking for fresh, reading a few
	// hubs again every interval, until ctx ends.
	RunRefresh(ctx context.Context, interval time.Duration)
	// StreamApplications is AllHubsApplications, handing each hub's part to emit as that hub answers.
	StreamApplications(ctx context.Context, user string, read HubRead, emit func(*apisv1.AllHubsApplicationsResponse)) error
}

type allHubsServiceImpl struct {
	diffs      diffMemo
	HubService HubService `inject:""`
	cache      *hubReadCache
}

// NewAllHubsService reads across a portal's hubs, keeping up to cacheBytes of
// their answers; 0 keeps DefaultHubCacheBytes.
func NewAllHubsService(cacheBytes int64) AllHubsService {
	cache := newHubReadCache()
	if cacheBytes > 0 {
		cache.maxBytes = cacheBytes
	}
	return &allHubsServiceImpl{cache: cache}
}

// hubsFor is the hubs a read covers for user: every hub they may enter, or
// the one it names.
func (f *allHubsServiceImpl) hubsFor(ctx context.Context, read HubRead, user string) ([]apisv1.HubBase, error) {
	if read.Hub != "" {
		if err := f.HubService.ClosedTo(ctx, read.Hub, user); err != nil {
			return nil, err
		}
		hub, err := f.HubService.GetHub(ctx, read.Hub)
		if err != nil {
			return nil, err
		}
		return []apisv1.HubBase{*hub}, nil
	}
	hubs, err := f.HubService.ListHubs(ctx)
	if err != nil {
		return nil, err
	}
	if err := f.HubService.MarkClosed(ctx, user, hubs.Hubs); err != nil {
		return nil, err
	}
	open := hubs.Hubs[:0]
	for _, h := range hubs.Hubs {
		if !h.Closed {
			open = append(open, h)
		}
	}
	return open, nil
}

// eachHub calls read for each of n hubs, at most maxHubReads at once.
func eachHub(n int, read func(i int)) {
	slots := make(chan struct{}, maxHubReads)
	var wg sync.WaitGroup
	for i := range n {
		wg.Add(1)
		slots <- struct{}{}
		go func() {
			defer func() { <-slots; wg.Done() }()
			read(i)
		}()
	}
	wg.Wait()
}

// cacheKey is where the answer from hub at path is kept for the call on ctx:
// by user, for a key by the sets and rules it is held to, and for a CI job by
// its token.
func (f *allHubsServiceImpl) cacheKey(ctx context.Context, hub, path, user string) string {
	held := ""
	if limit := KeyLimitFrom(ctx); limit != nil {
		rules, _ := json.Marshal(limit.Rules)
		held = strings.Join(limit.Sets, "\x01") + "\x01" + string(rules)
	}
	job := ""
	if token := JobTokenFrom(ctx); token != "" {
		job = jobHash(token)
	}
	return user + "\x00" + SignInViaFrom(ctx) + "\x00" + held + "\x00" + job + "\x00" + hub + "\x00" + path
}

// answer is a user's answer from hub at path through the cache, reused as
// hubReadCache.read describes unless the read is fresh, with its cache key.
// A call made with a key is answered apart, held to the key's sets, and one
// a CI job makes apart again, read with its job token; password and SSO
// sessions apart, as hubs may know them differently.
func (f *allHubsServiceImpl) answer(ctx context.Context, hub, path, user string, fresh bool) (string, hubReadEntry) {
	limit := KeyLimitFrom(ctx)
	job := JobTokenFrom(ctx)
	via := SignInViaFrom(ctx)
	key := f.cacheKey(ctx, hub, path, user)
	return key, f.cache.read(ctx, key, fresh, func(ctx context.Context) (json.RawMessage, error) {
		if limit != nil {
			ctx = WithKeyLimit(ctx, limit.Sets, limit.Rules)
		}
		if job != "" {
			ctx = WithJobToken(ctx, job)
		}
		if via != "" {
			ctx = WithSignInVia(ctx, via)
		}
		var body json.RawMessage
		err := f.HubService.GetAs(ctx, hub, path, user, &body)
		return body, err
	})
}

func (f *allHubsServiceImpl) RunRefresh(ctx context.Context, interval time.Duration) {
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			f.cache.refreshDue(ctx)
		}
	}
}

func (f *allHubsServiceImpl) StreamApplications(ctx context.Context, user string, read HubRead, emit func(*apisv1.AllHubsApplicationsResponse)) error {
	hubs, err := f.hubsFor(ctx, read, user)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	eachHub(len(hubs), func(i int) {
		part, apps, _ := f.hubApplications(ctx, hubs[i], user, read.Fresh)
		if apps == nil {
			apps = []apisv1.HubApplication{}
		}
		mu.Lock()
		defer mu.Unlock()
		emit(&apisv1.AllHubsApplicationsResponse{Hubs: []apisv1.HubPart{part}, Applications: apps})
	})
	return nil
}

func (f *allHubsServiceImpl) AllHubsApplications(ctx context.Context, user string, read HubRead) (*apisv1.AllHubsApplicationsResponse, error) {
	hubs, err := f.hubsFor(ctx, read, user)
	if err != nil {
		return nil, err
	}
	resp := &apisv1.AllHubsApplicationsResponse{Hubs: make([]apisv1.HubPart, len(hubs)), Applications: []apisv1.HubApplication{}}
	parts := make([][]apisv1.HubApplication, len(hubs))
	eachHub(len(hubs), func(i int) {
		resp.Hubs[i], parts[i], _ = f.hubApplications(ctx, hubs[i], user, read.Fresh)
	})
	for _, p := range parts {
		resp.Applications = append(resp.Applications, p...)
	}
	sort.SliceStable(resp.Applications, func(i, j int) bool {
		a, b := resp.Applications[i], resp.Applications[j]
		if a.Hub != b.Hub {
			return a.Hub < b.Hub
		}
		return a.Application.Name < b.Application.Name
	})
	return resp, nil
}

// hubApps is a hub's applications as worked out from its answers, kept on
// the applications answer with when its envs and targets were read.
type hubAppsDerived struct {
	envsAt, targetsAt time.Time
	apps              []apisv1.HubApplication
	found             []appFound
}

// appFound is what a page searches and filters an application by, worked
// out once: its name, alias and description in lower case, its own labels
// as key=value, and its health.
type appFound struct {
	text   string
	labels []string
	health string
}

func foundOf(app *apisv1.ApplicationBase) appFound {
	f := appFound{text: strings.ToLower(app.Name + "\n" + app.Alias + "\n" + app.Description), health: "undeployed"}
	for k, v := range app.Labels {
		if !internalLabel(k) {
			f.labels = append(f.labels, k+"="+v)
		}
	}
	if app.Status != nil && app.Status.Health != "" {
		f.health = app.Status.Health
	}
	return f
}

// hubApplications is one hub's applications, each with the clusters its envs'
// targets name. What the hub refuses is reported, and what it gave is kept.
// They are worked out once per answer the hub gives, and shared: read only.
func (f *allHubsServiceImpl) hubApplications(ctx context.Context, hub apisv1.HubBase, user string, fresh bool) (apisv1.HubPart, []apisv1.HubApplication, []appFound) {
	ctx, cancel := context.WithTimeout(ctx, hubReadTimeout)
	defer cancel()
	summary := hubPart(hub)
	paths := []string{"/api/v1/applications?withStatus=true&addons=exclude", "/api/v1/envs", "/api/v1/targets"}
	keys := make([]string, len(paths))
	got := make([]hubReadEntry, len(paths))
	var wg sync.WaitGroup
	for i, path := range paths {
		wg.Add(1)
		go func() {
			defer wg.Done()
			keys[i], got[i] = f.answer(ctx, hub.Name, path, user, fresh)
		}()
	}
	wg.Wait()

	var apps apisv1.ListApplicationResponse
	var envs apisv1.ListEnvResponse
	var targets apisv1.ListTargetResponse
	errs := make([]error, len(paths))
	cached, ok := f.cache.derived(keys[0], got[0].at)
	d, _ := cached.(hubAppsDerived)
	reuse := ok && got[0].err == nil && d.envsAt.Equal(got[1].at) && d.targetsAt.Equal(got[2].at)
	for i, out := range []interface{}{&apps, &envs, &targets} {
		if errs[i] = got[i].err; errs[i] == nil && !reuse {
			errs[i] = json.Unmarshal(got[i].body, out)
		}
	}
	var reasons []string
	for _, err := range errs {
		if err != nil {
			reasons = append(reasons, reason(err))
		}
	}
	summary.Error = strings.Join(dedupe(reasons), "; ")
	if errs[0] != nil {
		return summary, nil, nil
	}
	oldest := got[0].at
	for i, e := range got {
		if errs[i] == nil && e.at.Before(oldest) {
			oldest = e.at
		}
	}
	summary.ReadAt = &oldest
	if reuse {
		summary.Count = len(d.apps)
		return summary, d.apps, d.found
	}

	clusterOf := map[string]string{}
	for _, t := range targets.Targets {
		if t.Cluster != nil {
			clusterOf[t.Name] = t.Cluster.ClusterName
		}
	}
	clustersOf := map[string][]string{}
	for _, e := range envs.Envs {
		for _, t := range e.Targets {
			if c, ok := clusterOf[t.Name]; ok {
				clustersOf[e.Name] = append(clustersOf[e.Name], c)
			}
		}
	}
	var out []apisv1.HubApplication
	var found []appFound
	for _, app := range apps.Applications {
		fa := apisv1.HubApplication{Hub: hub.Name, HubAlias: hub.Alias, Application: app}
		if app.Status != nil {
			for _, env := range app.Status.Envs {
				if fa.EnvClusters == nil {
					fa.EnvClusters = map[string][]string{}
				}
				fa.EnvClusters[env.Env] = clustersOf[env.Env]
			}
		}
		out = append(out, fa)
		if app != nil {
			found = append(found, foundOf(app))
		} else {
			found = append(found, appFound{})
		}
	}
	summary.Count = len(out)
	f.cache.keepDerived(keys[0], got[0].at, int64(len(got[0].body)+len(got[1].body)+len(got[2].body)),
		hubAppsDerived{envsAt: got[1].at, targetsAt: got[2].at, apps: out, found: found})
	return summary, out, found
}

func hubPart(hub apisv1.HubBase) apisv1.HubPart {
	part := apisv1.HubPart{Name: hub.Name, Alias: hub.Alias, Labels: hub.Labels}
	if hub.Health != nil {
		part.KubeVelaVersion = hub.Health.KubeVelaVersion
	}
	return part
}

func dedupe(s []string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range s {
		if !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func (h *hubServiceImpl) GetAs(ctx context.Context, name, path, user string, out interface{}) error {
	return h.CallAs(ctx, name, http.MethodGet, path, user, nil, out)
}

func (h *hubServiceImpl) CallAs(ctx context.Context, name, method, path, user string, body, out interface{}) error {
	err := h.callAs(ctx, name, method, path, user, body, out)
	var busy *HubBusyError
	if errors.As(err, &busy) && !InBackground(ctx) && busy.Wait <= hubBusyWaitedFor {
		select {
		case <-time.After(busy.Wait):
		case <-ctx.Done():
			return err
		}
		err = h.callAs(ctx, name, method, path, user, body, out)
	}
	return err
}

// hubBusyWaitedFor is the longest a hub may ask a user's read to wait before
// it is tried again once, rather than reported.
const hubBusyWaitedFor = 2 * time.Second

// HubBusyError is a hub refusing a call for now, asking to be called again
// after Wait.
type HubBusyError struct {
	Wait time.Duration
}

func (e *HubBusyError) Error() string {
	return fmt.Sprintf("this hub is busy; it asks to be called again in %s", e.Wait)
}

// busyWait is how long a hub's 429 asks to be left: its Retry-After in
// seconds, or a second where it does not say.
func busyWait(res *http.Response) time.Duration {
	if n, err := strconv.Atoi(res.Header.Get("Retry-After")); err == nil && n > 0 {
		return time.Duration(n) * time.Second
	}
	return time.Second
}

func (h *hubServiceImpl) callAs(ctx context.Context, name, method, path, user string, body, out interface{}) error {
	hub, key, err := h.HubConnection(ctx, name)
	if err != nil {
		return err
	}
	transport, err := HubTransport(hub)
	if err != nil {
		return err
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, hub.URL+path, reader)
	if err != nil {
		return err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if err := h.ClosedTo(ctx, name, user); err != nil {
		return err
	}
	identity, err := h.Identity.IdentityFor(ctx, user, KeyID(key))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+key)
	req.Header.Set("X-VelaUX-Identity", identity)
	groups, err := h.Identity.GroupsFor(ctx, user, KeyID(key))
	if err != nil {
		return err
	}
	if groups != "" {
		req.Header.Set(GroupsHeader, groups)
	}
	if limit := KeyLimitFrom(ctx); limit != nil {
		proof, err := h.Identity.LimitFor(ctx, limit.Sets, limit.Rules, KeyID(key))
		if err != nil {
			return err
		}
		req.Header.Set(KeyLimitHeader, proof)
	}
	if job := JobTokenFrom(ctx); job != "" {
		req.Header.Set("X-VelaUX-Job", job)
	}
	if InBackground(ctx) {
		req.Header.Set(BackgroundHeader, "true")
	}
	res, err := (&http.Client{Transport: transport}).Do(req)
	if err != nil {
		return bcode.ErrHubUnreachable
	}
	defer func() { _ = res.Body.Close() }()
	if res.StatusCode == http.StatusTooManyRequests {
		return &HubBusyError{Wait: busyWait(res)}
	}
	if res.StatusCode != http.StatusOK {
		var b bcode.Bcode
		decoded := json.NewDecoder(res.Body).Decode(&b) == nil && b.Message != ""
		switch {
		case res.StatusCode == http.StatusForbidden && (!decoded || b.BusinessCode == bcode.ErrForbidden.BusinessCode):
			return errNoPermission
		case decoded && b.BusinessCode == bcode.ErrIdentityGroups.BusinessCode:
			h.HubRefusedGroups(name)
			return fmt.Errorf("%s", b.Message)
		case decoded:
			return fmt.Errorf("%s", b.Message)
		}
		return fmt.Errorf("the hub answered %s", res.Status)
	}
	return json.NewDecoder(res.Body).Decode(out)
}

// allHubsList is a hub list All Hubs reads: its path, the field holding the
// items, and the values each query parameter may take.
type allHubsList struct {
	path   string
	field  string
	params map[string][]string
	// versionBy is how a page grouped by name tells one hub's copy from
	// another's; nil is a list that is not grouped.
	versionBy *versionBy
}

var allHubsLists = map[string]allHubsList{
	"projects": {path: "/api/v1/projects", field: "projects"},
	// A hub asked for no page lists every cluster it has.
	"clusters": {path: "/api/v1/clusters", field: "clusters"},
	"definitions": {path: "/api/v1/definitions", field: "definitions", params: map[string][]string{
		"type": {componentKind, traitKind, definitionTypePolicy, surfaceWorkflowStep, definitionTypeSource},
	}, versionBy: &versionBy{spec: []string{"component", "trait", "policy", "workflowStep", "source"}}},
	"addons": {path: "/api/v1/enabled_addon", field: "enabledAddons", versionBy: &versionBy{named: "version"}},
}

func (f *allHubsServiceImpl) List(ctx context.Context, user, resource string, params map[string]string, read HubRead) (*apisv1.AllHubsListResponse, error) {
	list, ok := allHubsLists[resource]
	if !ok {
		return nil, bcode.ErrAllHubsListUnknown
	}
	path, err := list.pathWith(params)
	if err != nil {
		return nil, err
	}
	hubs, err := f.hubsFor(ctx, read, user)
	if err != nil {
		return nil, err
	}
	resp := &apisv1.AllHubsListResponse{Hubs: make([]apisv1.HubPart, len(hubs)), Items: []apisv1.HubItem{}}
	parts := make([][]apisv1.HubItem, len(hubs))
	eachHub(len(hubs), func(i int) {
		resp.Hubs[i], parts[i], _ = f.hubList(ctx, hubs[i], user, path, list, read.Fresh)
	})
	for _, p := range parts {
		resp.Items = append(resp.Items, p...)
	}
	return resp, nil
}

func (f *allHubsServiceImpl) StreamList(ctx context.Context, user, resource string, params map[string]string, read HubRead, emit func(*apisv1.AllHubsListResponse)) error {
	list, ok := allHubsLists[resource]
	if !ok {
		return bcode.ErrAllHubsListUnknown
	}
	path, err := list.pathWith(params)
	if err != nil {
		return err
	}
	hubs, err := f.hubsFor(ctx, read, user)
	if err != nil {
		return err
	}
	var mu sync.Mutex
	eachHub(len(hubs), func(i int) {
		part, items, _ := f.hubList(ctx, hubs[i], user, path, list, read.Fresh)
		if items == nil {
			items = []apisv1.HubItem{}
		}
		mu.Lock()
		defer mu.Unlock()
		emit(&apisv1.AllHubsListResponse{Hubs: []apisv1.HubPart{part}, Items: items})
	})
	return nil
}

// pathWith is the list's path with params, each one the list takes and a value it allows.
func (l allHubsList) pathWith(params map[string]string) (string, error) {
	q := url.Values{}
	for k, v := range params {
		if v == "" {
			continue
		}
		allowed, ok := l.params[k]
		if !ok || !slices.Contains(allowed, v) {
			return "", bcode.ErrAllHubsListUnknown
		}
		q.Set(k, v)
	}
	if len(q) == 0 {
		return l.path, nil
	}
	sep := "?"
	if strings.Contains(l.path, "?") {
		sep = "&"
	}
	return l.path + sep + q.Encode(), nil
}

// hubListDerived is a hub's list as worked out from its answer: the items,
// and what a page searches and orders each by.
type hubListDerived struct {
	items    []apisv1.HubItem
	texts    []itemText
	versions []itemVersion
}

// hubList is one hub's items from path, under field, with what a page
// searches and orders each by. They are worked out once per answer the hub
// gives, and shared: read only.
func (f *allHubsServiceImpl) hubList(ctx context.Context, hub apisv1.HubBase, user, path string, list allHubsList, fresh bool) (apisv1.HubPart, []apisv1.HubItem, []itemText) {
	part, d := f.hubListAll(ctx, hub, user, path, list, fresh)
	return part, d.items, d.texts
}

// hubListAll is hubList with each item's version, for a list grouped by name.
func (f *allHubsServiceImpl) hubListAll(ctx context.Context, hub apisv1.HubBase, user, path string, list allHubsList, fresh bool) (apisv1.HubPart, hubListDerived) {
	field := list.field
	ctx, cancel := context.WithTimeout(ctx, hubReadTimeout)
	defer cancel()
	part := hubPart(hub)
	key, e := f.answer(ctx, hub.Name, path, user, fresh)
	if e.err != nil {
		part.Error = reason(e.err)
		return part, hubListDerived{}
	}
	part.ReadAt = &e.at
	if v, ok := f.cache.derived(key, e.at); ok {
		d := v.(hubListDerived)
		part.Count = len(d.items)
		return part, d
	}
	var body map[string]json.RawMessage
	if err := json.Unmarshal(e.body, &body); err != nil {
		part.Error = reason(err)
		return part, hubListDerived{}
	}
	var raw []json.RawMessage
	if items, ok := body[field]; ok && string(items) != "null" {
		if err := json.Unmarshal(items, &raw); err != nil {
			part.Error = "the hub's list could not be read: " + err.Error()
			return part, hubListDerived{}
		}
	}
	d := hubListDerived{items: make([]apisv1.HubItem, 0, len(raw)), texts: make([]itemText, len(raw))}
	for i, item := range raw {
		d.items = append(d.items, apisv1.HubItem{Hub: hub.Name, Item: item})
		_ = json.Unmarshal(item, &d.texts[i])
		d.texts[i].search = strings.ToLower(d.texts[i].Name + "\n" + d.texts[i].Alias + "\n" + d.texts[i].Description)
	}
	size := int64(len(e.body))
	if list.versionBy != nil {
		d.versions = make([]itemVersion, len(raw))
		for i, item := range raw {
			d.versions[i] = list.versionBy.of(item)
			size += int64(len(d.versions[i].spec) + len(d.versions[i].summary))
		}
	}
	part.Count = len(d.items)
	f.cache.keepDerived(key, e.at, size, d)
	return part, d
}

// hubReadCache keeps each hub's recent answers, keyed by user, hub and path.
type hubReadCache struct {
	now      func() time.Time
	mu       sync.Mutex
	entries  map[string]hubReadEntry
	inflight map[string]chan struct{}
	// slots bounds the background reads running at once.
	slots chan struct{}
	// maxBytes bounds the answers kept, and what was worked out from them;
	// past it the least recently used go. 0 is no bound.
	maxBytes int64
	bytes    int64
}

// hubReadEntry is a hub's answer, or why it gave none, and when; how to read
// it again, and when a user last asked for it.
type hubReadEntry struct {
	body  json.RawMessage
	err   error
	at    time.Time
	used  time.Time
	fetch func(context.Context) (json.RawMessage, error)
	// notBefore is when a hub that said it was busy may be read again for it.
	notBefore time.Time
	// derived is what a read worked out from this answer, kept so the next
	// read does not work it out again; derivedSize is roughly its bytes.
	derived     interface{}
	derivedSize int64
}

// size is roughly the bytes e holds.
func (e hubReadEntry) size() int64 {
	return int64(len(e.body)) + e.derivedSize
}

// DefaultHubCacheBytes is how much a portal keeps of its hubs' answers, unless set otherwise.
const DefaultHubCacheBytes = 512 << 20

func newHubReadCache() *hubReadCache {
	return &hubReadCache{
		now:      time.Now,
		entries:  map[string]hubReadEntry{},
		inflight: map[string]chan struct{}{},
		slots:    make(chan struct{}, maxHubReads),
		maxBytes: DefaultHubCacheBytes,
	}
}

// derived is what was worked out from key's answer read at at, if it is still kept.
func (c *hubReadCache) derived(key string, at time.Time) (interface{}, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || e.derived == nil || !e.at.Equal(at) {
		return nil, false
	}
	return e.derived, true
}

// keepDerived keeps v, roughly size bytes, as worked out from key's answer
// read at at, unless that answer has since been replaced.
func (c *hubReadCache) keepDerived(key string, at time.Time, size int64, v interface{}) {
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || !e.at.Equal(at) {
		return
	}
	c.bytes -= e.derivedSize
	e.derived, e.derivedSize = v, size
	c.bytes += size
	c.entries[key] = e
	c.evictLocked(key)
}

// evictLocked drops the least recently used answers, other than keep's and
// those being read again, until the cache is within maxBytes. c.mu is held.
func (c *hubReadCache) evictLocked(keep string) {
	if c.maxBytes <= 0 || c.bytes <= c.maxBytes {
		return
	}
	keys := make([]string, 0, len(c.entries))
	for k := range c.entries {
		if _, busy := c.inflight[k]; k != keep && !busy {
			keys = append(keys, k)
		}
	}
	sort.Slice(keys, func(i, j int) bool { return c.entries[keys[i]].used.Before(c.entries[keys[j]].used) })
	for _, k := range keys {
		if c.bytes <= c.maxBytes {
			return
		}
		c.dropLocked(k)
	}
}

// dropLocked forgets key's answer. c.mu is held.
func (c *hubReadCache) dropLocked(key string) {
	if e, ok := c.entries[key]; ok {
		c.bytes -= e.size()
		delete(c.entries, key)
	}
}

// read is the answer for key. An answer under hubReadFreshFor old is reused;
// one under hubReadStaleFor is reused while fetch runs again in the
// background; a failure is reused for hubReadFailedFor. Anything else, or a
// fresh read, waits on fetch, sharing a fetch already in flight.
func (c *hubReadCache) read(ctx context.Context, key string, fresh bool, fetch func(context.Context) (json.RawMessage, error)) hubReadEntry {
	c.mu.Lock()
	now := c.now()
	if e, ok := c.entries[key]; ok && fresh && e.err == nil && now.Sub(e.at) < hubFreshEvery {
		fresh = false
	}
	if e, ok := c.entries[key]; ok && !fresh {
		e.used = now
		c.entries[key] = e
		age := now.Sub(e.at)
		switch {
		case e.err != nil && age <= hubReadFailedFor, e.err == nil && age <= hubReadFreshFor:
			c.mu.Unlock()
			return e
		case e.err == nil && age <= hubReadStaleFor:
			if !now.Before(e.notBefore) {
				c.backgroundLocked(key, fetch)
			}
			c.mu.Unlock()
			return e
		}
	}
	if done, busy := c.inflight[key]; busy && !fresh {
		c.mu.Unlock()
		select {
		case <-done:
		case <-ctx.Done():
			return hubReadEntry{err: ctx.Err(), at: c.now()}
		}
		c.mu.Lock()
		defer c.mu.Unlock()
		if e, ok := c.entries[key]; ok {
			return e
		}
		return hubReadEntry{err: bcode.ErrHubUnreachable, at: c.now()}
	}
	done := make(chan struct{})
	c.inflight[key] = done
	c.mu.Unlock()
	return c.fill(ctx, key, fetch, done, now)
}

// backgroundLocked reads key again in the background, unless a read is in
// flight or every slot is taken; it reports whether it started one. c.mu is held.
func (c *hubReadCache) backgroundLocked(key string, fetch func(context.Context) (json.RawMessage, error)) bool {
	if _, busy := c.inflight[key]; busy {
		return false
	}
	select {
	case c.slots <- struct{}{}:
	default:
		return false
	}
	done := make(chan struct{})
	c.inflight[key] = done
	used := c.entries[key].used
	go func() {
		defer func() { <-c.slots }()
		bg, cancel := context.WithTimeout(WithBackground(context.Background()), hubReadTimeout)
		defer cancel()
		c.fill(bg, key, fetch, done, used)
	}()
	return true
}

// refreshDue reads again, in the background, the answers users asked for in
// the last hubReadKeepWarmFor that are hubReadRefreshAfter old, as many as
// there are free slots: those on screen first, then the oldest. It reports
// how many it started.
func (c *hubReadCache) refreshDue(ctx context.Context) int {
	if ctx.Err() != nil {
		return 0
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	var due []string
	for k, e := range c.entries {
		if now.Sub(e.at) >= hubReadRefreshAfter && now.Sub(e.used) <= hubReadKeepWarmFor && e.fetch != nil && !now.Before(e.notBefore) {
			due = append(due, k)
		}
	}
	onScreen := func(k string) bool { return now.Sub(c.entries[k].used) <= hubReadOnScreenFor }
	sort.Slice(due, func(i, j int) bool {
		if a, b := onScreen(due[i]), onScreen(due[j]); a != b {
			return a
		}
		return c.entries[due[i]].at.Before(c.entries[due[j]].at)
	})
	started := 0
	for _, k := range due {
		if c.backgroundLocked(k, c.entries[k].fetch) {
			started++
		}
	}
	return started
}

// fill runs fetch and keeps its answer, unless ctx ended first: a caller that
// left is no news about the hub. Answers nobody can be shown or wants kept
// warm are dropped.
func (c *hubReadCache) fill(ctx context.Context, key string, fetch func(context.Context) (json.RawMessage, error), done chan struct{}, used time.Time) hubReadEntry {
	body, err := fetch(ctx)
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.now()
	e := hubReadEntry{body: body, err: err, at: now, used: used, fetch: fetch}
	var busy *HubBusyError
	if old, ok := c.entries[key]; ok && old.err == nil && errors.As(err, &busy) {
		// A busy hub's last answer is kept, and the hub left until it is ready.
		old.notBefore = now.Add(busy.Wait)
		e = old
	}
	if ctx.Err() == nil {
		for k, old := range c.entries {
			if now.Sub(old.at) > hubReadStaleFor && now.Sub(old.used) > hubReadKeepWarmFor {
				c.dropLocked(k)
			}
		}
		c.dropLocked(key)
		c.entries[key] = e
		c.bytes += e.size()
		c.evictLocked(key)
	}
	if c.inflight[key] == done {
		delete(c.inflight, key)
	}
	close(done)
	return e
}
