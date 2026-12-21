package commandcache

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"
)

func TestLookupsSurviveReopen(t *testing.T) {
	directory := t.TempDir()
	executable := filepath.Join(directory, "found.exe")
	if err := os.WriteFile(executable, nil, 0o700); err != nil {
		t.Fatal(err)
	}
	var calls int
	search := func(name string) (string, error) {
		calls++
		if name == "found" {
			return executable, nil
		}
		return "", exec.ErrNotFound
	}
	initial := Open(directory)
	if !initial.Lookup("found", search) || initial.Lookup("missing", search) || calls != 2 {
		t.Fatalf("cold lookups made %d PATH searches", calls)
	}
	initial.Close()

	reopened := Open(directory)
	if !reopened.Lookup("found", search) || reopened.Lookup("missing", search) || calls != 2 {
		t.Fatalf("warm lookups made %d cumulative PATH searches", calls)
	}
	if err := os.Remove(executable); err != nil {
		t.Fatal(err)
	}
	reopened.snapshot.Entries["missing"] = entry{Expires: time.Now().Add(-time.Second)}
	missingSearch := func(string) (string, error) {
		calls++
		return "", exec.ErrNotFound
	}
	if reopened.Lookup("found", missingSearch) || reopened.Lookup("missing", missingSearch) || calls != 4 {
		t.Fatalf("expired entries made %d cumulative PATH searches", calls)
	}

	t.Setenv("PATH", directory)
	changed := Open(directory)
	if changed.Lookup("missing", missingSearch) || calls != 5 {
		t.Fatalf("PATH change made %d cumulative PATH searches", calls)
	}
}
