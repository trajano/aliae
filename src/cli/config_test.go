package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	cfg "github.com/jandedobbeleer/aliae/src/config"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNoLegacyIncludes(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() { cfg.SetLegacyIncludesDisabled(false) })
	t.Setenv("HOME", root)
	t.Setenv("LOCALAPPDATA", root)
	t.Setenv("XDG_STATE_HOME", root)
	run := func(args ...string) (string, error) {
		var output bytes.Buffer
		cmd := NewRootCommand("test")
		cmd.SetOut(&output)
		cmd.SetErr(&output)
		cmd.SetArgs(args)
		err := cmd.Execute()
		return output.String(), err
	}

	t.Run("default expands conditional include and cache cannot bypass opt-out", func(t *testing.T) {
		require.NoError(t, os.WriteFile(filepath.Join(root, "env.yaml"), []byte("- name: LEGACY_ENV\n  value: from-include\n"), 0o600))
		path := filepath.Join(root, "cached.yaml")
		require.NoError(t, os.WriteFile(path, []byte("cache: true\nenv: !include './env.yaml if=eq 1 1'\n"), 0o600))
		output, err := run("get", "config", "--config", path)
		require.NoError(t, err)
		assert.Contains(t, output, "from-include")
		_, err = run("get", "config", "--config", path)
		require.NoError(t, err)
		require.True(t, cfg.LastLoadUsedCache(), "default config cache should be warm")

		_, err = run("get", "config", "--config", path, "--no-legacy-includes")
		require.ErrorContains(t, err, "!include is disabled by --no-legacy-includes")

		output, err = run("init", "bash", "--tty-only=false", "--config", path, "--no-legacy-includes")
		require.NoError(t, err)
		assert.Contains(t, output, "is disabled by --no-legacy-includes")
		assert.NotContains(t, output, "from-include")
	})

	t.Run("validate rejects a directory include in an extended file", func(t *testing.T) {
		path := filepath.Join(root, "extends.yaml")
		require.NoError(t, os.WriteFile(path, []byte("extends:\n  - ./legacy.yaml\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "legacy.yaml"), []byte("alias: !include_dir ./optional\n"), 0o600))

		_, err := run("validate", "--config", path, "--no-legacy-includes")
		require.ErrorContains(t, err, "!include_dir is disabled by --no-legacy-includes")
	})

	t.Run("plain YAML and extends if stay available", func(t *testing.T) {
		path := filepath.Join(root, "plain.yaml")
		require.NoError(t, os.WriteFile(path, []byte("extends:\n  - path: './my tools if=.yml'\n    if: 'eq 1 1'\n"), 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "my tools if=.yml"), []byte(`# !include is a comment here
env:
  - name: MESSAGE
    value: 'mentions !include_dir in a string'
`), 0o600))

		output, err := run("get", "config", "--config", path, "--no-legacy-includes")
		require.NoError(t, err)
		assert.Contains(t, output, "mentions !include_dir in a string")
		assert.Contains(t, output, "eq 1 1")
	})

	t.Run("PowerShell forwards the opt-out to its init subprocess", func(t *testing.T) {
		output, err := run("init", "pwsh", "--tty-only=false", "--no-legacy-includes")
		require.NoError(t, err)
		assert.Contains(t, output, "--print --no-legacy-includes")

		output, err = run("init", "pwsh", "--tty-only=false")
		require.NoError(t, err)
		assert.NotContains(t, output, "--no-legacy-includes")
	})
}

func TestRenderResolvedConfigYAML(t *testing.T) {
	root := t.TempDir()
	aliases := filepath.Join(root, "aliases")
	fragments := filepath.Join(root, "fragments")
	require.NoError(t, os.MkdirAll(aliases, 0o700))
	require.NoError(t, os.MkdirAll(fragments, 0o700))

	require.NoError(t, os.WriteFile(filepath.Join(fragments, "base.yaml"), []byte(`alias:
  - name: base
    value: from-base
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(aliases, "10-nested.yaml"), []byte(`extends:
  - ../fragments/base.yaml
alias:
  - name: nested
    value: from-nested
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "env.yaml"), []byte(`- name: TEST_ENV
  value: test
`), 0o600))

	configFile := filepath.Join(root, "aliae.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(`extends:
  - dir: ./aliases
var:
  - name: ROOT
    value: '{{ .Home }}'
env: !include ./env.yaml
script:
  - value: echo hello
    state:
      file: hello.state
      runEvery: 24h
alias:
  - name: root
    value: from-root
    type: command
`), 0o600))

	output, err := renderResolvedConfigYAML(configFile)
	require.NoError(t, err)

	assert.Contains(t, output, "alias:")
	assert.Contains(t, output, "name: base")
	assert.Contains(t, output, "name: nested")
	assert.Contains(t, output, "name: root")
	assert.Contains(t, output, "var:")
	assert.Contains(t, output, "name: ROOT")
	assert.Contains(t, output, "env:")
	assert.Contains(t, output, "name: TEST_ENV")
	assert.Contains(t, output, "script:")
	assert.Contains(t, output, "state:")
	assert.Contains(t, output, "file: hello.state")
	assert.Contains(t, output, "runEvery: 24h")
	assert.NotContains(t, output, "weight: 0")
	assert.NotContains(t, output, "description: \"\"")
	assert.NotContains(t, output, "type: \"\"")
	assert.NotContains(t, output, "force: false")
	assert.NotContains(t, output, "extends:")
	assert.NotContains(t, output, "!include")

	rootName := "name: root"
	rootType := "type: command"
	rootValue := "value: from-root"
	nameIndex := strings.Index(output, rootName)
	typeIndex := strings.Index(output, rootType)
	valueIndex := strings.Index(output, rootValue)
	assert.Greater(t, nameIndex, -1)
	assert.Greater(t, typeIndex, -1)
	assert.Greater(t, valueIndex, -1)
	assert.Less(t, nameIndex, typeIndex)
	assert.Less(t, typeIndex, valueIndex)
}
