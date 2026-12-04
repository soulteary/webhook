package version

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestBuildMetadataAppearsInShortAndFullVersion(t *testing.T) {
	oldVersion, oldCommit, oldDate, oldBranch := Version, Commit, BuildDate, Branch
	t.Cleanup(func() { Version, Commit, BuildDate, Branch = oldVersion, oldCommit, oldDate, oldBranch })
	Version, Commit, BuildDate, Branch = "1.2.3", "a1234567890", "2025-01-02T03:04:05Z", "test-release"

	info := GetVersionInfo()
	require.Equal(t, Version, info.Version)
	require.Equal(t, Commit, info.Commit)
	require.Equal(t, BuildDate, info.BuildDate)
	require.Equal(t, Branch, info.Branch)
	require.Equal(t, "1.2.3 (a123456)", String())
	full := Full()
	for _, value := range []string{Version, Commit, BuildDate, Branch} {
		require.Contains(t, full, value)
	}
}
