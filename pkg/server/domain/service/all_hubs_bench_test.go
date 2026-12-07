package service

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"sync/atomic"
	"testing"
)

// BenchmarkPageApplications is one warm page of 50 from hubs×apps applications.
func BenchmarkPageApplications(b *testing.B) {
	for _, size := range []struct{ hubs, apps int }{{10, 100}, {50, 200}, {200, 500}} {
		b.Run(fmt.Sprintf("%dhubs_x_%dapps", size.hubs, size.apps), func(b *testing.B) {
			t := &testing.T{}
			svc, hubSvc := pagedSvc(t)
			var calls atomic.Int32
			url := appsHub(t, size.apps, 0, &calls)
			for i := 0; i < size.hubs; i++ {
				addLabelledHub(t, hubSvc, fmt.Sprintf("hub-%03d", i), url, nil)
			}
			ctx := context.Background()
			if _, err := svc.PageApplications(ctx, "fionnuala", HubRead{}, HubPage{Limit: 50}); err != nil {
				b.Fatal(err)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := svc.PageApplications(ctx, "fionnuala", HubRead{}, HubPage{Limit: 50, Query: "app 1"}); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}

// BenchmarkPageDefinitions is a warm page of 50 component definitions from
// 200 hubs, each with a 6KB template, one hub in ten holding another version,
// item by item and grouped, with the bytes each page would send.
func BenchmarkPageDefinitions(b *testing.B) {
	t := &testing.T{}
	svc, hubSvc := pagedSvc(t)
	defs := func(tweak string) string {
		var items []interface{}
		for i := 0; i < 100; i++ {
			items = append(items, webservice(strings.Repeat("output: {}\n", 550)+tweak, map[string]interface{}{"name": fmt.Sprintf("def-%03d", i)}))
		}
		return listHub(t, map[string]interface{}{"definitions": items})
	}
	same, other := defs(""), defs("// changed")
	for i := 0; i < 200; i++ {
		url := same
		if i%10 == 0 {
			url = other
		}
		addLabelledHub(t, hubSvc, fmt.Sprintf("hub-%03d", i), url, nil)
	}
	ctx := context.Background()
	params := map[string]string{"type": "component"}
	for _, mode := range []struct {
		name string
		page HubPage
	}{{"items", HubPage{Limit: 50, ByName: true}}, {"grouped", HubPage{Limit: 50, Group: true}}} {
		b.Run(mode.name, func(b *testing.B) {
			resp, err := svc.PageList(ctx, "fionnuala", "definitions", params, HubRead{}, mode.page)
			if err != nil {
				b.Fatal(err)
			}
			body, _ := json.Marshal(resp)
			b.ReportAllocs()
			b.ResetTimer()
			for i := 0; i < b.N; i++ {
				if _, err := svc.PageList(ctx, "fionnuala", "definitions", params, HubRead{}, mode.page); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(len(body)), "page-bytes")
		})
	}
}
