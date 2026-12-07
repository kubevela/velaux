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
	"errors"

	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// errMutFaulty is what mutFaultyStore fails with.
var errMutFaulty = errors.New("the store is unreachable")

// mutFaultyStore is a store whose calls fail for the tables in fail, keyed by
// the call's name ("Get", "List", "Add", "Put", "Delete", "IsExist").
type mutFaultyStore struct {
	datastore.DataStore
	fail map[string]map[string]bool
}

func mutFaulty(store datastore.DataStore, call string, entities ...datastore.Entity) *mutFaultyStore {
	tables := map[string]bool{}
	for _, e := range entities {
		tables[e.TableName()] = true
	}
	return &mutFaultyStore{DataStore: store, fail: map[string]map[string]bool{call: tables}}
}

func (m *mutFaultyStore) fails(call string, e datastore.Entity) bool {
	return m.fail[call][e.TableName()]
}

func (m *mutFaultyStore) Get(ctx context.Context, e datastore.Entity) error {
	if m.fails("Get", e) {
		return errMutFaulty
	}
	return m.DataStore.Get(ctx, e)
}

func (m *mutFaultyStore) List(ctx context.Context, e datastore.Entity, op *datastore.ListOptions) ([]datastore.Entity, error) {
	if m.fails("List", e) {
		return nil, errMutFaulty
	}
	return m.DataStore.List(ctx, e, op)
}

func (m *mutFaultyStore) Add(ctx context.Context, e datastore.Entity) error {
	if m.fails("Add", e) {
		return errMutFaulty
	}
	return m.DataStore.Add(ctx, e)
}

func (m *mutFaultyStore) Put(ctx context.Context, e datastore.Entity) error {
	if m.fails("Put", e) {
		return errMutFaulty
	}
	return m.DataStore.Put(ctx, e)
}

func (m *mutFaultyStore) Delete(ctx context.Context, e datastore.Entity) error {
	if m.fails("Delete", e) {
		return errMutFaulty
	}
	return m.DataStore.Delete(ctx, e)
}

func (m *mutFaultyStore) IsExist(ctx context.Context, e datastore.Entity) (bool, error) {
	if m.fails("IsExist", e) {
		return false, errMutFaulty
	}
	return m.DataStore.IsExist(ctx, e)
}
