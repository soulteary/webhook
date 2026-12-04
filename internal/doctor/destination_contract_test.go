package doctor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/soulteary/webhook/internal/platform"
	"github.com/stretchr/testify/require"
)

func TestRunChecksLogAndAuditDestinationsWithoutOpeningFiles(t *testing.T) {
	dir := t.TempDir()
	appFlags := validFlags("")
	appFlags.HooksFiles = nil
	appFlags.HooksDir = filepath.Join(dir, "hooks")
	appFlags.LogPath = filepath.Join(dir, "webhook.log")
	appFlags.AuditEnabled = true
	appFlags.AuditStorageType = "file"
	appFlags.AuditFilePath = filepath.Join(dir, "audit.log")

	checks := Run(appFlags)
	require.False(t, HasFailures(checks), "%+v", checks)
	require.Contains(t, checks, Check{OK: true, Subject: "log path", Detail: appFlags.LogPath})
	require.Contains(t, checks, Check{OK: true, Subject: "audit file path", Detail: appFlags.AuditFilePath})
	require.NoFileExists(t, appFlags.LogPath)
	require.NoFileExists(t, appFlags.AuditFilePath)

	appFlags.LogPath = dir
	checks = Run(appFlags)
	require.True(t, HasFailures(checks))
	require.Contains(t, checks, Check{Subject: "log path", Detail: "not a file: " + dir})
	require.Contains(t, checks, Check{OK: true, Subject: "audit file path", Detail: appFlags.AuditFilePath})
}

func TestHooksDirectoryCheckUsesProspectiveIdentityWithoutCreatingPath(t *testing.T) {
	uid, gid, supported := platform.EffectiveIdentity()
	if !supported {
		t.Skip("prospective UID/GID checks require a Unix identity")
	}
	root := t.TempDir()
	current := filepath.Join(root, "existing")
	require.NoError(t, os.Mkdir(current, 0o750))
	require.NoError(t, checkHooksDirectory(current, uid, gid, false))
	future := filepath.Join(root, "new", "hooks")
	require.NoError(t, checkHooksDirectory(future, uid, gid, false))
	require.NoDirExists(t, future)

	file := filepath.Join(root, "ordinary-file")
	require.NoError(t, os.WriteFile(file, []byte("fixture"), 0o600))
	require.ErrorContains(t, checkHooksDirectory(file, uid, gid, false), "not a directory")
}
