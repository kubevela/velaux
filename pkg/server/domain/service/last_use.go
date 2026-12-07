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
	"sync"
	"time"

	"k8s.io/klog/v2"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// usesRecorded is the last use this replica recorded of each credential, by
// store and LastUse name, so a credential used again within the interval
// costs no read.
var usesRecorded sync.Map

// useKey names a credential's LastUse record in one store.
type useKey struct {
	store datastore.DataStore
	name  string
}

// recordUse records that the credential of kind and id was used by by, at
// most once every interval unless by changes. It writes only the
// credential's LastUse record, never the credential's own.
func recordUse(ctx context.Context, store datastore.DataStore, kind, id, by string, interval time.Duration) {
	now := time.Now()
	name := model.LastUseName(kind, id)
	key := useKey{store: store, name: name}
	if seen, ok := usesRecorded.Load(key); ok {
		if last := seen.(model.LastUse); now.Sub(last.At) <= interval && last.By == by {
			return
		}
	}
	defer usesRecorded.Store(key, model.LastUse{At: now, By: by})
	use := &model.LastUse{Name: name}
	err := store.Get(ctx, use)
	switch {
	case errors.Is(err, datastore.ErrRecordNotExist):
		use.Kind, use.ID, use.At, use.By = kind, id, now, by
		err = store.Add(ctx, use)
		if errors.Is(err, datastore.ErrRecordExist) {
			// Another replica recorded the same use first.
			err = nil
		}
	case err == nil:
		if now.Sub(use.At) <= interval && use.By == by {
			return
		}
		use.At, use.By = now, by
		err = store.Put(ctx, use)
	}
	if err != nil {
		klog.Warningf("recording the use of %s %s: %s", kind, id, err.Error())
	}
}

// lastUses is the last use of every credential of kind, by ID.
func lastUses(ctx context.Context, store datastore.DataStore, kind string) map[string]model.LastUse {
	uses := map[string]model.LastUse{}
	entities, err := store.List(ctx, &model.LastUse{Kind: kind}, nil)
	if err != nil {
		klog.Warningf("reading when each %s was last used: %s", kind, err.Error())
		return uses
	}
	for _, e := range entities {
		use := e.(*model.LastUse)
		uses[use.ID] = *use
	}
	return uses
}

// lastUse is the last use of one credential, empty if it has none.
func lastUse(ctx context.Context, store datastore.DataStore, kind, id string) model.LastUse {
	use := &model.LastUse{Name: model.LastUseName(kind, id)}
	if err := store.Get(ctx, use); err != nil {
		return model.LastUse{}
	}
	return *use
}

// forgetUse removes a deleted credential's LastUse record.
func forgetUse(ctx context.Context, store datastore.DataStore, kind, id string) {
	usesRecorded.Delete(useKey{store: store, name: model.LastUseName(kind, id)})
	if err := store.Delete(ctx, &model.LastUse{Name: model.LastUseName(kind, id)}); err != nil && !errors.Is(err, datastore.ErrRecordNotExist) {
		klog.Warningf("removing the last use of %s %s: %s", kind, id, err.Error())
	}
}
