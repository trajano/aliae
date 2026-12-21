package commandcache

import (
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestWindowsAppExecutionAliasMode(t *testing.T) {
	if !validExecutableMode(fs.ModeIrregular | 0o666) {
		t.Fatal("a Windows app execution alias was rejected")
	}
	if validExecutableMode(fs.ModeDir | 0o777) {
		t.Fatal("a directory was accepted as an executable")
	}
}

func TestWindowsAppExecutionAliasReusesLookup(t *testing.T) {
	const name = "du.exe"
	path, err := exec.LookPath(name)
	if err != nil || !filepath.IsAbs(path) {
		t.Skip("no du.exe app execution alias on PATH")
	}
	info, err := os.Stat(path)
	if err != nil || info.Mode()&fs.ModeIrregular == 0 {
		t.Skip("du.exe on PATH is not a Windows app execution alias")
	}
	directory := t.TempDir()
	cold := Open(directory)
	if !cold.Lookup(name, exec.LookPath) {
		t.Fatal("cold lookup rejected the app execution alias")
	}
	cold.Close()

	warm := Open(directory)
	if !warm.Lookup(name, func(string) (string, error) {
		t.Fatal("warm lookup searched PATH again")
		return "", exec.ErrNotFound
	}) {
		t.Fatal("warm lookup rejected the app execution alias")
	}
}
