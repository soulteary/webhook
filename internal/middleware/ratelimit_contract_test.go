package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/alicebob/miniredis/v2"
	"github.com/stretchr/testify/require"
)

func TestRedisMiddlewareKeepsIPQuotaSeparateFromGlobalQuota(t *testing.T) {
	server := miniredis.RunT(t)
	limiter := newRedisCompatibilityLimiter(t, RateLimitConfig{
		Enabled: true, RPS: 2, Burst: 2, PerIPRPS: 1, PerIPBurst: 1,
		RedisEnabled: true, RedisAddr: server.Addr(), WindowSeconds: 1,
	})
	handler := limiter.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusNoContent)
	}))
	send := func(addr string) *httptest.ResponseRecorder {
		req := httptest.NewRequest(http.MethodPost, "/hooks/fixture", nil)
		req.RemoteAddr = addr
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		return rec
	}

	first := send("192.0.2.1:4000")
	require.Equal(t, http.StatusNoContent, first.Code)
	require.Equal(t, "0", first.Header().Get("X-RateLimit-Remaining"))
	sameIP := send("192.0.2.1:4001")
	require.Equal(t, http.StatusTooManyRequests, sameIP.Code)
	require.NotEmpty(t, sameIP.Header().Get("Retry-After"))
	require.Equal(t, "0", sameIP.Header().Get("X-RateLimit-Remaining"))
	require.Equal(t, http.StatusNoContent, send("192.0.2.2:4000").Code)
	global := send("192.0.2.3:4000")
	require.Equal(t, http.StatusTooManyRequests, global.Code)
	require.NotEmpty(t, global.Header().Get("Retry-After"))
	require.Empty(t, global.Header().Get("X-RateLimit-Remaining"))
}
