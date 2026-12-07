/*
Copyright 2021 The KubeVela Authors.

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

package mongodb

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/stretchr/testify/require"
	"go.mongodb.org/mongo-driver/mongo"
	"go.mongodb.org/mongo-driver/mongo/options"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// Adds of one key at the same moment let one in; the rest find it there.
func TestAddsOfOneKeyAtOnceLetOneIn(t *testing.T) {
	ctx := context.Background()
	client, err := mongo.Connect(ctx, options.Client().ApplyURI("mongodb://localhost:27017"))
	require.NoError(t, err)
	require.NoError(t, client.Database("velaux-add-race").Drop(ctx))
	store, err := New(ctx, datastore.Config{URL: "mongodb://localhost:27017", Database: "velaux-add-race"})
	require.NoError(t, err)
	for round := 0; round < 20; round++ {
		name := "race-" + string(rune('a'+round))
		var wg sync.WaitGroup
		var mu sync.Mutex
		added, exist := 0, 0
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				err := store.Add(ctx, &model.User{Name: name})
				mu.Lock()
				defer mu.Unlock()
				switch {
				case err == nil:
					added++
				case errors.Is(err, datastore.ErrRecordExist):
					exist++
				default:
					t.Errorf("add: %v", err)
				}
			}()
		}
		wg.Wait()
		require.Equal(t, 1, added, "round %d", round)
		require.Equal(t, 7, exist, "round %d", round)
		n, err := store.Count(ctx, &model.User{Name: name}, nil)
		require.NoError(t, err)
		require.EqualValues(t, 1, n, "round %d: one record", round)
	}
}
