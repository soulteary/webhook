package server

import (
	"context"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	"github.com/soulteary/webhook/internal/flags"
	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

type cancellingCommandOutput struct {
	*httptest.ResponseRecorder
	cancel context.CancelFunc
}

func (w cancellingCommandOutput) Write(p []byte) (int, error) {
	written, err := w.ResponseRecorder.Write(p)
	w.cancel()
	return written, err
}

func TestRealStreamingCommandPreservesOutputWhenCancelled(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture uses Unix process groups")
	}
	path := filepath.Join(t.TempDir(), "fixture.sh")
	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\nprintf 'fixture ready'\nsleep 10\n"), 0o700))
	h := &hook.Hook{ID: "fixture", ExecuteCommand: path}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	writer := cancellingCommandOutput{ResponseRecorder: httptest.NewRecorder(), cancel: cancel}
	_, err := handleHook(ctx, h, &hook.Request{ID: "fixture"}, writer, flags.AppFlags{})
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, "fixture ready", writer.Body.String())
}

func TestStreamingCommandCleansInputFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell fixture uses Unix process groups")
	}
	dir := t.TempDir()
	path := filepath.Join(dir, "fixture.sh")
	script := "#!/bin/sh\ncat \"$FIXTURE_PAYLOAD\"\n"
	require.NoError(t, os.WriteFile(path, []byte(script), 0o700))
	h := &hook.Hook{ID: "fixture", ExecuteCommand: path, CommandWorkingDirectory: dir,
		PassFileToCommand: []hook.Argument{{Source: "payload", Name: "label", EnvName: "FIXTURE_PAYLOAD"}}}
	req := &hook.Request{ID: "fixture", Payload: map[string]interface{}{"label": "input fixture"}}
	writer := httptest.NewRecorder()
	_, err := handleHook(context.Background(), h, req, writer, flags.AppFlags{})
	require.NoError(t, err)
	require.Equal(t, "input fixture", writer.Body.String())
	files, err := os.ReadDir(dir)
	require.NoError(t, err)
	require.Len(t, files, 1)
	require.Equal(t, "fixture.sh", files[0].Name())
}

func TestCommandValidatorUsesConfiguredLimitsAndPaths(t *testing.T) {
	validator := createCommandValidator(flags.AppFlags{
		AllowedCommandPaths: " /fixtures/bin, , /fixtures/scripts ", StrictMode: true,
		MaxArgLength: 20, MaxTotalArgsLength: 40, MaxArgsCount: 3,
	})
	require.Equal(t, []string{"/fixtures/bin", "/fixtures/scripts"}, validator.AllowedPaths)
	require.True(t, validator.StrictMode)
	require.Equal(t, 20, validator.MaxArgLength)
	require.Equal(t, 40, validator.MaxTotalArgsLength)
	require.Equal(t, 3, validator.MaxArgsCount)
}
