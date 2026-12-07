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
	"fmt"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// appsHub serves n applications, app-00 onwards: every third failed, every
// fifth labelled team=pay, and the projects p and q; after delay, counting calls.
func appsHub(t *testing.T, n int, delay time.Duration, calls *atomic.Int32) string {
	t.Helper()
	var apps []map[string]interface{}
	for i := 0; i < n; i++ {
		app := map[string]interface{}{"name": fmt.Sprintf("app-%02d", i), "alias": fmt.Sprintf("App %d", i), "status": map[string]interface{}{"health": "healthy"}}
		if i%3 == 0 {
			app["status"] = map[string]interface{}{"health": "failed"}
		}
		if i%5 == 0 {
			app["labels"] = map[string]string{"team": "pay", "ux.oam.dev/synced": "x"}
		}
		apps = append(apps, app)
	}
	body, _ := json.Marshal(map[string]interface{}{"applications": apps, "envs": []int{}, "targets": []int{},
		"projects": []map[string]string{{"name": "q", "alias": "Queue"}, {"name": "p", "alias": "Payments"}}})
	s := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls.Add(1)
		time.Sleep(delay)
		_, _ = w.Write(body)
	}))
	t.Cleanup(s.Close)
	return s.URL
}

func pagedSvc(t *testing.T) (*allHubsServiceImpl, HubService) {
	t.Helper()
	hubSvc, _ := hubs(t)
	svc := NewAllHubsService(0).(*allHubsServiceImpl)
	svc.HubService = hubSvc
	return svc, hubSvc
}

func addLabelledHub(t *testing.T, svc HubService, name, url string, labels map[string]string) {
	t.Helper()
	_, err := svc.CreateHub(context.Background(), apisv1.CreateHubRequest{Name: name, URL: url, Key: euKey, Labels: labels})
	require.NoError(t, err)
}

func appKeys(apps []apisv1.HubApplication) []string {
	var out []string
	for _, a := range apps {
		out = append(out, a.Hub+"/"+a.Application.Name)
	}
	return out
}

func TestPagesWalkEveryHubsApplicationsInOrder(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	var calls atomic.Int32
	for _, h := range []string{"c", "a", "b"} {
		addLabelledHub(t, hubSvc, h, appsHub(t, 30, 0, &calls), nil)
	}
	var seen []string
	cursor := ""
	for pages := 0; ; pages++ {
		require.Less(t, pages, 10, "the pages end")
		resp, err := svc.PageApplications(context.Background(), "fionnuala", HubRead{}, HubPage{Limit: 25, Cursor: cursor})
		require.NoError(t, err)
		require.NotNil(t, resp.Page)
		assert.Equal(t, 90, resp.Page.Total)
		assert.LessOrEqual(t, len(resp.Applications), 25)
		seen = append(seen, appKeys(resp.Applications)...)
		if cursor = resp.Page.Next; cursor == "" {
			break
		}
	}
	require.Len(t, seen, 90, "every application once")
	assert.Equal(t, "a/app-00", seen[0])
	assert.Equal(t, "a/app-29", seen[29])
	assert.Equal(t, "b/app-00", seen[30], "by hub, then by name")
	assert.Equal(t, "c/app-29", seen[89])
	assert.Equal(t, int32(9), calls.Load(), "each hub read once, its applications, envs and targets, whatever the pages")

	_, err := svc.PageApplications(context.Background(), "fionnuala", HubRead{}, HubPage{Limit: 25, Cursor: "not-a-cursor"})
	assert.Equal(t, bcode.ErrAllHubsPage, err)
}

func TestAPageIsFilteredAndCountedOnThePortal(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	var prod, dev atomic.Int32
	addLabelledHub(t, hubSvc, "eu", appsHub(t, 30, 0, &prod), map[string]string{"env": "prod"})
	addLabelledHub(t, hubSvc, "dev", appsHub(t, 30, 0, &dev), map[string]string{"env": "dev"})
	page := func(p HubPage) *apisv1.AllHubsApplicationsResponse {
		t.Helper()
		resp, err := svc.PageApplications(context.Background(), "fionnuala", HubRead{}, p)
		require.NoError(t, err)
		return resp
	}

	resp := page(HubPage{Limit: 5, HubLabels: []string{"env=prod"}})
	assert.Equal(t, 30, resp.Page.Total)
	assert.Zero(t, dev.Load(), "a hub the labels leave out is not read")
	require.Len(t, resp.Hubs, 1)

	resp = page(HubPage{Limit: 50, HubLabels: []string{"env=prod"}, Health: "failed"})
	assert.Equal(t, 10, resp.Page.Total, "every third")
	assert.Equal(t, map[string]int{"all": 30, "failed": 10, "healthy": 20}, resp.Page.Health, "counted before the health filter")
	assert.Equal(t, []string{"team=pay"}, resp.Page.Labels, "the labels to filter by, without VelaUX's own")

	resp = page(HubPage{Limit: 50, HubLabels: []string{"env=prod"}, Labels: []string{"team=pay"}, Health: "failed"})
	assert.Equal(t, []string{"eu/app-00", "eu/app-15"}, appKeys(resp.Applications), "fifth and third")

	resp = page(HubPage{Limit: 50, Query: "APP 2"})
	assert.Equal(t, 2*11, resp.Page.Total, "app 2 and app 20-29 on both hubs, by alias, any case")
}

