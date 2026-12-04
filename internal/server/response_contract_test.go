package server

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/soulteary/webhook/internal/flags"
	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

func TestStreamingResponseKeepsCommittedStatus(t *testing.T) {
	for _, tt := range []struct {
		name, output, body string
		err                error
		status             int
		flushed            bool
	}{
		{"completed stream", "ready", "ready", nil, http.StatusOK, false},
		{"failure before output", "", "Error occurred while executing the hook's stream command. Please check your logs for more details.", errors.New("fixture error"), http.StatusInternalServerError, false},
		{"timeout before output", "", "Hook execution timeout. Please check your logs for more details.", context.DeadlineExceeded, http.StatusRequestTimeout, false},
		{"request cancelled", "", "Hook execution cancelled. Please check your logs for more details.", context.Canceled, http.StatusRequestTimeout, false},
		{"failure after output", "partial", "partial", errors.New("fixture error"), http.StatusOK, true},
	} {
		t.Run(tt.name, func(t *testing.T) {
			executor := NewHookExecutorWithFunc(1, time.Second, func(_ context.Context, _ *hook.Hook, _ *hook.Request, w http.ResponseWriter) (string, error) {
				require.NotNil(t, w)
				if tt.output != "" {
					_, err := io.WriteString(w, tt.output)
					require.NoError(t, err)
				}
				return "", tt.err
			})
			req := httptest.NewRequest(http.MethodPost, "/hooks/stream", nil)
			writer := httptest.NewRecorder()
			executeHookWithResponse(writer, req, &hook.Hook{ID: "stream", StreamCommandOutput: true},
				&hook.Request{ID: "req", RawRequest: req}, executor, flags.AppFlags{}, "req", "stream")
			require.Equal(t, tt.status, writer.Code)
			require.Equal(t, tt.body, writer.Body.String())
			require.Equal(t, tt.flushed, writer.Flushed)
		})
	}
}

func TestCaptureResponseUsesConfiguredOutputPolicy(t *testing.T) {
	for _, tt := range []struct {
		name, wantBody string
		err            error
		showOnError    bool
		status         int
	}{
		{"success status", "fixture output", nil, false, http.StatusCreated},
		{"captured failure", "fixture output", errors.New("fixture error"), true, http.StatusInternalServerError},
		{"hidden failure", "Error occurred while executing the hook's command. Please check your logs for more details.", errors.New("fixture error"), false, http.StatusInternalServerError},
		{"deadline", "fixture output", context.DeadlineExceeded, true, http.StatusInternalServerError},
		{"cancelled", "fixture output", context.Canceled, true, http.StatusInternalServerError},
	} {
		t.Run(tt.name, func(t *testing.T) {
			executor := NewHookExecutorWithFunc(1, time.Second, func(_ context.Context, _ *hook.Hook, _ *hook.Request, w http.ResponseWriter) (string, error) {
				require.Nil(t, w)
				return "fixture output", tt.err
			})
			req := httptest.NewRequest(http.MethodPost, "/hooks/capture", nil)
			writer := httptest.NewRecorder()
			executeHookWithResponse(writer, req, &hook.Hook{
				ID: "capture", CaptureCommandOutput: true, CaptureCommandOutputOnError: tt.showOnError,
				SuccessHttpResponseCode: http.StatusCreated,
			}, &hook.Request{RawRequest: req}, executor, flags.AppFlags{}, "req", "capture")
			require.Equal(t, tt.status, writer.Code)
			require.Equal(t, tt.wantBody, writer.Body.String())
			require.Equal(t, "text/plain; charset=utf-8", writer.Header().Get("Content-Type"))
		})
	}
}

func TestAsyncRequestClonesNestedValuesAndHeaders(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/hooks/detach", nil)
	req.Header.Add("X-Job", "original")
	req.Header.Add("X-Job", "second")
	values := []string{"first", "second"}
	data := []byte("original")
	original := &hook.Request{
		RawRequest: req, Body: []byte("source"), ID: "req", ContentType: "application/json",
		Headers: map[string]interface{}{"X-Job": values}, Query: map[string]interface{}{"limit": 2},
		Payload: map[string]interface{}{"nested": []interface{}{map[string]interface{}{"data": data}, "text"}},
	}
	copy := cloneRequestForAsync(original)
	require.NotSame(t, original, copy)
	require.NotSame(t, req, copy.RawRequest)
	original.Body[0] = 'S'
	req.Header["X-Job"][0] = "modified"
	values[0] = "modified"
	original.Query["limit"] = 3
	data[0] = 'X'

	require.Equal(t, "source", string(copy.Body))
	require.Equal(t, []string{"original", "second"}, copy.RawRequest.Header.Values("X-Job"))
	require.Equal(t, []string{"first", "second"}, copy.Headers["X-Job"])
	require.Equal(t, 2, copy.Query["limit"])
	require.Equal(t, []interface{}{map[string]interface{}{"data": []byte("original")}, "text"}, copy.Payload["nested"])
	require.Nil(t, cloneRequestForAsync(nil))
}
