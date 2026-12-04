package monitor

import (
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/soulteary/webhook/internal/rules"
	"github.com/stretchr/testify/require"
)

func TestDirectoryWatchConsumesRealEventsAndStopsWhenClosed(t *testing.T) {
	dir := t.TempDir()
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	t.Cleanup(func() { _ = watcher.Close() })
	options := rules.LoadOptions{}
	require.ErrorContains(t, watchDirectory(watcher, filepath.Join(dir, "missing"), false, false, true, options), "error adding hooks-dir")

	stopped := make(chan error, 1)
	go func() { stopped <- watchDirectory(watcher, dir, false, false, true, options) }()
	path := filepath.Join(dir, "config.json")
	t.Cleanup(func() {
		_ = watcher.Close()
		rules.RemoveHooks(path, false, true, true)
	})
	require.Eventually(t, func() bool { return len(watcher.WatchList()) == 1 }, 3*time.Second, 10*time.Millisecond)
	require.NoError(t, os.WriteFile(path, []byte(`[{"id":"real-directory-watch","execute-command":"/bin/true"}]`), 0o600))
	require.Eventually(t, func() bool { return rules.MatchLoadedHook("real-directory-watch") != nil }, 5*time.Second, 10*time.Millisecond)

	require.NoError(t, watcher.Close())
	select {
	case err := <-stopped:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("directory event consumer did not stop when its watcher closed")
	}
}

func TestRenameNotificationReloadsAReplacementAndRestoresWatch(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	require.NoError(t, os.WriteFile(path, []byte("fixture replacement"), 0o600))
	watcher, err := fsnotify.NewWatcher()
	require.NoError(t, err)
	t.Cleanup(func() { _ = watcher.Close() })

	staleTimer := time.NewTimer(time.Minute)
	t.Cleanup(func() { staleTimer.Stop() })
	processors := map[string]*fileProcessor{path: {debounceTimer: staleTimer}}
	var processorsMu sync.RWMutex
	reloaded := make(chan string, maxRetries)
	handleEvent(fsnotify.Event{Name: path, Op: fsnotify.Rename}, watcher, false, false, true,
		func(path string, _ bool) { reloaded <- path }, func(string, bool, bool) bool { return true }, &processors, &processorsMu)
	select {
	case actual := <-reloaded:
		require.Equal(t, path, actual)
	case <-time.After(3 * time.Second):
		t.Fatal("renamed hook file was not reloaded")
	}
	require.Eventually(t, func() bool { return watcherDirectlyWatchesFile(watcher, path) }, 3*time.Second, 10*time.Millisecond)
	processors[path].mu.Lock()
	timer := processors[path].debounceTimer
	processors[path].mu.Unlock()
	require.Nil(t, timer)
}
