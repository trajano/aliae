package shell

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestGitConfigFile(t *testing.T) {
	file := filepath.Join(t.TempDir(), "gitconfig")
	require.NoError(t, os.WriteFile(file, []byte("[alias]\n  same = status\n  changed = log\n  quoted = \"status --short\"\n"), 0600))
	require.NoError(t, ConfigureGitAliases(file))
	t.Cleanup(func() { gitConfigCache = nil; gitError = false })

	assert.Empty(t, (&Alias{Name: "same", Value: "status"}).git())
	assert.Empty(t, (&Alias{Name: "quoted", Value: "status --short"}).git())
	assert.Contains(t, (&Alias{Name: "changed", Value: "status"}).git(), "alias.changed")
	assert.Contains(t, (&Alias{Name: "missing", Value: "status"}).git(), "alias.missing")
}

func TestGitConfigMissingFileAndFallback(t *testing.T) {
	require.NoError(t, ConfigureGitAliases(filepath.Join(t.TempDir(), "missing")))
	assert.Contains(t, (&Alias{Name: "missing", Value: "status"}).git(), "alias.missing")
	require.NoError(t, ConfigureGitAliases(""))
	assert.Nil(t, gitConfigCache)
}

func TestReadGitAliases(t *testing.T) {
	git, err := exec.LookPath("git")
	if err != nil {
		t.Skip("git is unavailable")
	}
	dir := t.TempDir()
	file := filepath.Join(dir, "gitconfig")
	if err := os.WriteFile(file, []byte("[alias]\n matching = status --short\n overridden = log\n"), 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GIT_CONFIG_GLOBAL", file)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("GIT_CONFIG_KEY_0", "alias.overridden")
	t.Setenv("GIT_CONFIG_VALUE_0", "log --oneline")
	t.Setenv("GIT_CONFIG_COUNT", "2")
	t.Setenv("GIT_CONFIG_KEY_1", "alias.script")
	t.Setenv("GIT_CONFIG_VALUE_1", "!echo one\necho two")
	aliases, err := ReadGitAliases(context.Background(), git, dir, os.Environ())
	if err != nil {
		t.Fatal(err)
	}
	assert.True(t, aliases.Matches("MATCHING", "status --short"))
	assert.True(t, aliases.Matches("overridden", "log --oneline"))
	assert.False(t, aliases.Matches("overridden", "log"))
	assert.False(t, aliases.Matches("missing", ""))
	assert.True(t, aliases.Matches("script", "!echo one\necho two"))
}

func TestGit(t *testing.T) {
	cases := []struct {
		Case     string
		Alias    *Alias
		Expected string
		Error    bool
	}{
		{
			Case:  "Known value",
			Alias: &Alias{Name: "hello", Value: testGitBangEchoWorld},
		},
		{
			Case:  "Error",
			Alias: &Alias{Name: "hello", Value: testGitBangEchoWorld},
			Error: true,
		},
		{
			Case:     "Unknown value",
			Alias:    &Alias{Name: "h", Value: "log --oneline --graph --decorate --all"},
			Expected: `git config --global alias.h 'log --oneline --graph --decorate --all'`,
		},
	}

	for _, tc := range cases {
		gitConfigCache = map[string]string{
			"hello": testGitBangEchoWorld,
		}
		gitError = tc.Error
		assert.Equal(t, tc.Expected, tc.Alias.git(), tc.Case)
	}
}
