package main

import (
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/soulteary/webhook/internal/hook"
	"github.com/soulteary/webhook/internal/i18n"
	"github.com/soulteary/webhook/internal/logger"
	"github.com/soulteary/webhook/internal/pidfile"
	"github.com/soulteary/webhook/internal/rules"
	"github.com/soulteary/webhook/internal/version"
	"github.com/stretchr/testify/require"
)

func runStartupFixture(t *testing.T, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runStartupFixtureWith(t, run, args...)
}

func runStartupFixtureWith(t *testing.T, runApp func([]string) int, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	oldStdout, oldStderr := os.Stdout, os.Stderr
	oldBundle, oldLanguage := i18n.GLOBAL_BUNDLE, i18n.GLOBAL_LANG
	oldLogger, oldWriter := logger.DefaultLogger, logger.Writer()
	rules.LockHooksFiles()
	oldFiles := rules.HooksFiles
	rules.HooksFiles = nil
	rules.UnlockHooksFiles()
	defer func() {
		os.Stdout, os.Stderr = oldStdout, oldStderr
		i18n.GLOBAL_BUNDLE, i18n.GLOBAL_LANG = oldBundle, oldLanguage
		_ = logger.InitWithWriter(oldWriter, false, false, false)
		logger.SetDefault(oldLogger)
		rules.LockHooksFiles()
		rules.HooksFiles = oldFiles
		rules.UnlockHooksFiles()
	}()

	dir := t.TempDir()
	out, err := os.Create(filepath.Join(dir, "stdout"))
	require.NoError(t, err)
	defer func() { _ = out.Close() }()
	failure, err := os.Create(filepath.Join(dir, "stderr"))
	require.NoError(t, err)
	defer func() { _ = failure.Close() }()
	os.Stdout, os.Stderr = out, failure
	code = runApp(args)
	output, err := os.ReadFile(out.Name())
	require.NoError(t, err)
	diagnostics, err := os.ReadFile(failure.Name())
	require.NoError(t, err)
	return code, string(output), string(diagnostics)
}

func TestStartupCommandsReturnUserFacingStatus(t *testing.T) {
	dir := t.TempDir()
	command, err := os.Executable()
	require.NoError(t, err)
	valid := filepath.Join(dir, "valid.json")
	missingCommand := filepath.Join(dir, "missing-command.json")
	invalid := filepath.Join(dir, "invalid.json")
	for path, executable := range map[string]string{valid: command, missingCommand: filepath.Join(dir, "missing-executable")} {
		config, err := json.Marshal(hook.Hooks{{ID: "fixture", ExecuteCommand: executable}})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(path, config, 0o600))
	}
	require.NoError(t, os.WriteFile(invalid, []byte("[broken"), 0o600))

	for _, tt := range []struct {
		name, file, command string
		status              int
		wantOutput          string
		wantError           string
	}{
		{"version", valid, "-version", 0, "webhook version  " + version.Version, ""},
		{"valid configuration", valid, "validate", 0, "Configuration validation passed", ""},
		{"invalid configuration", invalid, "validate", 1, "", "Configuration validation failed"},
		{"doctor success", valid, "doctor", 0, `[ok] hook "fixture" command`, ""},
		{"doctor missing command", missingCommand, "doctor", 1, "[ok] configuration", `[error] hook "fixture" command`},
		{"incomplete privilege configuration", valid, "-setuid=1", 1, "setuid and setgid options must be together", ""},
		{"invalid daemon configuration", valid, "-port=-1", 1, "", "Configuration validation failed"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			code, out, stderr := runStartupFixture(t, tt.command, "-hooks", tt.file, "-profile", "compat", "-lang", "en-US")
			require.Equal(t, tt.status, code, "%s %s", out, stderr)
			if tt.wantOutput != "" {
				require.Contains(t, out, tt.wantOutput)
			}
			if tt.wantError != "" {
				require.Contains(t, stderr, tt.wantError)
			}
		})
	}

	starter := filepath.Join(dir, "hooks", "sample.yaml")
	status, stdout, stderr := runStartupFixture(t, "init", "-output", starter)
	require.Zero(t, status, "%s %s", stdout, stderr)
	require.FileExists(t, starter)
}

func TestStartupReportsAnOccupiedListenerAndLogOpenError(t *testing.T) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	args := []string{"-ip", "127.0.0.1", "-port", strconv.Itoa(listener.Addr().(*net.TCPAddr).Port),
		"-hooks-dir", t.TempDir(), "-profile", "compat", "-lang", "en-US", "-verbose"}
	code, _, stderr := runStartupFixture(t, args...)
	require.Equal(t, 1, code)
	require.Contains(t, stderr, "error listening on port")

	logDirectory := t.TempDir()
	code, _, stderr = runStartupFixture(t, append(args, "-logfile", logDirectory)...)
	require.Equal(t, 1, code)
	require.Contains(t, stderr, "error opening log file")
	require.Contains(t, stderr, logDirectory)
}

func TestDaemonStartupPublishesHooksAndRemovesPIDOnShutdown(t *testing.T) {
	dir := t.TempDir()
	hooks := filepath.Join(dir, "hooks.json")
	pid := filepath.Join(dir, "webhook.pid")
	command, err := os.Executable()
	require.NoError(t, err)
	writeHook := func(id string) {
		config, err := json.Marshal(hook.Hooks{{ID: id, ExecuteCommand: command}})
		require.NoError(t, err)
		require.NoError(t, os.WriteFile(hooks, config, 0o600))
	}
	writeHook("startup-contract")
	t.Cleanup(func() { rules.RemoveHooks(hooks, false, true, true) })
	host, port := serverAddress(t)
	baseURL := "http://" + net.JoinHostPort(host, port)
	runDaemon := func(args []string) int {
		return runWithShutdown(args, func(reload, shutdown func(), file *pidfile.PIDFile) {
			defer shutdown()
			require.NotNil(t, file)
			data, err := os.ReadFile(pid)
			require.NoError(t, err)
			require.Equal(t, strconv.Itoa(os.Getpid()), string(data))
			waitForServer(t, baseURL+"/openapi", http.StatusOK, 5*time.Second)
			require.NotNil(t, rules.MatchLoadedHook("startup-contract"))

			writeHook("reloaded-contract")
			reload()
			require.Nil(t, rules.MatchLoadedHook("startup-contract"))
			require.NotNil(t, rules.MatchLoadedHook("reloaded-contract"))
		})
	}
	code, stdout, stderr := runStartupFixtureWith(t, runDaemon,
		"-ip", host, "-port", port, "-hooks", hooks, "-profile", "compat",
		"-pidfile", pid, "-openapi", "-openapi-print")
	require.Zero(t, code, stderr)
	var spec struct {
		Version string                     `json:"openapi"`
		Paths   map[string]json.RawMessage `json:"paths"`
	}
	require.NoError(t, json.NewDecoder(strings.NewReader(stdout)).Decode(&spec))
	require.Equal(t, "3.0.3", spec.Version)
	require.Contains(t, spec.Paths, "/hooks/{id}")
	require.NoFileExists(t, pid)
}
