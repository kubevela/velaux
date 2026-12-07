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
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	apisv1 "github.com/kubevela/velaux/pkg/server/interfaces/api/dto/v1"
	"github.com/kubevela/velaux/pkg/server/utils/bcode"
)

// Holders of one lease take turns, as replicas sharing a store would: each
// reads a counter and writes it back one higher, and none is lost.
func TestALeaseIsHeldByOneAtATime(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.SystemInfo{InstallID: "count", DexUserDefaultPlatformRoles: []string{"0"}}))
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			held, release, err := holdLease(ctx, store, "count", leaseTimes{ttl: 5 * time.Second, wait: 5 * time.Second})
			if !assert.NoError(t, err) {
				return
			}
			defer release()
			c := &model.SystemInfo{InstallID: "count"}
			require.NoError(t, store.Get(held, c))
			n, _ := strconv.Atoi(c.DexUserDefaultPlatformRoles[0])
			time.Sleep(time.Millisecond)
			c.DexUserDefaultPlatformRoles = []string{strconv.Itoa(n + 1)}
			require.NoError(t, store.Put(held, c))
		}()
	}
	wg.Wait()
	c := &model.SystemInfo{InstallID: "count"}
	require.NoError(t, store.Get(ctx, c))
	assert.Equal(t, []string{"10"}, c.DexUserDefaultPlatformRoles)
}

// A lease whose holder has gone is taken over once it ends; one that has
// not ended keeps others waiting, and they give up when their wait is out.
func TestALeaseEndsWithoutItsHolder(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.Lease{Name: "scim", Token: "gone", ExpiresAt: time.Now().Add(time.Hour)}))
	_, _, err := holdLease(ctx, store, "scim", leaseTimes{ttl: time.Second, wait: 200 * time.Millisecond})
	assert.ErrorIs(t, err, errLeaseBusy)

	stale := &model.Lease{Name: "scim"}
	require.NoError(t, store.Get(ctx, stale))
	stale.ExpiresAt = time.Now().Add(-time.Second)
	require.NoError(t, store.Put(ctx, stale))
	_, release, err := holdLease(ctx, store, "scim", leaseTimes{ttl: time.Second, wait: time.Second})
	require.NoError(t, err, "taken over")
	release()
	_, release, err = holdLease(ctx, store, "scim", leaseTimes{ttl: time.Second, wait: 200 * time.Millisecond})
	require.NoError(t, err, "and given back")
	release()
}

// Releasing a lease taken over since leaves the new holder's alone, and the
// held context ends before the lease does.
func TestALeaseIsReleasedOnlyByItsHolder(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	held, release, err := holdLease(ctx, store, "scim", leaseTimes{ttl: time.Second, wait: time.Second})
	require.NoError(t, err)
	deadline, ok := held.Deadline()
	require.True(t, ok)
	l := &model.Lease{Name: "scim"}
	require.NoError(t, store.Get(ctx, l))
	assert.True(t, deadline.Before(l.ExpiresAt), "work stops before the lease ends")

	l.Token, l.ExpiresAt = "someone-else", time.Now().Add(time.Hour)
	require.NoError(t, store.Put(ctx, l))
	release()
	got := &model.Lease{Name: "scim"}
	require.NoError(t, store.Get(ctx, got))
	assert.Equal(t, "someone-else", got.Token)
}

// SCIM's writes take turns with every replica's: while another holds the
// turn, a write waits, then asks the provider to try again.
func TestSCIMWritesTakeTurnsAcrossReplicas(t *testing.T) {
	ctx := context.Background()
	s, store := scimUsers(t)
	s.lease = leaseTimes{ttl: time.Second, wait: 100 * time.Millisecond}
	require.NoError(t, store.Add(ctx, &model.Lease{Name: scimLease, Token: "other-replica", ExpiresAt: time.Now().Add(time.Minute)}))
	_, err := s.CreateUser(ctx, apisv1.ScimUser{UserName: "kilgore", Emails: []apisv1.ScimEmail{{Value: "kilgore@example.com", Primary: true}}})
	assert.Equal(t, bcode.ErrScimBusy, err)
	_, err = s.CreateGroup(ctx, apisv1.ScimGroup{DisplayName: "authors"})
	assert.Equal(t, bcode.ErrScimBusy, err)

	require.NoError(t, store.Delete(ctx, &model.Lease{Name: scimLease}))
	_, err = s.CreateUser(ctx, apisv1.ScimUser{UserName: "kilgore", Emails: []apisv1.ScimEmail{{Value: "kilgore@example.com", Primary: true}}})
	require.NoError(t, err)
	exists, err := store.IsExist(ctx, &model.Lease{Name: scimLease})
	require.NoError(t, err)
	assert.False(t, exists, "the turn is given back")
}

