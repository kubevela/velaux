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
	"math/rand"
	"strings"
	"time"

	utilrand "k8s.io/apimachinery/pkg/util/rand"
	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// errLeaseBusy is a lease still held by another when the wait for it ran out.
var errLeaseBusy = errors.New("another replica is doing this; try again shortly")

// leaseTimes is how long a lease lasts and how long to wait for it.
type leaseTimes struct {
	ttl, wait time.Duration
}

// defaultLease suits work of a few store writes.
var defaultLease = leaseTimes{ttl: 30 * time.Second, wait: 20 * time.Second}

// takeoverInfix names the record that claims the right to clear one ended
// lease, keyed by its token, so one replica clears it.
const takeoverInfix = "-takeover-"

// holdLease waits for the lease name in store, held by one caller at a time
// across every replica sharing store. It answers a context that ends before
// the lease does, for the work to run under, and the release; errLeaseBusy
// if the wait ran out first. A lease whose holder never released it is taken
// over once it ends.
func holdLease(ctx context.Context, store datastore.DataStore, name string, times leaseTimes) (context.Context, func(), error) {
	token := utilrand.String(16)
	waitUntil := time.Now().Add(times.wait)
	for {
		expires := time.Now().Add(times.ttl)
		err := store.Add(ctx, &model.Lease{Name: name, Token: token, ExpiresAt: expires})
		if err == nil {
			// Work stops well before the lease ends, so it is never taken
			// over while its holder is still writing.
			held, cancel := context.WithDeadline(ctx, expires.Add(-times.ttl/3))
			return held, func() {
				cancel()
				releaseLease(context.WithoutCancel(ctx), store, name, token)
			}, nil
		}
		if !errors.Is(err, datastore.ErrRecordExist) {
			return nil, nil, err
		}
		if err := takeOverEnded(ctx, store, name); err != nil {
			return nil, nil, err
		}
		if time.Now().After(waitUntil) {
			return nil, nil, errLeaseBusy
		}
		select {
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		case <-time.After(time.Duration(20+rand.Intn(60)) * time.Millisecond): // #nosec G404 -- jitter only
		}
	}
}

// takeOverEnded clears the lease name if it has ended, once: of the replicas
// that see it ended, the one that adds the claim on its token clears it.
func takeOverEnded(ctx context.Context, store datastore.DataStore, name string) error {
	held := &model.Lease{Name: name}
	if err := store.Get(ctx, held); err != nil {
		if errors.Is(err, datastore.ErrRecordNotExist) {
			return nil
		}
		return err
	}
	if time.Now().Before(held.ExpiresAt) {
		return nil
	}
	claim := &model.Lease{Name: name + takeoverInfix + held.Token, Token: held.Token, ExpiresAt: time.Now().Add(time.Hour)}
	if err := store.Add(ctx, claim); err != nil {
		if errors.Is(err, datastore.ErrRecordExist) {
			return nil
		}
		return err
	}
	klog.Warningf("lease %s ended without its holder releasing it; taking it over", name)
	again := &model.Lease{Name: name}
	if err := store.Get(ctx, again); err != nil || again.Token != held.Token {
		return nil
	}
	if err := store.Delete(ctx, again); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
		return err
	}
	clearClaims(ctx, store)
	return nil
}

// clearClaims deletes takeover claims that have ended. A claim outlives the
// lease it cleared by long enough that no replica still acts on that lease.
func clearClaims(ctx context.Context, store datastore.DataStore) {
	all, err := store.List(ctx, &model.Lease{}, nil)
	if err != nil {
		return
	}
	for _, e := range all {
		if l := e.(*model.Lease); strings.Contains(l.Name, takeoverInfix) && time.Now().After(l.ExpiresAt) {
			_ = store.Delete(ctx, l)
		}
	}
}

// releaseLease deletes the lease name if token still holds it.
func releaseLease(ctx context.Context, store datastore.DataStore, name, token string) {
	held := &model.Lease{Name: name}
	if err := store.Get(ctx, held); err != nil || held.Token != token {
		return
	}
	if err := store.Delete(ctx, held); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
		klog.Errorf("releasing lease %s: %s", name, err.Error())
	}
}
