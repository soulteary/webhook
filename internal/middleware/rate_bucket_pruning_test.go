package middleware

import (
	"strconv"
	"testing"

	"github.com/stretchr/testify/require"
	"golang.org/x/time/rate"
)

func TestBucketPruningOnlyReducesAnOversizedMap(t *testing.T) {
	for _, largeMap := range []string{"IP", "hook"} {
		t.Run(largeMap, func(t *testing.T) {
			current := rate.NewLimiter(1, 1)
			sparse := map[string]*rate.Limiter{"active": current}
			large := make(map[string]*rate.Limiter, 1001)
			for i := range 1001 {
				large[strconv.Itoa(i)] = rate.NewLimiter(1, 1)
			}
			limiter := &RateLimiter{ipLimiters: large, hookLimiters: sparse}
			if largeMap == "hook" {
				limiter.ipLimiters, limiter.hookLimiters = sparse, large
			}

			limiter.pruneBuckets()
			require.NotEmpty(t, large)
			require.LessOrEqual(t, len(large), 1000)
			require.Len(t, sparse, 1)
			require.Same(t, current, sparse["active"])
		})
	}
}
