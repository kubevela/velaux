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
	"fmt"
	"sort"
	"sync"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// together runs each of n calls at once, and waits for them all.
func together(n int, call func(i int)) {
	var start, done sync.WaitGroup
	start.Add(1)
	for i := 0; i < n; i++ {
		done.Add(1)
		go func(i int) {
			defer done.Done()
			start.Wait()
			call(i)
		}(i)
	}
	start.Done()
	done.Wait()
}

// A provider that retries a create before the first answers still makes one
// user: the rest are told the user exists.
func TestAUserCreatedTwiceAtOnceIsOneUser(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	const calls = 6
	statuses := make([]int, calls)
	together(calls, func(i int) {
		_, err := svc.CreateUser(ctx, scimUserFrom(t, entraCreate))
		statuses[i], _ = scimStatus(err)
	})
	all, err := store.List(ctx, &model.User{}, &datastore.ListOptions{})
	require.NoError(t, err)
	var made []string
	for _, e := range all {
		if u := e.(*model.User); u.Provisioned {
			made = append(made, u.Name)
		}
	}
	assert.Len(t, made, 1, "one user")
	sort.Ints(statuses)
	for _, s := range statuses[1:] {
		assert.Equal(t, 409, s, "the rest are told it exists: %v", statuses)
	}
}

// Members added to one group by calls that arrive together are all kept.
func TestMembersAddedAtOnceAreAllKept(t *testing.T) {
	ctx := context.Background()
	svc, store := scimUsers(t)
	svc.GroupMappingService = &adminsGroup{}
	const members = 6
	for i := 0; i < members; i++ {
		require.NoError(t, store.Add(ctx, &model.User{Name: fmt.Sprintf("member-%d", i), Email: fmt.Sprintf("m%d@example.com", i), Provisioned: true}))
	}
	g, err := svc.CreateGroup(ctx, scimGroupFrom(t, `{"displayName":"authors"}`))
	require.NoError(t, err)
	together(members, func(i int) {
		_, err := svc.PatchGroup(ctx, g.ID, scimPatchFrom(t, fmt.Sprintf(`{"Operations":[{"op":"add","path":"members","value":[{"value":"member-%d"}]}]}`, i)))
		assert.NoError(t, err)
	})
	got, err := svc.GetGroup(ctx, g.ID, true)
	require.NoError(t, err)
	assert.Len(t, got.Members, members, "every member added")
	for i := 0; i < members; i++ {
		assert.Equal(t, []string{"authors"}, groupsOf(t, svc, fmt.Sprintf("member-%d", i)), "member-%d's own groups", i)
	}
}
