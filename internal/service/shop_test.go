package service

import (
	"testing"
	"time"
)

func TestShopCacheTTL(t *testing.T) {
	for _, tc := range []struct {
		name         string
		found        bool
		base, window time.Duration
	}{
		{"shop", true, 30 * time.Minute, 5 * time.Minute},
		{"empty", false, 2 * time.Minute, 30 * time.Second},
	} {
		t.Run(tc.name, func(t *testing.T) {
			// 固定两次抽样结果，验证每次重新取值及区间两端，不依赖随机概率。
			offsets := []time.Duration{0, tc.window - time.Nanosecond}
			calls := 0
			draw := func(n time.Duration) time.Duration {
				if n != tc.window || calls >= len(offsets) {
					t.Fatalf("unexpected draw(%v) at call %d", n, calls+1)
				}
				calls++
				return offsets[calls-1]
			}
			for i, offset := range offsets {
				got := shopCacheTTL(tc.found, draw)
				if want := tc.base + offset; got != want || calls != i+1 {
					t.Fatalf("got TTL %v after %d draws, want %v after %d", got, calls, want, i+1)
				}
			}
		})
	}
}
