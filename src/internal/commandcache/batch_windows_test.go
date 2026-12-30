package commandcache

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBatchLookupWindowsImplicitDirectory(t *testing.T) {
	working, search := t.TempDir(), t.TempDir()
	t.Chdir(working)
	t.Setenv("PATH", search)
	t.Setenv("PATHEXT", ".EXE")
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
	if err := os.Unsetenv("NoDefaultCurrentDirectoryInExePath"); err != nil {
		t.Fatal(err)
	}
	for _, directory := range []string{working, search} {
		if err := os.WriteFile(filepath.Join(directory, "tool.exe"), nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	assertLookupParity(t, []string{"tool"})
	t.Setenv("NoDefaultCurrentDirectoryInExePath", "1")
	assertLookupParity(t, []string{"tool"})
	var cold ColdLookup
	if path, err := cold.LookPath("tool"); path != filepath.Join(search, "tool.exe") || err != nil {
		t.Fatalf("expected to skip the implicit working directory, got %q, %v", path, err)
	}
	t.Setenv("PATH", working)
	if path, err := cold.LookPath("tool"); path != filepath.Join(working, "tool.exe") || err != nil {
		t.Fatalf("expected the changed PATH to take effect, got %q, %v", path, err)
	}
	alternate := filepath.Join(working, "tool.cmd")
	if err := os.WriteFile(alternate, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATHEXT", ".CMD;.EXE")
	if path, err := cold.LookPath("tool"); path != alternate || err != nil {
		t.Fatalf("expected the changed PATHEXT to take effect, got %q, %v", path, err)
	}
}
