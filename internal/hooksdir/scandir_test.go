package hooksdir

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestScanHookFilesUsesSortedAbsolutePaths(t *testing.T) {
	dir := t.TempDir()
	for _, name := range []string{"charlie.YAML", "bravo.yml", "alpha.JSON", "notes.txt"} {
		if err := os.WriteFile(filepath.Join(dir, name), nil, 0600); err != nil {
			t.Fatal(err)
		}
	}
	nested := filepath.Join(dir, "nested.json")
	if err := os.Mkdir(nested, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(nested, "hidden.yml"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	t.Chdir(dir)
	got, err := ScanHookFiles(".")
	want := []string{filepath.Join(dir, "alpha.JSON"), filepath.Join(dir, "bravo.yml"), filepath.Join(dir, "charlie.YAML")}
	if err != nil || !slices.Equal(got, want) {
		t.Fatalf("scan = %v, error = %v, want %v", got, err, want)
	}
	if got, err := ScanHookFiles("notes.txt"); err != nil || len(got) != 0 {
		t.Fatalf("scan on regular file = %v, error = %v", got, err)
	}
	if got, err := ScanHookFiles("missing"); !errors.Is(err, os.ErrNotExist) || len(got) != 0 {
		t.Fatalf("scan on missing directory = %v, error = %v", got, err)
	}
}
