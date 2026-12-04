package rules_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/soulteary/webhook/internal/hook"
	"github.com/soulteary/webhook/internal/rules"
	"github.com/stretchr/testify/require"
)

func TestAddingAKnownFileReloadsItsRulesWithoutAddingADuplicate(t *testing.T) {
	previousFiles, previousHooks := rules.HooksFiles, rules.LoadedHooksFromFiles
	rules.HooksFiles = nil
	rules.LoadedHooksFromFiles = make(map[string]hook.Hooks)
	rules.BuildIndex()
	t.Cleanup(func() {
		rules.HooksFiles, rules.LoadedHooksFromFiles = previousFiles, previousHooks
		rules.BuildIndex()
	})
	root := t.TempDir()
	path := filepath.Join(root, "rules.json")
	empty := filepath.Join(root, "empty.json")
	duplicate := filepath.Join(root, "duplicate.json")
	require.NoError(t, os.WriteFile(path, []byte(`[{"id":"first"}]`), 0o600))
	require.NoError(t, os.WriteFile(empty, []byte(`[]`), 0o600))
	strictSet := rules.LoadOptions{RequireNonEmpty: true}
	rules.AddAndLoadHooksFileWithOptions(empty, false, strictSet)
	require.Empty(t, rules.HooksFiles)

	rules.AddAndLoadHooksFile(path, false)
	require.NotNil(t, rules.MatchLoadedHook("first"))
	require.NoError(t, os.WriteFile(path, []byte(`[{"id":"second"}]`), 0o600))
	rules.AddAndLoadHooksFile(path, false)
	require.Nil(t, rules.MatchLoadedHook("first"))
	require.NotNil(t, rules.MatchLoadedHook("second"))
	require.Equal(t, hook.HooksFiles{path}, rules.HooksFiles)

	require.NoError(t, os.WriteFile(duplicate, []byte(`[{"id":"second"},{"id":"third"}]`), 0o600))
	rules.AddAndLoadHooksFile(duplicate, false)
	require.Equal(t, hook.HooksFiles{path}, rules.HooksFiles)
	require.Nil(t, rules.MatchLoadedHook("third"))
	require.NotNil(t, rules.MatchLoadedHook("second"))
}
