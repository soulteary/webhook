package monitor

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/fsnotify/fsnotify"
	"github.com/soulteary/webhook/internal/rules"
	"github.com/stretchr/testify/require"
)

func TestDirectoryEventsDiscoverReplaceAndRemoveHookFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "repo-fixture.JSON")
	events := make(chan fsnotify.Event, 8)
	done := make(chan struct{})
	go func() {
		defer close(done)
		watchDirectoryEvents(events, dir, false, false, true, rules.LoadOptions{})
	}()
	t.Cleanup(func() {
		close(events)
		select {
		case <-done:
		case <-time.After(3 * time.Second):
			t.Error("directory watcher did not stop after its event channel closed")
		}
		rules.RemoveHooks(path, false, true, true)
	})

	send := func(path string, op fsnotify.Op) {
		t.Helper()
		events <- fsnotify.Event{Name: path, Op: op}
	}
	write := func(path, id string) {
		t.Helper()
		require.NoError(t, os.WriteFile(path, []byte(`[{"id":"`+id+`","execute-command":"/bin/true"}]`), 0600))
	}
	wait := func(p func() bool, message string) {
		t.Helper()
		require.Eventually(t, p, 4*time.Second, 10*time.Millisecond, message)
	}

	draft := filepath.Join(dir, "draft.txt")
	write(draft, "dirwatch-draft")
	send(draft, fsnotify.Create)
	send(draft, fsnotify.Write)
	send(filepath.Join(t.TempDir(), "outside.json"), fsnotify.Create)
	write(path, "dirwatch-initial")
	send(path, fsnotify.Create)
	wait(func() bool { return rules.MatchLoadedHook("dirwatch-initial") != nil }, "directory create did not load hook")
	require.Nil(t, rules.MatchLoadedHook("dirwatch-draft"))

	write(path, "dirwatch-updated")
	send(path, fsnotify.Write)
	send(path, fsnotify.Write)
	wait(func() bool {
		return rules.MatchLoadedHook("dirwatch-updated") != nil && rules.MatchLoadedHook("dirwatch-initial") == nil
	}, "write did not replace previous hook")

	require.NoError(t, os.Remove(path))
	send(draft, fsnotify.Remove)
	send(path, fsnotify.Remove)
	wait(func() bool { return rules.MatchLoadedHook("dirwatch-updated") == nil }, "directory removal left hook loaded")
}
