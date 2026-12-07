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

package app

import (
	"errors"
	"os"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestAwaitShutdown(t *testing.T) {
	t.Run("a signal stops the server and waits for it", func(t *testing.T) {
		term, errs, stopped := make(chan os.Signal, 1), make(chan error, 1), make(chan struct{})
		cancelled := false
		cancel := func() {
			cancelled = true
			close(stopped)
		}
		term <- syscall.SIGTERM
		assert.NoError(t, awaitShutdown(term, errs, cancel, stopped, time.Minute))
		assert.True(t, cancelled)
	})

	t.Run("a server that will not stop is left after the grace period", func(t *testing.T) {
		term, errs, stopped := make(chan os.Signal, 1), make(chan error, 1), make(chan struct{})
		term <- syscall.SIGTERM
		start := time.Now()
		assert.NoError(t, awaitShutdown(term, errs, func() {}, stopped, 10*time.Millisecond))
		assert.Less(t, time.Since(start), time.Second)
	})

	t.Run("an error from the server is returned", func(t *testing.T) {
		term, errs, stopped := make(chan os.Signal, 1), make(chan error, 1), make(chan struct{})
		errs <- errors.New("boom")
		assert.EqualError(t, awaitShutdown(term, errs, func() {}, stopped, time.Minute), "boom")
	})
}
