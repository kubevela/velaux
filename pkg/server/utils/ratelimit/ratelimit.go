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
// Package ratelimit limits how often each caller, by key, may do something.
package ratelimit

import (
	"sync"
	"time"

	"golang.org/x/time/rate"
)

// idleFor is how long a key goes unused before it is forgotten; its bucket is full by then.
const idleFor = 10 * time.Minute

// Limiter is a token bucket per key, refilled at a steady rate up to a burst.
// A nil Limiter allows everything.
type Limiter struct {
	every rate.Limit
	burst int
	now   func() time.Time

	mu        sync.Mutex
	keys      map[string]*entry
	lastSweep time.Time
}

type entry struct {
	lim  *rate.Limiter
	used time.Time
}

// New is a Limiter allowing each key perSecond calls a second, in bursts of
// up to burst; nil, allowing everything, when perSecond is not above zero.
func New(perSecond float64, burst int) *Limiter {
	if perSecond <= 0 {
		return nil
	}
	if burst < 1 {
		burst = 1
	}
	return &Limiter{every: rate.Limit(perSecond), burst: burst, now: time.Now, keys: map[string]*entry{}}
}

// Unlimited is a Limiter that allows every key everything, except keys held
// to a rate of their own with AllowWith.
func Unlimited() *Limiter {
	return &Limiter{every: rate.Inf, burst: 1, now: time.Now, keys: map[string]*entry{}}
}

// Allow is whether key may make a call now, and if not, how long until it may.
func (l *Limiter) Allow(key string) (bool, time.Duration) {
	if l == nil {
		return true, 0
	}
	return l.allow(key, l.every, l.burst)
}

// AllowWith is Allow for a key with a rate of its own: perSecond calls a
// second in bursts of up to burst; a perSecond of 0 is no limit.
func (l *Limiter) AllowWith(key string, perSecond float64, burst int) (bool, time.Duration) {
	if l == nil || perSecond <= 0 {
		return true, 0
	}
	return l.allow(key, rate.Limit(perSecond), max(burst, 1))
}

func (l *Limiter) allow(key string, every rate.Limit, burst int) (bool, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if now.Sub(l.lastSweep) >= time.Minute {
		for k, e := range l.keys {
			if now.Sub(e.used) > idleFor {
				delete(l.keys, k)
			}
		}
		l.lastSweep = now
	}
	// A key whose limit has changed starts again, with a full bucket.
	e, ok := l.keys[key]
	if !ok || e.lim.Limit() != every || e.lim.Burst() != burst {
		e = &entry{lim: rate.NewLimiter(every, burst)}
		l.keys[key] = e
	}
	e.used = now
	r := e.lim.ReserveN(now, 1)
	if wait := r.DelayFrom(now); wait > 0 {
		r.CancelAt(now)
		return false, wait
	}
	return true, 0
}

func (l *Limiter) size() int {
	l.mu.Lock()
	defer l.mu.Unlock()
	return len(l.keys)
}
