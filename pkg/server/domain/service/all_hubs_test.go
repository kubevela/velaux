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
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
)

// fakeHub is a fake hub's applications, envs and targets, answering only its
// own key, and recording who each call acted as. Applications are listed only
// without addons, as a hub's own Applications page lists them.
func fakeHub(t *testing.T, key string, routes map[string]string, actAs *[]string, mu *sync.Mutex) *httptest.Server {
	t.Helper()
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		*actAs = append(*actAs, r.Header.Get("X-VelaUX-Identity"))
		mu.Unlock()
		if r.Header.Get("Authorization") != "Bearer "+key {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v1/applications" && r.URL.Query().Get("addons") != "exclude" {
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		body, ok := routes[r.URL.Path]
		if !ok {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if body == "forbidden" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"BusinessCode":403,"Message":"403 Forbidden"}`))
			return
		}
		if body == "name-taken" {
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"BusinessCode":26020,"Message":"this hub has a user of its own with the Global Portal service account's name; rename one of them"}`))
			return
		}
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(s.Close)
	return s
}

func TestAHubsOwnReasonForARefusalIsKept(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	var mu sync.Mutex
	var actAs []string
	eu := fakeHub(t, euKey, map[string]string{"/api/v1/envs": "forbidden", "/api/v1/targets": "name-taken"}, &actAs, &mu)
	_, err := hubSvc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)

	err = hubSvc.GetAs(ctx, "eu", "/api/v1/envs", "fionnuala", &struct{}{})
	assert.EqualError(t, err, "your roles on this hub do not allow it", "a plain refusal is the user's roles")
	err = hubSvc.GetAs(ctx, "eu", "/api/v1/targets", "fionnuala", &struct{}{})
	assert.EqualError(t, err, "this hub has a user of its own with the Global Portal service account's name; rename one of them", "a refusal with a reason of its own keeps it")
}

func TestAllHubsApplications(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	svc := &allHubsServiceImpl{HubService: hubSvc, cache: newHubReadCache()}
	var mu sync.Mutex
	var actAs []string

	eu := fakeHub(t, euKey, map[string]string{
		"/api/v1/applications": `{"applications":[
			{"name":"shop","alias":"Shop","project":{"name":"retail"},"status":{"health":"healthy","envs":[{"env":"prod","health":"healthy"},{"env":"dev","health":"healthy"}]}},
			{"name":"billing","project":{"name":"finance"}}]}`,
		"/api/v1/envs":    `{"envs":[{"name":"prod","targets":[{"name":"prod-eu-1"},{"name":"prod-eu-2"}]},{"name":"dev","targets":[{"name":"local"}]}]}`,
		"/api/v1/targets": `{"targets":[{"name":"prod-eu-1","cluster":{"clusterName":"eu-1"}},{"name":"prod-eu-2","cluster":{"clusterName":"eu-2"}},{"name":"local","cluster":{"clusterName":"local"}}]}`,
	}, &actAs, &mu)
	us := fakeHub(t, euKeyNew, map[string]string{
		"/api/v1/applications": `{"applications":[{"name":"shop","project":{"name":"retail"}}]}`,
		"/api/v1/envs":         "forbidden",
		"/api/v1/targets":      `{"targets":[]}`,
	}, &actAs, &mu)
	for name, c := range map[string][2]string{"eu": {eu.URL, euKey}, "us": {us.URL, euKeyNew}, "ap": {"http://127.0.0.1:1", euKey}} {
		_, err := hubSvc.CreateHub(ctx, apisv1.CreateHubRequest{Name: name, URL: c[0], Key: c[1]})
		require.NoError(t, err)
	}

	resp, err := svc.AllHubsApplications(ctx, "fionnuala", HubRead{})
	require.NoError(t, err)

	var got []string
	for _, a := range resp.Applications {
		got = append(got, a.Hub+"/"+a.Application.Name)
	}
	assert.Equal(t, []string{"eu/billing", "eu/shop", "us/shop"}, got, "every hub's apps, by hub then name; the same name on two hubs is two apps")

	shop := resp.Applications[1]
	assert.Equal(t, "healthy", shop.Application.Status.Health)
	assert.Equal(t, map[string][]string{"prod": {"eu-1", "eu-2"}, "dev": {"local"}}, shop.EnvClusters, "each env the app runs in, with the clusters its targets name")

	hubsByName := map[string]apisv1.HubPart{}
	for _, h := range resp.Hubs {
		hubsByName[h.Name] = h
	}
	assert.Empty(t, hubsByName["eu"].Error)
	assert.Equal(t, 2, hubsByName["eu"].Count)
	assert.Equal(t, "your roles on this hub do not allow it", hubsByName["us"].Error, "a hub that refuses part of the read says so plainly")
	assert.Equal(t, 1, hubsByName["us"].Count, "and still lists what it could read")
	assert.NotEmpty(t, hubsByName["ap"].Error, "a hub that can't be reached is named, not dropped")

	mu.Lock()
	defer mu.Unlock()
	for _, a := range actAs {
		assert.Equal(t, "fionnuala", a, "every hub is read as the signed-in user")
	}
}

