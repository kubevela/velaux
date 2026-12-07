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
package ratelimit

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
)

func TestEachKeyHasItsOwnBucket(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	l := New(1, 3)
	l.now = func() time.Time { return now }
	for i := 0; i < 3; i++ {
		ok, _ := l.Allow("fionnuala")
		assert.True(t, ok, "the burst")
	}
	ok, wait := l.Allow("fionnuala")
	assert.False(t, ok, "past the burst")
	assert.Equal(t, time.Second, wait, "until one more is allowed")
	ok, _ = l.Allow("ciara")
	assert.True(t, ok, "another key is not held up")

	now = now.Add(time.Second)
	ok, _ = l.Allow("fionnuala")
	assert.True(t, ok, "a refused call takes nothing from the bucket")
}

func TestNoLimitAllowsEverything(t *testing.T) {
	l := New(0, 10)
	for i := 0; i < 1000; i++ {
		ok, _ := l.Allow("fionnuala")
		assert.True(t, ok)
	}
}

func TestIdleKeysAreForgotten(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	l := New(1, 1)
	l.now = func() time.Time { return now }
	for i := 0; i < 50; i++ {
		l.Allow(string(rune('a'+i%26)) + "-" + string(rune('a'+i/26)))
	}
	assert.Equal(t, 50, l.size())
	now = now.Add(idleFor + time.Second)
	l.Allow("late")
	assert.Equal(t, 1, l.size(), "only the key in use is kept")
}

func TestAKeyMayHaveItsOwnRate(t *testing.T) {
	now := time.Date(2026, 11, 24, 12, 0, 0, 0, time.UTC)
	l := New(1, 1)
	l.now = func() time.Time { return now }
	for i := 0; i < 5; i++ {
		ok, _ := l.AllowWith("ci-bot", 1, 5)
		assert.True(t, ok, "its own burst")
	}
	ok, _ := l.AllowWith("ci-bot", 1, 5)
	assert.False(t, ok)
	for i := 0; i < 100; i++ {
		ok, _ := l.AllowWith("loader", 0, 0)
		assert.True(t, ok, "a rate of 0 is no limit")
	}
	ok, _ = l.AllowWith("ci-bot", 100, 5)
	assert.True(t, ok, "a changed rate takes effect")
}

// size is how many keys l holds.
func (l *Limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.keys)
}
