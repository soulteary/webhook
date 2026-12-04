package audit

import (
	"path/filepath"
	"sync"
	"testing"

	"github.com/soulteary/webhook/internal/flags"
	"github.com/stretchr/testify/require"
)

func TestInitOnlyPublishesTheFirstEnabledAuditConfiguration(t *testing.T) {
	original := globalManager
	globalManager = nil
	once = sync.Once{}
	t.Cleanup(func() {
		_ = Shutdown(t.Context())
		globalManager = original
		once = sync.Once{}
	})

	config := flags.AppFlags{
		AuditStorageType: "file", AuditFilePath: filepath.Join(t.TempDir(), "audit.log"),
		AuditQueueSize: 8, AuditWorkers: 1,
	}
	require.NoError(t, Init(config))
	require.False(t, IsEnabled())
	require.NoFileExists(t, config.AuditFilePath)

	config.AuditEnabled = true
	require.NoError(t, Init(config))
	require.True(t, IsEnabled())
	require.FileExists(t, config.AuditFilePath)
	initialized := globalManager

	config.AuditFilePath = filepath.Join(t.TempDir(), "ignored.log")
	require.NoError(t, Init(config))
	require.Same(t, initialized, globalManager)
	require.NoFileExists(t, config.AuditFilePath)
	require.NoError(t, Shutdown(t.Context()))
	require.False(t, IsEnabled())
}
