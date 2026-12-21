package config_test

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
	"time"

	cfg "github.com/jandedobbeleer/aliae/src/config"
	initpkg "github.com/jandedobbeleer/aliae/src/init"
	"github.com/jandedobbeleer/aliae/src/shell"
	"github.com/jandedobbeleer/aliae/src/state"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestLoadConfigWithCacheDirectory(t *testing.T) {
	root := t.TempDir()
	t.Setenv("HOME", root)
	t.Setenv("LOCALAPPDATA", root)
	scriptState := state.Path("startup.state")
	configPath := filepath.Join(root, "aliae.yaml")
	cacheDirectory := filepath.Join(root, "jush", "aliae")
	require.NoError(t, os.WriteFile(configPath, []byte("cache: true\nalias: [{name: demo, value: first}]\n"), 0o600))

	first, err := cfg.LoadConfigWithCacheDirectory(configPath, cacheDirectory)
	require.NoError(t, err)
	assert.False(t, cfg.LastLoadUsedCache())
	require.Len(t, first.Aliae, 1)
	assert.Equal(t, "first", string(first.Aliae[0].Value))
	files, err := filepath.Glob(filepath.Join(cacheDirectory, "config-cache-*.gob"))
	require.NoError(t, err)
	require.Len(t, files, 1)
	assert.Equal(t, scriptState, state.Path("startup.state"))
	assert.NoFileExists(t, filepath.Join(filepath.Dir(scriptState), filepath.Base(files[0])))

	_, err = cfg.LoadConfigWithCacheDirectory(configPath, cacheDirectory)
	require.NoError(t, err)
	assert.True(t, cfg.LastLoadUsedCache())
	_, err = cfg.LoadConfigWithCacheDirectory(configPath, filepath.Join(root, "another-caller"))
	require.NoError(t, err)
	assert.False(t, cfg.LastLoadUsedCache())

	require.NoError(t, os.WriteFile(configPath, []byte("cache: true\nalias: [{name: demo, value: updated}]\n"), 0o600))
	updated, err := cfg.LoadConfigWithCacheDirectory(configPath, cacheDirectory)
	require.NoError(t, err)
	assert.False(t, cfg.LastLoadUsedCache())
	require.Len(t, updated.Aliae, 1)
	assert.Equal(t, "updated", string(updated.Aliae[0].Value))

	disabledDirectory := filepath.Join(root, "disabled")
	require.NoError(t, os.WriteFile(configPath, []byte("cache: false\n"), 0o600))
	_, err = cfg.LoadConfigWithCacheDirectory(configPath, disabledDirectory)
	require.NoError(t, err)
	assert.NoDirExists(t, disabledDirectory)
	_, err = cfg.LoadConfigWithCacheDirectory(configPath, "relative")
	assert.ErrorContains(t, err, "config cache directory must be absolute")
}

func TestLoadConfigCacheCreatesAndInvalidates(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	configFile := filepath.Join(root, "aliae.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(`cache: true
alias:
  - name: demo
    value: one
`), 0o600))

	first, err := cfg.LoadConfig(configFile)
	require.NoError(t, err)
	require.Len(t, first.Aliae, 1)
	assert.Equal(t, "one", string(first.Aliae[0].Value))
	assert.True(t, first.Cache)

	time.Sleep(2 * time.Millisecond)
	require.NoError(t, os.WriteFile(configFile, []byte(`cache: true
alias:
  - name: demo
    value: two
`), 0o600))

	second, err := cfg.LoadConfig(configFile)
	require.NoError(t, err)
	require.Len(t, second.Aliae, 1)
	assert.Equal(t, "two", string(second.Aliae[0].Value))
	assert.True(t, second.Cache)
}

func TestInitIncludesWrappedSectionsAndRefreshesWhenDirectoryChanges(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	configFile := filepath.Join(root, "aliae.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(`cache: true
alias: !include_dir ./optional
env: !include ./shared.yaml
script: !include ./shared.yaml
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(root, "shared.yaml"), []byte(`alias:
  - name: wrong_section
    value: wrong
env:
  - name: ALIAE_TEST_SECTION
    value: shared
script:
  - value: echo aliae-shared-script
`), 0o600))

	first := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, first, `export ALIAE_TEST_SECTION="shared"`)
	assert.Contains(t, first, "echo aliae-shared-script")
	assert.NotContains(t, first, "wrong_section")
	assert.NotContains(t, first, "optional")

	again := initpkg.Init(configFile, shell.BASH, true)
	assert.Equal(t, first, again)
	assert.True(t, cfg.LastLoadUsedCache())

	dir := filepath.Join(root, "optional")
	require.NoError(t, os.Mkdir(dir, 0o700))
	file := filepath.Join(dir, "alias.yaml")
	require.NoError(t, os.WriteFile(file, []byte(`alias:
  - name: optional
    value: loaded
env:
  - name: ALIAE_TEST_SECTION
    value: wrong
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "bare.yaml"), []byte(`- name: bare
  value: loaded
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "flow.yaml"), []byte(`alias: [{name: flow, value: loaded}]
`), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(dir, "env-only.yaml"), []byte(`env:
  - name: ALIAE_TEST_UNUSED
    value: unused
`), 0o600))

	created := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, created, `alias optional="loaded"`)
	assert.Contains(t, created, `alias bare="loaded"`)
	assert.Contains(t, created, `alias flow="loaded"`)
	assert.Contains(t, created, `export ALIAE_TEST_SECTION="shared"`)
	assert.NotContains(t, created, "wrong")
	assert.NotContains(t, created, "ALIAE_TEST_UNUSED")

	require.NoError(t, os.WriteFile(file, []byte(`alias:
  - name: optional
    value: updated
`), 0o600))
	edited := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, edited, `alias optional="updated"`)

	require.NoError(t, os.Remove(file))
	removed := initpkg.Init(configFile, shell.BASH, true)
	assert.NotContains(t, removed, "optional")
	assert.Contains(t, removed, `alias bare="loaded"`)
}

