//go:build !windows

package platform

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSupplementaryGroupsContain(t *testing.T) {
	require.True(t, supplementaryGroupsContain([]int{10, 20, 30}, 20))
	require.False(t, supplementaryGroupsContain([]int{10, 20, 30}, 40))
}

func TestCheckFileChmodAccessRequiresOwnership(t *testing.T) {
	path := filepath.Join(t.TempDir(), "command")
	require.NoError(t, os.WriteFile(path, []byte("command"), 0o600))
	info, err := os.Stat(path)
	require.NoError(t, err)

	require.NoError(t, CheckFileChmodAccess(info, -1))
	require.Error(t, CheckFileChmodAccess(info, os.Geteuid()+1))
}

func TestProspectiveModeAccessDistinguishesOwnerAndGroup(t *testing.T) {
	path := filepath.Join(t.TempDir(), "work")
	require.NoError(t, os.Mkdir(path, 0o750))
	info, err := os.Stat(path)
	require.NoError(t, err)
	uid, gid, ok := EffectiveIdentity()
	require.True(t, ok)
	require.NoError(t, CheckFileModeAccess(info, uid, gid, 7))
	require.NoError(t, CheckFileModeAccess(info, uid+1, gid, 5))
	require.ErrorContains(t, CheckFileModeAccess(info, uid+1, gid, 2), "lacks required access")
	require.NoError(t, CheckCurrentPathAccess(path, 7))
	require.ErrorIs(t, CheckCurrentPathAccess(filepath.Join(path, "missing"), 4), os.ErrNotExist)
}