// slowReads is a store whose reads of a key take a moment, so rotations that
// start together all read it before any writes, as replicas would.
type slowReads struct{ datastore.DataStore }

func (s slowReads) Get(ctx context.Context, e datastore.Entity) error {
	err := s.DataStore.Get(ctx, e)
	if _, ok := e.(*model.ServiceKey); ok {
		time.Sleep(20 * time.Millisecond)
	}
	return err
}

// A key rotated from several replicas at once gets one successor.
func TestAKeyRotatedOnManyReplicasAtOnceHasOneSuccessor(t *testing.T) {
	ctx := context.Background()
	svc, store := serviceKeys(t)
	require.NoError(t, store.Add(ctx, &model.User{Name: "admin"}))
	made, err := svc.CreateServiceKey(ctx, "admin", apisv1.CreateServiceKeyRequest{Name: "ci", Scope: model.ServiceKeyScopePersonal, Permissions: []string{model.KeyReadApplications}})
	require.NoError(t, err)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var rotated, refused int
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			replica := &serviceKeyServiceImpl{Store: slowReads{store}}
			_, err := replica.RotateServiceKey(ctx, made.ID)
			mu.Lock()
			defer mu.Unlock()
			if err == nil {
				rotated++
			} else if assert.Equal(t, bcode.ErrServiceKeyRotated, err) {
				refused++
			}
		}()
	}
	wg.Wait()
	assert.Equal(t, 1, rotated)
	assert.Equal(t, 5, refused)
	keys, err := svc.ListServiceKeys(ctx)
	require.NoError(t, err)
	assert.Len(t, keys.Keys, 2, "the key and one successor")
}

// slowLists is a store whose lists take a moment, so replicas reading a fresh
// install together all find it empty.
type slowLists struct{ datastore.DataStore }

func (s slowLists) List(ctx context.Context, q datastore.Entity, o *datastore.ListOptions) ([]datastore.Entity, error) {
	out, err := s.DataStore.List(ctx, q, o)
	time.Sleep(20 * time.Millisecond)
	return out, err
}

// Replicas reading a fresh install at once agree on one install, and leave
// one record of it.
func TestReplicasStartingTogetherMakeOneInstall(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	var wg sync.WaitGroup
	ids := make([]string, 6)
	for i := range ids {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			info, err := systemInfoServiceImpl{Store: slowLists{store}}.Get(ctx)
			if assert.NoError(t, err) {
				ids[i] = info.InstallID
			}
		}(i)
	}
	wg.Wait()
	for _, id := range ids {
		assert.Equal(t, ids[0], id)
	}
	n, err := store.Count(ctx, &model.SystemInfo{}, nil)
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}

// staleFirstList is a store whose first list of installs comes back empty,
// as a replica's would if it read before another's install was added.
type staleFirstList struct {
	datastore.DataStore
	listed *bool
}

func (s staleFirstList) List(ctx context.Context, q datastore.Entity, o *datastore.ListOptions) ([]datastore.Entity, error) {
	if _, ok := q.(*model.SystemInfo); ok && !*s.listed {
		*s.listed = true
		return nil, nil
	}
	return s.DataStore.List(ctx, q, o)
}

// An install another replica claimed and made, and may have answered with
// already, is the one kept, whatever its ID.
func TestTheFirstInstallMadeIsKept(t *testing.T) {
	ctx := context.Background()
	_, store := serviceKeys(t)
	first := "zzzzzzzzzzzzzzzz"
	require.NoError(t, store.Add(ctx, &model.Lease{Name: installClaim, Token: first}))
	require.NoError(t, store.Add(ctx, &model.SystemInfo{InstallID: first}))
	listed := false
	info, err := systemInfoServiceImpl{Store: staleFirstList{store, &listed}}.Get(ctx)
	require.NoError(t, err)
	assert.Equal(t, first, info.InstallID)
	n, err := store.Count(ctx, &model.SystemInfo{}, nil)
	require.NoError(t, err)
	assert.EqualValues(t, 1, n)
}
