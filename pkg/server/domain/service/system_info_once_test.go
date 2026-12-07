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
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// A fresh install's first reads arrive together, and all of them see one
// install, as every later read does.
func TestAnInstallsFirstReadsAllSeeOneInstall(t *testing.T) {
	ctx := context.Background()
	_, store := scimSecrets(t)
	sys := systemInfoServiceImpl{Store: store}

	const reads = 8
	ids := make(chan string, reads)
	var start, done sync.WaitGroup
	start.Add(1)
	for i := 0; i < reads; i++ {
		done.Add(1)
		go func() {
			defer done.Done()
			start.Wait()
			info, err := sys.Get(ctx)
			if assert.NoError(t, err) {
				ids <- info.InstallID
			}
		}()
	}
	start.Done()
	done.Wait()
	close(ids)
	seen := map[string]bool{}
	for id := range ids {
		seen[id] = true
	}
	assert.Len(t, seen, 1)

	all, err := store.List(ctx, &model.SystemInfo{}, &datastore.ListOptions{})
	require.NoError(t, err)
	assert.Len(t, all, 1, "one install is stored")
	later, err := sys.Get(ctx)
	require.NoError(t, err)
	assert.True(t, seen[later.InstallID])
}
