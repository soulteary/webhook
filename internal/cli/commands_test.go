package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/soulteary/webhook/internal/hook"
	"github.com/stretchr/testify/require"
)

func TestNormalizeSubcommands(t *testing.T) {
	tests := []struct {
		name string
		in   []string
		want []string
	}{
		{name: "legacy", in: []string{"-validate-config", "-hooks", "hooks.yaml"}, want: []string{"-validate-config", "-hooks", "hooks.yaml"}},
		{name: "validate", in: []string{"validate", "--strict", "-hooks", "hooks.yaml"}, want: []string{"-validate-config", "-validate-strict", "-hooks", "hooks.yaml"}},
		{name: "doctor", in: []string{"doctor", "--strict"}, want: []string{"-doctor", "-validate-strict"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := Normalize(tt.in)
			require.Equal(t, tt.want, got)
		})
	}
}

func TestRunInitCreatesStrictlyValidConfig(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "test-secret")
	output := filepath.Join(t.TempDir(), "hooks", "hooks.yaml")
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, RunInit([]string{"--output", output}, &stdout, &stderr), stderr.String())

	info, err := os.Stat(output)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
	var hooks hook.Hooks
	require.NoError(t, hooks.LoadFromFileStrict(output, true))
	require.Len(t, hooks, 1)
	require.Equal(t, "hello", hooks[0].ID)

	require.Equal(t, 1, RunInit([]string{"--output", output}, &stdout, &stderr))
}

func TestRunInitJSON(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "test-secret")
	output := filepath.Join(t.TempDir(), "hooks.json")
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, RunInit([]string{"--format", "json", "--output", output}, &stdout, &stderr), stderr.String())
	var hooks hook.Hooks
	require.NoError(t, hooks.LoadFromFileStrict(output, true))
}

func TestStarterConfigUsesWindowsCommand(t *testing.T) {
	t.Setenv("WEBHOOK_SECRET", "test-secret")
	for _, format := range []string{"yaml", "json"} {
		t.Run(format, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "hooks."+format)
			require.NoError(t, os.WriteFile(output, []byte(renderStarterConfig(format, "windows")), 0o600))

			var hooks hook.Hooks
			require.NoError(t, hooks.LoadFromFileStrict(output, true))
			require.Len(t, hooks, 1)
			require.Equal(t, "cmd.exe", hooks[0].ExecuteCommand)
			require.Len(t, hooks[0].PassArgumentsToCommand, 3)
			require.Equal(t, []string{"/c", "echo", "webhook received"}, []string{
				hooks[0].PassArgumentsToCommand[0].Name,
				hooks[0].PassArgumentsToCommand[1].Name,
				hooks[0].PassArgumentsToCommand[2].Name,
			})
		})
	}
}

func TestRunInitEscapesTemplateSecret(t *testing.T) {
	secret := "quote=\" newline=\n slash=\\"
	t.Setenv("WEBHOOK_SECRET", secret)

	for _, format := range []string{"yaml", "json"} {
		t.Run(format, func(t *testing.T) {
			output := filepath.Join(t.TempDir(), "hooks."+format)
			var stdout, stderr bytes.Buffer
			require.Equal(t, 0, RunInit([]string{"--format", format, "--output", output}, &stdout, &stderr), stderr.String())

			var hooks hook.Hooks
			require.NoError(t, hooks.LoadFromFileStrict(output, true))
			require.Len(t, hooks, 1)
			require.NotNil(t, hooks[0].TriggerRule)
			require.NotNil(t, hooks[0].TriggerRule.Match)
			require.Equal(t, secret, hooks[0].TriggerRule.Match.Secret)
		})
	}
}

func TestRunInitForceRestoresPrivatePermissions(t *testing.T) {
	output := filepath.Join(t.TempDir(), "hooks.yaml")
	require.NoError(t, os.WriteFile(output, []byte("old"), 0o644))
	var stdout, stderr bytes.Buffer
	require.Equal(t, 0, RunInit([]string{"--force", "--output", output}, &stdout, &stderr), stderr.String())
	info, err := os.Stat(output)
	require.NoError(t, err)
	require.Equal(t, os.FileMode(0o600), info.Mode().Perm())
}

func TestRunInitSelectsDefaultPathForYAMLAndJSON(t *testing.T) {
	t.Chdir(t.TempDir())
	t.Setenv("WEBHOOK_SECRET", "starter-fixture")
	for _, format := range []struct{ arg, extension string }{{" YML ", "yaml"}, {"JSON", "json"}} {
		var stdout, stderr bytes.Buffer
		require.Zero(t, RunInit([]string{"--format", format.arg}, &stdout, &stderr), stderr.String())
		path := filepath.Join("hooks", "hooks."+format.extension)
		var hooks hook.Hooks
		require.NoError(t, hooks.LoadFromFileStrict(path, true))
		require.Len(t, hooks, 1)
		require.Contains(t, stdout.String(), "Created "+path)
	}
}

func TestRunInitReportsArgumentAndDestinationErrors(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "existing")
	require.NoError(t, os.WriteFile(file, []byte("original"), 0o600))
	for _, tc := range []struct {
		name string
		args []string
		code int
		text string
	}{
		{"unknown option", []string{"--unknown"}, 2, "flag provided but not defined"},
		{"unsupported format", []string{"--format", "toml"}, 2, "unsupported format"},
		{"file instead of parent directory", []string{"--force", "--output", filepath.Join(file, "hooks.yaml")}, 1, "cannot create output directory"},
		{"directory instead of file", []string{"--force", "--output", dir}, 1, "cannot create " + dir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			require.Equal(t, tc.code, RunInit(tc.args, &stdout, &stderr))
			require.Empty(t, stdout.String())
			require.Contains(t, stderr.String(), tc.text)
		})
	}
	data, err := os.ReadFile(file)
	require.NoError(t, err)
	require.Equal(t, "original", string(data))
}
