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
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

// flakyInit fails its first fails runs, as a replica's does when another
// writes the same record at that moment.
type flakyInit struct{ fails, runs int }

func (f *flakyInit) Init(context.Context) error {
	f.runs++
	if f.runs <= f.fails {
		return errors.New("the object has been modified")
	}
	return nil
}

// Each init writes what it wants whoever wrote before, so one that lost a
// race with another replica starting is run again rather than ending the
// server.
func TestInitRunsAgainAfterLosingARace(t *testing.T) {
	quick := func(int) time.Duration { return time.Millisecond }
	first, flaky := &flakyInit{}, &flakyInit{fails: 2}
	assert.NoError(t, initData(context.Background(), []DataInit{first, flaky}, 5, quick))
	assert.Equal(t, 3, flaky.runs)
	assert.Equal(t, 3, first.runs, "the whole init runs again, in order")

	stuck := &flakyInit{fails: 100}
	err := initData(context.Background(), []DataInit{stuck}, 3, quick)
	assert.ErrorContains(t, err, "the object has been modified")
	assert.Equal(t, 3, stuck.runs)
}
