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
	"crypto/rand"
	"encoding/hex"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
)

// newUserID is a name no user holds yet for a user VelaUX makes on someone
// else's word: prefix and 12 random hex digits. A name is a key, so it says
// nothing of the person; who they are is kept in the alias and their details.
func newUserID(ctx context.Context, store datastore.DataStore, prefix string) (string, error) {
	for {
		b := make([]byte, 6)
		if _, err := rand.Read(b); err != nil {
			return "", err
		}
		name := prefix + hex.EncodeToString(b)
		taken, err := store.IsExist(ctx, &model.User{Name: name})
		if err != nil {
			return "", err
		}
		if !taken {
			return name, nil
		}
	}
}
