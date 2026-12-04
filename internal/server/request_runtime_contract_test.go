package server

import (
	"bytes"
	"context"
	"encoding/json"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/soulteary/webhook/internal/flags"
	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

func TestParseBodyWithAConfiguredMediaType(t *testing.T) {
	r := httptest.NewRequest(http.MethodPost, "/hooks/fixture?mode=example", strings.NewReader(`{"size":42}`))
	r.Header.Set("Content-Type", "text/plain")
	req := &hook.Request{}
	h := &hook.Hook{IncomingPayloadContentType: "application/json"}
	require.NoError(t, parseRequestBody(httptest.NewRecorder(), r, req, h, flags.AppFlags{}, "fixture", "example"))
	require.Equal(t, map[string]interface{}{"size": json.Number("42")}, req.Payload)
	require.Equal(t, "example", req.Query["mode"])
}

func TestMultipartJSONUsesTheConfiguredFieldAndSkipsAMalformedPart(t *testing.T) {
	for _, input := range []struct {
		name, data string
		expected   map[string]interface{}
	}{
		{"valid", `{"item":"hello"}`, map[string]interface{}{"document": map[string]interface{}{"item": "hello"}}},
		{"malformed", `not json`, nil},
	} {
		t.Run(input.name, func(t *testing.T) {
			var raw bytes.Buffer
			form := multipart.NewWriter(&raw)
			part, err := form.CreateFormFile("document", "document.json")
			require.NoError(t, err)
			_, err = part.Write([]byte(input.data))
			require.NoError(t, err)
			require.NoError(t, form.Close())
			r := httptest.NewRequest(http.MethodPost, "/hooks/fixture", &raw)
			r.Header.Set("Content-Type", form.FormDataContentType())
			req := &hook.Request{}
			h := &hook.Hook{JSONStringParameters: []hook.Argument{{Source: hook.SourcePayload, Name: "document"}}}
			require.NoError(t, parseRequestBody(httptest.NewRecorder(), r, req, h, flags.AppFlags{}, "fixture", "example"))
			require.Equal(t, input.expected, req.Payload)
		})
	}
}

func TestHookHandlerRejectsWorkAfterShutdownBegins(t *testing.T) {
	app := &Server{shutdown: true}
	handler := createHookHandler(flags.AppFlags{}, app)
	recorder := httptest.NewRecorder()
	handler(recorder, httptest.NewRequest(http.MethodPost, "/hooks/fixture", nil))
	require.Equal(t, http.StatusServiceUnavailable, recorder.Code)
	require.Contains(t, recorder.Body.String(), "shutting down")
}

func TestCommandArgumentBudgetRejectsWorkBeforeExecution(t *testing.T) {
	command, err := os.Executable()
	require.NoError(t, err)
	h := &hook.Hook{ID: "fixture", ExecuteCommand: command,
		PassArgumentsToCommand: []hook.Argument{{Source: hook.SourceString, Name: "-test.run=^$"}}}
	output, err := handleHook(t.Context(), h, &hook.Request{ID: "request"}, nil, flags.AppFlags{MaxArgsCount: 1})
	require.ErrorContains(t, err, "too many arguments")
	require.Empty(t, output)
}

func TestCapturingCommandReturnsOutputWrittenBeforeCancellation(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture uses Unix process groups")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.sh")
	ready := filepath.Join(dir, "started")
	script := "#!/bin/sh\nprintf 'captured output'\n: > started\nexec sleep 20\n"
	require.NoError(t, os.WriteFile(path, []byte(script), 0o700))
	h := &hook.Hook{ID: "fixture", ExecuteCommand: path, CommandWorkingDirectory: dir}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	type result struct {
		output string
		err    error
	}
	done := make(chan result, 1)
	go func() {
		output, err := handleHook(ctx, h, &hook.Request{ID: "request"}, nil, flags.AppFlags{})
		done <- result{output, err}
	}()
	require.Eventually(t, func() bool { _, err := os.Stat(ready); return err == nil }, 3*time.Second, 10*time.Millisecond)
	cancel()
	select {
	case got := <-done:
		require.ErrorIs(t, got.err, context.Canceled)
		require.Equal(t, "captured output", got.output)
	case <-time.After(3 * time.Second):
		t.Fatal("command did not return after cancellation")
	}
}

func TestMalformedFormAndXMLLeaveThePayloadEmpty(t *testing.T) {
	for _, tt := range []struct{ media, input string }{
		{"application/x-www-form-urlencoded", "item=%"},
		{"application/xml", "<item>"},
	} {
		t.Run(tt.media, func(t *testing.T) {
			r := httptest.NewRequest(http.MethodPost, "/hooks/fixture?mode=ordinary", strings.NewReader(tt.input))
			r.Header.Set("Content-Type", tt.media)
			req := &hook.Request{}
			require.NoError(t, parseRequestBody(httptest.NewRecorder(), r, req, &hook.Hook{}, flags.AppFlags{}, "fixture", "example"))
			require.Empty(t, req.Payload)
			require.Equal(t, "ordinary", req.Query["mode"])
		})
	}
}
