package ratelimit

import (
	"fmt"
	"testing"
)

func BenchmarkAllow(b *testing.B) {
	l := New(1e9, 1e9)
	keys := make([]string, 10000)
	for i := range keys {
		keys[i] = fmt.Sprintf("user-%d", i)
	}
	b.ReportAllocs()
	b.RunParallel(func(pb *testing.PB) {
		i := 0
		for pb.Next() {
			l.Allow(keys[i%len(keys)])
			i++
		}
	})
}
