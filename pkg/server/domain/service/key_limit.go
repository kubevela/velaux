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
	"sync/atomic"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

type keyLimitKey struct{}

// KeyLimitHeader carries the token a Global Portal signs naming the
// permission sets the call it forwards is held to.
const KeyLimitHeader = "X-VelaUX-Limit"

// KeyLimit is the permission sets, and the key's own rules, a call made with a
// personal or service key, or a CI token, is held to, and whether a
// permission check has allowed it.
type KeyLimit struct {
	Sets   []string
	Rules  []model.PermissionRule
	passed atomic.Bool
}

// WithKeyLimit holds the call on ctx to sets and rules.
func WithKeyLimit(ctx context.Context, sets []string, rules []model.PermissionRule) context.Context {
	return context.WithValue(ctx, keyLimitKey{}, &KeyLimit{Sets: sets, Rules: rules})
}

// KeyLimitFrom is the limit the call on ctx is held to, or nil.
func KeyLimitFrom(ctx context.Context) *KeyLimit {
	l, _ := ctx.Value(keyLimitKey{}).(*KeyLimit)
	return l
}

type keyCreatorKey struct{}

// WithKeyCreator holds the call on ctx, made with a personal or service key,
// to what creator, who made the key, may do too.
func WithKeyCreator(ctx context.Context, creator string) context.Context {
	return context.WithValue(ctx, keyCreatorKey{}, creator)
}

// KeyCreatorFrom is who made the key the call on ctx is made with, or "".
func KeyCreatorFrom(ctx context.Context) string {
	c, _ := ctx.Value(keyCreatorKey{}).(string)
	return c
}

// ReachesHubs is whether anything the limit allows is done on a hub: sets
// that only manage a Global Portal's hubs allow nothing there.
func (l *KeyLimit) ReachesHubs() bool {
	if l == nil || len(l.Rules) > 0 {
		return true
	}
	for _, s := range l.Sets {
		if !hubManagementSets[s] {
			return true
		}
	}
	return false
}

// Passed is whether a permission check has allowed the call.
func (l *KeyLimit) Passed() bool {
	return l != nil && l.passed.Load()
}

// Pass records that a permission check allowed the call.
func (l *KeyLimit) Pass() {
	l.passed.Store(true)
}

// withinKeySets is whether one of limit's sets, or its own rules, each taken
// alone in every project, allows ra. A set that no longer exists allows nothing.
func withinKeySets(ctx context.Context, store datastore.DataStore, limit *KeyLimit, ra *RequestResourceAction) (bool, error) {
	if len(limit.Rules) > 0 && ra.Match(setPermissions(&model.PermissionSet{Rules: limit.Rules}, model.AllProjects)) {
		return true, nil
	}
	for _, name := range limit.Sets {
		set := builtInSet(name)
		if set == nil {
			set = &model.PermissionSet{Name: name}
			if err := store.Get(ctx, set); err != nil {
				if errors.Is(err, datastore.ErrRecordNotExist) {
					continue
				}
				return false, err
			}
		}
		if ra.Match(setPermissions(set, model.AllProjects)) {
			return true, nil
		}
	}
	return false, nil
}