func TestAPageWaitsOnlyBrieflyForASlowHub(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	var fast, slow atomic.Int32
	addLabelledHub(t, hubSvc, "eu", appsHub(t, 3, 0, &fast), nil)
	addLabelledHub(t, hubSvc, "us", appsHub(t, 3, 400*time.Millisecond, &slow), nil)

	start := time.Now()
	resp, err := svc.PageApplications(context.Background(), "fionnuala", HubRead{}, HubPage{Limit: 10, Wait: 100 * time.Millisecond})
	require.NoError(t, err)
	assert.Less(t, time.Since(start), 300*time.Millisecond, "the page does not wait out the slow hub")
	assert.Equal(t, []string{"eu/app-00", "eu/app-01", "eu/app-02"}, appKeys(resp.Applications))
	require.Len(t, resp.Hubs, 2)
	assert.False(t, resp.Hubs[0].Pending)
	assert.True(t, resp.Hubs[1].Pending, "us is still being read")

	require.Eventually(t, func() bool {
		resp, err = svc.PageApplications(context.Background(), "fionnuala", HubRead{}, HubPage{Limit: 10, Wait: time.Millisecond})
		return err == nil && len(resp.Applications) == 6
	}, 3*time.Second, 50*time.Millisecond, "the slow hub's answer is kept for the next page")
	assert.Equal(t, int32(3), slow.Load(), "read once, in the background, not again")
}

func TestListsPageToo(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	var calls atomic.Int32
	addLabelledHub(t, hubSvc, "eu", appsHub(t, 1, 0, &calls), nil)
	addLabelledHub(t, hubSvc, "us", appsHub(t, 1, 0, &calls), nil)

	resp, err := svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 3})
	require.NoError(t, err)
	assert.Equal(t, 4, resp.Page.Total)
	var got []string
	for _, i := range resp.Items {
		var p struct{ Name string }
		require.NoError(t, json.Unmarshal(i.Item, &p))
		got = append(got, i.Hub+"/"+p.Name)
	}
	assert.Equal(t, []string{"eu/p", "eu/q", "us/p"}, got, "by hub, then by name")
	require.NotEmpty(t, resp.Page.Next)
	resp, err = svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 3, Cursor: resp.Page.Next})
	require.NoError(t, err)
	require.Len(t, resp.Items, 1)
	assert.Empty(t, resp.Page.Next)

	resp, err = svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 10, Query: "queue"})
	require.NoError(t, err)
	assert.Equal(t, 2, resp.Page.Total, "by alias")
}

func TestListsByNameKeepEachNameOnOnePage(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	var calls atomic.Int32
	for _, h := range []string{"eu", "us", "ap"} {
		addLabelledHub(t, hubSvc, h, appsHub(t, 1, 0, &calls), nil)
	}
	names := func(resp *apisv1.AllHubsListResponse) []string {
		var out []string
		for _, i := range resp.Items {
			var p struct{ Name string }
			require.NoError(t, json.Unmarshal(i.Item, &p))
			out = append(out, p.Name+"@"+i.Hub)
		}
		return out
	}
	resp, err := svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 1, ByName: true})
	require.NoError(t, err)
	assert.Equal(t, 2, resp.Page.Total, "two names")
	assert.Equal(t, []string{"p@ap", "p@eu", "p@us"}, names(resp), "the page runs on to finish the name")
	require.NotEmpty(t, resp.Page.Next)
	resp, err = svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 1, ByName: true, Cursor: resp.Page.Next})
	require.NoError(t, err)
	assert.Equal(t, []string{"q@ap", "q@eu", "q@us"}, names(resp))
	assert.Empty(t, resp.Page.Next)
}

func TestAWarmPageDecodesNothingAgain(t *testing.T) {
	svc, hubSvc := pagedSvc(t)
	var calls atomic.Int32
	addLabelledHub(t, hubSvc, "eu", appsHub(t, 5, 0, &calls), nil)
	first, err := svc.PageApplications(context.Background(), "fionnuala", HubRead{}, HubPage{Limit: 5})
	require.NoError(t, err)
	again, err := svc.PageApplications(context.Background(), "fionnuala", HubRead{}, HubPage{Limit: 5, Query: "app"})
	require.NoError(t, err)
	require.NotEmpty(t, again.Applications)
	assert.Same(t, first.Applications[0].Application, again.Applications[0].Application, "the hub's answer, decoded once")

	lists, err := svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 5})
	require.NoError(t, err)
	listsAgain, err := svc.PageList(context.Background(), "fionnuala", "projects", nil, HubRead{}, HubPage{Limit: 5})
	require.NoError(t, err)
	assert.Equal(t, &lists.Items[0].Item[0], &listsAgain.Items[0].Item[0], "the same item, not decoded again")
}
