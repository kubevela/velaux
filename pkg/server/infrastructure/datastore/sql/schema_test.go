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

package sql

import (
	"sync"
	"testing"

	"gorm.io/gorm/schema"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/sqlnamer"
)

// Every model a SQL store keeps has a column type for each field it stores,
// and no relations, so migrating a MySQL or Postgres store never stops on one.
// A slice, map or struct field needs gorm:"serializer:json".
func TestEveryModelHasASQLSchema(t *testing.T) {
	for name, m := range model.GetRegisterModels() {
		s, err := schema.Parse(m, &sync.Map{}, sqlnamer.SQLNamer{})
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		for _, f := range s.Fields {
			if f.DBName != "" && !f.IgnoreMigration && f.DataType == "" {
				t.Errorf("%s.%s has no column type", name, f.Name)
			}
		}
		for rel := range s.Relationships.Relations {
			t.Errorf("%s.%s is a relation", name, rel)
		}
	}
}