func TestAllHubsList(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	svc := &allHubsServiceImpl{HubService: hubSvc, cache: newHubReadCache()}
	var mu sync.Mutex
	var actAs []string
	eu := fakeHub(t, euKey, map[string]string{
		"/api/v1/clusters":    `{"clusters":[{"name":"local"},{"name":"eu-1"}],"total":2}`,
		"/api/v1/definitions": `{"definitions":[{"name":"webservice"}]}`,
	}, &actAs, &mu)
	_, err := hubSvc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)

	resp, err := svc.List(ctx, "fionnuala", "clusters", nil, HubRead{})
	require.NoError(t, err)
	require.Len(t, resp.Items, 2)
	assert.Equal(t, "eu", resp.Items[0].Hub)
	assert.JSONEq(t, `{"name":"local"}`, string(resp.Items[0].Item), "each item as the hub gave it")
	assert.Equal(t, 2, resp.Hubs[0].Count)

	resp, err = svc.List(ctx, "fionnuala", "definitions", map[string]string{"type": "trait"}, HubRead{})
	require.NoError(t, err)
	assert.Len(t, resp.Items, 1)

	_, err = svc.List(ctx, "fionnuala", "definitions", map[string]string{"type": "../users"}, HubRead{})
	assert.Error(t, err, "only the definition types a hub lists")
	_, err = svc.List(ctx, "fionnuala", "users", nil, HubRead{})
	assert.Error(t, err, "only the lists All Hubs shows")

	mu.Lock()
	defer mu.Unlock()
	assert.Contains(t, actAs, "fionnuala")
}

// A key's read across hubs takes its sets to each hub, and its answers are
// kept apart from its user's, read again in the background held to the same.
func TestAKeysReadAcrossHubsIsHeldToItsSets(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	svc := &allHubsServiceImpl{HubService: hubSvc, cache: newHubReadCache()}
	var mu sync.Mutex
	var limits []string
	eu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		limits = append(limits, r.Header.Get(KeyLimitHeader))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"projects":[]}`))
	}))
	t.Cleanup(eu.Close)
	_, err := hubSvc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)
	seen := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), limits...)
	}

	keyCtx := WithKeyLimit(ctx, []string{"projects-read"}, nil)
	userKey, _ := svc.answer(ctx, "eu", "/api/v1/projects", "fionnuala", false)
	keyKey, _ := svc.answer(keyCtx, "eu", "/api/v1/projects", "fionnuala", false)
	assert.NotEqual(t, userKey, keyKey, "a key's answer is never its user's")
	ruleKey := svc.cacheKey(WithKeyLimit(ctx, []string{"projects-read"}, []model.PermissionRule{{Resources: []string{"cluster:*"}, Actions: []string{"list"}}}), "eu", "/api/v1/projects", "fionnuala")
	assert.NotEqual(t, keyKey, ruleKey, "nor one with other rules of its own")
	assert.Equal(t, []string{"", "projects-read"}, seen(), "the user's read goes with no limit, the key's with its sets")

	svc.cache.mu.Lock()
	require.True(t, svc.cache.backgroundLocked(keyKey, svc.cache.entries[keyKey].fetch))
	svc.cache.mu.Unlock()
	assert.Eventually(t, func() bool { return len(seen()) == 3 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "projects-read", seen()[2], "read again in the background, still held to its sets")
}

func TestAJobsReadAcrossHubsCarriesItsTokenIntoTheBackground(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	svc := &allHubsServiceImpl{HubService: hubSvc, cache: newHubReadCache()}
	var mu sync.Mutex
	var jobs []string
	eu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		jobs = append(jobs, r.Header.Get("X-VelaUX-Job"))
		mu.Unlock()
		_, _ = w.Write([]byte(`{"projects":[]}`))
	}))
	t.Cleanup(eu.Close)
	_, err := hubSvc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)
	seen := func() []string {
		mu.Lock()
		defer mu.Unlock()
		return append([]string(nil), jobs...)
	}

	deployKey, _ := svc.answer(WithJobToken(ctx, "job-deploy"), "eu", "/api/v1/projects", "deploys", false)
	releaseKey, _ := svc.answer(WithJobToken(ctx, "job-release"), "eu", "/api/v1/projects", "deploys", false)
	assert.NotEqual(t, deployKey, releaseKey, "one job's answer is never another's, though both act as one account")
	assert.Equal(t, []string{"job-deploy", "job-release"}, seen())

	svc.cache.mu.Lock()
	require.True(t, svc.cache.backgroundLocked(deployKey, svc.cache.entries[deployKey].fetch))
	svc.cache.mu.Unlock()
	assert.Eventually(t, func() bool { return len(seen()) == 3 }, 5*time.Second, 10*time.Millisecond)
	assert.Equal(t, "job-deploy", seen()[2], "read again in the background with the job's own token")
}

// A read across hubs carries the user's SCIM groups to each, as the portal signs them.
func TestAReadAcrossHubsCarriesTheUsersGroups(t *testing.T) {
	ctx := context.Background()
	hubSvc, _ := hubs(t)
	var got string
	eu := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got = r.Header.Get(GroupsHeader)
		_, _ = w.Write([]byte(`{"projects":[]}`))
	}))
	t.Cleanup(eu.Close)
	_, err := hubSvc.CreateHub(ctx, apisv1.CreateHubRequest{Name: "eu", URL: eu.URL, Key: euKey})
	require.NoError(t, err)
	require.NoError(t, hubSvc.callAs(ctx, "eu", http.MethodGet, "/api/v1/projects", "fionnuala", nil, &map[string]interface{}{}))
	assert.Equal(t, "groups:fionnuala", got)
}

func TestAPasswordSessionsReadAcrossHubsIsCachedApartFromAnSSOSessions(t *testing.T) {
	svc := &allHubsServiceImpl{}
	ctx := context.Background()
	password := svc.cacheKey(WithSignInVia(ctx, model.SignInPassword), "eu", "/api/v1/projects", "fionnuala")
	sso := svc.cacheKey(WithSignInVia(ctx, model.SignInSSO), "eu", "/api/v1/projects", "fionnuala")
	assert.NotEqual(t, password, sso, "the hub may answer each sign-in differently")
}
