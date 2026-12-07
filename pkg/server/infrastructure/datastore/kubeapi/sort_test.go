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

package kubeapi

import (
	"testing"

	"github.com/stretchr/testify/assert"
	corev1 "k8s.io/api/core/v1"

	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

func sortedNames(order datastore.SortOrder, names ...string) []string {
	var items []corev1.ConfigMap
	for _, n := range names {
		items = append(items, corev1.ConfigMap{BinaryData: map[string][]byte{"data": []byte(`{"name":"` + n + `"}`)}})
	}
	var got []string
	for _, item := range _sortConfigMapBySortOptions(items, []datastore.SortOption{{Key: "name", Order: order}}) {
		got = append(got, string(item.BinaryData["data"])[9:len(item.BinaryData["data"])-2])
	}
	return got
}

func TestRecordsSortByAStringField(t *testing.T) {
	assert.Equal(t, []string{"alpha", "mid", "zeta"}, sortedNames(datastore.SortOrderAscending, "zeta", "alpha", "mid"))
	assert.Equal(t, []string{"zeta", "mid", "alpha"}, sortedNames(datastore.SortOrderDescending, "mid", "alpha", "zeta"))
}

// sort.Sort needs a strict order: nothing sorts before itself.
func TestARecordNeverSortsBeforeItself(t *testing.T) {
	items := []corev1.ConfigMap{{BinaryData: map[string][]byte{"data": []byte(`{"createTime":"2026-11-26T10:00:00Z"}`)}}}
	s := newBySortOptionConfigMap(items, []datastore.SortOption{{Key: "createTime", Order: datastore.SortOrderDescending}})
	assert.False(t, s.Less(0, 0))
}
