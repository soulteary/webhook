package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestFileNameLimitDescribesThePathFilesystem(t *testing.T) {
	dir := t.TempDir()
	limit, err := FileNameLimit(dir)
	require.NoError(t, err)
	require.Positive(t, limit)
	file := filepath.Join(dir, strings.Repeat("x", limit))
	require.NoError(t, os.WriteFile(file, nil, 0o600))
	fileLimit, err := FileNameLimit(file)
	require.NoError(t, err)
	require.Equal(t, limit, fileLimit)
	_, err = FileNameLimit(filepath.Join(dir, "missing"))
	require.ErrorIs(t, err, os.ErrNotExist)
}