func TestLoadConfigCacheReevaluatesConditionalExtends(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	base := filepath.Join(root, "base.yaml")
	configFile := filepath.Join(root, "aliae.yaml")
	require.NoError(t, os.WriteFile(base, []byte(`alias:
  - name: base
    value: base
`), 0o600))
	require.NoError(t, os.WriteFile(configFile, []byte(`cache: true
extends:
  - path: ./base.yaml
    if: hasCommandNoCache "aliae-cache-volatile-cmd"
alias:
  - name: child
    value: child
`), 0o600))

	first := initpkg.Init(configFile, shell.BASH, true)
	assert.NotContains(t, first, `alias base="base"`)
	assert.Contains(t, first, `alias child="child"`)

	originalPath := os.Getenv("PATH")
	tempDir := t.TempDir()
	commandFile := filepath.Join(tempDir, "aliae-cache-volatile-cmd")
	content := []byte("#!/bin/sh\nexit 0\n")
	if runtime.GOOS == "windows" {
		commandFile += ".cmd"
		content = []byte("@echo off\r\nexit /b 0\r\n")
	}
	require.NoError(t, os.WriteFile(commandFile, content, 0o700))
	require.NoError(t, os.Setenv("PATH", tempDir+string(os.PathListSeparator)+originalPath))

	second := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, second, `alias base="base"`)
	assert.Contains(t, second, `alias child="child"`)
}

func TestLoadConfigCacheRecomputesVarsOnCacheHit(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	configFile := filepath.Join(root, "aliae.yaml")
	require.NoError(t, os.WriteFile(configFile, []byte(`cache: true
var:
  - name: ENABLED
    value: true
env:
  - name: CACHE_VAR_TEST
    value: ok
    if: .Var.ENABLED
`), 0o600))

	first := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, first, `export CACHE_VAR_TEST="ok"`)
	assert.False(t, cfg.LastLoadUsedCache())

	shell.ResetRenderOutput()
	second := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, second, `export CACHE_VAR_TEST="ok"`)
	assert.True(t, cfg.LastLoadUsedCache())
}

func TestLoadConfigCacheSeparatesConditionalExtendsByShell(t *testing.T) {
	t.Setenv("HOME", t.TempDir())

	root := t.TempDir()
	bashConfig := filepath.Join(root, "bash.yml")
	pwshConfig := filepath.Join(root, "pwsh.yml")
	configFile := filepath.Join(root, "aliae.yaml")

	require.NoError(t, os.WriteFile(bashConfig, []byte(`script:
  - value: echo bash-only
`), 0o600))
	require.NoError(t, os.WriteFile(pwshConfig, []byte(`script:
  - value: Write-Host pwsh-only
`), 0o600))
	require.NoError(t, os.WriteFile(configFile, []byte(`cache: true
extends:
  - path: ./bash.yml
    if: eq .Shell "bash"
  - path: ./pwsh.yml
    if: eq .Shell "pwsh"
`), 0o600))

	bashInit := initpkg.Init(configFile, shell.BASH, true)
	assert.Contains(t, bashInit, "echo bash-only")
	assert.NotContains(t, bashInit, "Write-Host pwsh-only")
	assert.False(t, cfg.LastLoadUsedCache())

	pwshInit := initpkg.Init(configFile, shell.PWSH, true)
	assert.Contains(t, pwshInit, "Write-Host pwsh-only")
	assert.NotContains(t, pwshInit, "echo bash-only")
	assert.False(t, cfg.LastLoadUsedCache())
}
