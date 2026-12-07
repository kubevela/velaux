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

package datastore_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/kubevela/velaux/pkg/server/domain/model"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/mysql"
	"github.com/kubevela/velaux/pkg/server/infrastructure/datastore/postgres"
)

// Leases and claims rest on Add letting one of several adds of a key in.
var _ = Describe("Adds of one key at once", func() {
	DescribeTable("let one in and find the rest there",
		func(start func() (datastore.DataStore, error)) {
			ds, err := start()
			Expect(err).ToNot(HaveOccurred())
			ctx := context.TODO()
			for round := 0; round < 10; round++ {
				name := fmt.Sprintf("add-race-%d-%d", time.Now().UnixNano(), round)
				var wg sync.WaitGroup
				var mu sync.Mutex
				added, exist := 0, 0
				for i := 0; i < 8; i++ {
					wg.Add(1)
					go func() {
						defer GinkgoRecover()
						defer wg.Done()
						err := ds.Add(ctx, &model.Lease{Name: name, Token: fmt.Sprint(i), ExpiresAt: time.Now().Add(time.Minute)})
						mu.Lock()
						defer mu.Unlock()
						if err == nil {
							added++
							return
						}
						Expect(errors.Is(err, datastore.ErrRecordExist)).To(BeTrue(), "%v", err)
						exist++
					}()
				}
				wg.Wait()
				Expect(added).To(Equal(1))
				Expect(exist).To(Equal(7))
				Expect(ds.Delete(ctx, &model.Lease{Name: name})).To(Succeed())
			}
		},
		Entry("mysql", func() (datastore.DataStore, error) {
			return mysql.New(context.TODO(), datastore.Config{URL: mysqlTestURL, Database: "kubevela"})
		}),
		Entry("postgres", func() (datastore.DataStore, error) {
			return postgres.New(context.TODO(), datastore.Config{URL: postgresTestURL, Database: "kubevela"})
		}),
	)
})

// A claim that never ends is kept by every store.
var _ = Describe("A lease that never ends", func() {
	DescribeTable("is kept",
		func(start func() (datastore.DataStore, error)) {
			ds, err := start()
			Expect(err).ToNot(HaveOccurred())
			ctx := context.TODO()
			never := time.Date(9999, time.January, 1, 0, 0, 0, 0, time.UTC)
			name := fmt.Sprintf("never-%d", time.Now().UnixNano())
			Expect(ds.Add(ctx, &model.Lease{Name: name, Token: "t", ExpiresAt: never})).To(Succeed())
			got := &model.Lease{Name: name}
			Expect(ds.Get(ctx, got)).To(Succeed())
			Expect(got.ExpiresAt.Equal(never)).To(BeTrue(), "%s", got.ExpiresAt)
			Expect(ds.Delete(ctx, got)).To(Succeed())
		},
		Entry("mysql", func() (datastore.DataStore, error) {
			return mysql.New(context.TODO(), datastore.Config{URL: mysqlTestURL, Database: "kubevela"})
		}),
		Entry("postgres", func() (datastore.DataStore, error) {
			return postgres.New(context.TODO(), datastore.Config{URL: postgresTestURL, Database: "kubevela"})
		}),
	)
})
