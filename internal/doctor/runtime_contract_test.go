package doctor

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/soulteary/webhook/internal/hook"
	"github.com/soulteary/webhook/internal/platform"
	"github.com/stretchr/testify/require"
)

func TestStrictDoctorChecksTheDefaultWorkingDirectoryForFileArguments(t *testing.T) {
	path := filepath.Join(t.TempDir(), "hooks.json")
	command, err := os.Executable()
	require.NoError(t, err)
	config, err := json.Marshal(hook.Hooks{{
		ID: "file-input", ExecuteCommand: command,
		PassFileToCommand: []hook.Argument{{Source: hook.SourcePayload, Name: "document"}},
	}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, config, 0o600))
	appFlags := validFlags(path)
	appFlags.ValidateStrict = true

	checks := Run(appFlags)
	require.False(t, HasFailures(checks), "%+v", checks)
	require.Contains(t, checks, Check{OK: true, Subject: path, Detail: "1 hook(s) loaded"})
	require.Contains(t, checks, Check{OK: true, Subject: `hook "file-input" working directory`, Detail: os.TempDir()})
}

func TestDoctorReportsAnExistingNonDirectoryWorkingPath(t *testing.T) {
	root := t.TempDir()
	path := filepath.Join(root, "hooks.json")
	work := filepath.Join(root, "file")
	require.NoError(t, os.WriteFile(work, nil, 0o600))
	command, err := os.Executable()
	require.NoError(t, err)
	config, err := json.Marshal(hook.Hooks{{ID: "ordinary", ExecuteCommand: command, CommandWorkingDirectory: work}})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(path, config, 0o600))

	checks := Run(validFlags(path))
	require.Contains(t, checks, Check{OK: true, Subject: `hook "ordinary" command`, Detail: command})
	require.Contains(t, checks, Check{Subject: `hook "ordinary" working directory`, Detail: "not a directory: " + work})
}

func TestWritableDestinationFollowsRelativeSymlinksWithoutCreatingTheFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink creation requires additional privileges on Windows")
	}
	root := t.TempDir()
	path := filepath.Join(root, "webhook.log")
	target := filepath.Join(root, "logs", "actual.log")
	require.NoError(t, os.Mkdir(filepath.Dir(target), 0o700))
	require.NoError(t, os.Symlink(filepath.Join("logs", "actual.log"), path))
	require.NoError(t, checkWritableFilePath(path, currentIdentityID, currentIdentityID))
	require.NoFileExists(t, target)
}

func TestDoctorChecksAProspectiveIdentityWithoutChangingIt(t *testing.T) {
	uid, gid, ok := platform.EffectiveIdentity()
	if !ok || !platform.SupportsPrivilegeDrop() || uid == 0 || gid == 0 {
		t.Skip("requires a non-root identity on a platform supporting privilege drop")
	}
	appFlags := validFlags("")
	appFlags.HooksFiles = nil
	appFlags.HooksDir = t.TempDir()
	appFlags.SetUID, appFlags.SetGID = uid, gid
	checks := Run(appFlags)
	require.False(t, HasFailures(checks), "%+v", checks)
	require.Contains(t, checks, Check{OK: true, Subject: "hooks directory", Detail: appFlags.HooksDir})
	require.Equal(t, uid, os.Geteuid())
	require.Equal(t, gid, os.Getegid())
}

func TestDoctorResolvesFallbackForAnUnavailablePortableCommand(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("portable fallback fixture uses a Unix shell script")
	}
	dir := t.TempDir()
	fallback := filepath.Join(dir, "true")
	require.NoError(t, os.WriteFile(fallback, []byte("#!/bin/sh\nexit 0\n"), 0o700))
	t.Setenv("PATH", dir)
	missing := filepath.Join(dir, "missing", "true")
	command, needsChmod, err := checkCommand(missing, "", false, currentIdentityID)
	require.NoError(t, err)
	require.False(t, needsChmod)
	require.Equal(t, fallback, command)
	_, _, err = checkCommand(" ", "", false, currentIdentityID)
	require.ErrorContains(t, err, "execute-command is empty")
	require.ErrorIs(t, checkWorkingDirectory(filepath.Dir(missing)), os.ErrNotExist)
}
