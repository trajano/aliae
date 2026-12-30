package commandcache

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func batchLookup(names []string) []lookupResult {
	var cold ColdLookup
	results := make([]lookupResult, len(names))
	for i, name := range names {
		path, err := cold.LookPath(name)
		results[i] = lookupResult{err: err, path: path}
	}
	return results
}

type lookupResult struct {
	err  error
	path string
}

func lookup(name string) lookupResult {
	path, err := exec.LookPath(name)
	return lookupResult{err: err, path: path}
}

func serialLookup(names []string) []lookupResult {
	results := make([]lookupResult, len(names))
	for i, name := range names {
		results[i] = lookup(name)
	}
	return results
}

func assertLookupParity(t testing.TB, names []string) {
	t.Helper()
	want, got := serialLookup(names), batchLookup(names)
	for i, name := range names {
		if got[i].path != want[i].path ||
			(got[i].err == nil) != (want[i].err == nil) ||
			errors.Is(got[i].err, exec.ErrDot) != errors.Is(want[i].err, exec.ErrDot) ||
			errors.Is(got[i].err, exec.ErrNotFound) != errors.Is(want[i].err, exec.ErrNotFound) {
			t.Errorf("%q: batch = (%q, %v), current = (%q, %v)", name, got[i].path, got[i].err, want[i].path, want[i].err)
		}
	}
}

func TestBatchLookupParity(t *testing.T) {
	root := t.TempDir()
	first, second := filepath.Join(root, "first"), filepath.Join(root, "second")
	for _, directory := range []string{first, second} {
		if err := os.Mkdir(directory, 0o700); err != nil {
			t.Fatal(err)
		}
		for _, extension := range []string{".exe", ".cmd"} {
			if err := os.WriteFile(filepath.Join(directory, "duplicate"+extension), nil, 0o700); err != nil { // #nosec G306 -- executable fixture.
				t.Fatal(err)
			}
		}
	}
	if err := os.WriteFile(filepath.Join(second, "later.exe"), nil, 0o700); err != nil { // #nosec G306 -- executable fixture.
		t.Fatal(err)
	}
	if err := os.Mkdir(filepath.Join(first, "later.exe"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATHEXT", ".CMD;.EXE")
	t.Setenv("PATH", strings.Join([]string{first, filepath.Join(root, "absent"), second}, string(os.PathListSeparator)))
	names := []string{"duplicate", "duplicate.exe", "DUPLICATE", "later", "later.exe", "missing", filepath.Join(first, "duplicate.exe"), ".", ""}
	assertLookupParity(t, names)
	if got := batchLookup([]string{"duplicate.exe"})[0]; got.path != filepath.Join(first, "duplicate.exe") || got.err != nil {
		t.Fatalf("expected the first PATH entry, got %+v", got)
	}

	t.Chdir(root)
	t.Setenv("PATH", strings.Join([]string{"first", second}, string(os.PathListSeparator)))
	assertLookupParity(t, names)
}

func BenchmarkColdCommandBatch(b *testing.B) {
	names := []string{"lsd", "edit.exe", "bat", "moor", "delta", "git", "npx", "curl", "docker", "tofu", "terraform", "code", "dust", "python"}
	assertLookupParity(b, names)
	b.Run("current", func(b *testing.B) {
		for b.Loop() {
			serialLookup(names)
		}
	})
	b.Run("batch", func(b *testing.B) {
		for b.Loop() {
			batchLookup(names)
		}
	})
}
