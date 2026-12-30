//go:build !windows

package commandcache

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBatchLookupUnixPermissions(t *testing.T) {
	first, second := t.TempDir(), t.TempDir()
	if err := os.WriteFile(filepath.Join(first, "tool"), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	executable := filepath.Join(second, "tool")
	if err := os.WriteFile(executable, nil, 0o700); err != nil { // #nosec G306 -- executable fixture.
		t.Fatal(err)
	}
	t.Setenv("PATH", strings.Join([]string{first, second}, string(os.PathListSeparator)))
	assertLookupParity(t, []string{"tool", "missing"})
	if got := batchLookup([]string{"tool"})[0]; got.path != executable || got.err != nil {
		t.Fatalf("expected to skip non-executable first match, got %+v", got)
	}
}
