package server

import (
	"context"
	"io"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/alicebob/miniredis/v2"
	"github.com/soulteary/webhook/internal/flags"
	"github.com/stretchr/testify/require"
)

func TestRedisReadinessRecoversWhileLivenessStaysHealthy(t *testing.T) {
	redis := miniredis.RunT(t)
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	server := Launch(flags.AppFlags{RedisEnabled: true, RedisAddr: redis.Addr()}, listener.Addr().String(), listener)
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		require.NoError(t, server.Shutdown(ctx))
	})

	client := &http.Client{Timeout: 5 * time.Second}
	defer client.CloseIdleConnections()
	endpoint := "http://" + listener.Addr().String()
	status := func(path string) (int, string, error) {
		response, err := client.Get(endpoint + path)
		if err != nil {
			return 0, "", err
		}
		defer func() { _ = response.Body.Close() }()
		body, err := io.ReadAll(response.Body)
		return response.StatusCode, string(body), err
	}
	require.Eventually(t, func() bool {
		code, _, err := status("/livez")
		return err == nil && code == http.StatusOK
	}, 5*time.Second, 20*time.Millisecond)

	for _, tt := range []struct {
		name, redisError string
		wantReadiness    int
	}{
		{"ready", "", http.StatusOK},
		{"Redis temporarily unavailable", "LOADING test fixture temporarily unavailable", http.StatusServiceUnavailable},
		{"recovered", "", http.StatusOK},
	} {
		t.Run(tt.name, func(t *testing.T) {
			redis.SetError(tt.redisError)
			ready, body, err := status("/readyz")
			require.NoError(t, err)
			require.Equal(t, tt.wantReadiness, ready, body)
			live, body, err := status("/livez")
			require.NoError(t, err)
			require.Equal(t, http.StatusOK, live, body)
		})
	}
}
