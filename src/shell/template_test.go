package shell

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/jandedobbeleer/aliae/src/context"
	"github.com/stretchr/testify/assert"
)

func TestFormatString(t *testing.T) {
	text := `{{ formatString .Value}}`
	cases := []struct {
		Case     string
		Value    any
		Expected string
	}{
		{
			Case:     "string",
			Value:    "hello",
			Expected: `"hello"`,
		},
		{
			Case:     "bool",
			Value:    true,
			Expected: `true`,
		},
		{
			Case:     "int",
			Value:    32,
			Expected: `32`,
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: BASH})
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

// This tests both formatArray and splitString
func TestFormatArray(t *testing.T) {
	text := `{{ formatArray .Value }}`
	textDelim := `{{ formatArray .Value .Delim }}`
	cases := []struct {
		Case     string
		Value    any
		Expected string
		Delim    string
	}{
		{
			Case:     "string",
			Value:    "hello",
			Expected: `"hello"`,
		},
		{
			Case:     "Multiple Strings",
			Value:    "hello world, I am a long string",
			Expected: `"hello" "world," "I" "am" "a" "long" "string"`,
		},
		{
			Case: "Multiline String",
			Value: `hello
world
I
am
a
multiline
string`,
			Expected: `"hello" "world" "I" "am" "a" "multiline" "string"`,
		},
		{
			Case: "Single Line Starts with newline",
			Value: `
hello world I am a long string`,
			Expected: `"hello" "world" "I" "am" "a" "long" "string"`,
		},
		{
			Case:     "Single line with delimiter",
			Value:    `hello world I am a long string`,
			Delim:    ",",
			Expected: `"hello","world","I","am","a","long","string"`,
		},
		{
			Case: "Multiline with delimiter",
			Value: `hello
I
am
a
mutliline
string`,
			Delim:    ";",
			Expected: `"hello";"I";"am";"a";"mutliline";"string"`,
		},
		{
			Case:     "bool",
			Value:    true,
			Expected: `true`,
		},
		{
			Case:     "int",
			Value:    32,
			Expected: `32`,
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: BASH})
		var got string
		if tc.Delim == "" {
			got, _ = parse(text, tc)
		} else {
			got, _ = parse(textDelim, tc)
		}
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestEscapeString(t *testing.T) {
	text := `{{ escapeString .Value}}`
	cases := []struct {
		Case     string
		Shell    string
		Value    any
		Expected string
	}{
		{
			Case:     "string",
			Value:    `hello`,
			Expected: `hello`,
		},
		{
			Case:     "string with quotes",
			Value:    `hello "world"`,
			Expected: `hello \"world\"`,
		},
		{
			Case:     "string with backslashes",
			Value:    `hello \world`,
			Expected: `hello \\world`,
		},
		{
			Case:     "template",
			Value:    Template(`hello "world"`),
			Expected: `hello \"world\"`,
		},
		{
			Case:     "PowerShell: string",
			Shell:    PWSH,
			Value:    `hello`,
			Expected: `hello`,
		},
		{
			Case:     "PowerShell: string with quotes",
			Shell:    PWSH,
			Value:    `hello "world"`,
			Expected: "hello `\"world`\"",
		},
		{
			Case:     "PowerShell: string with backticks",
			Shell:    PWSH,
			Value:    "hello `world",
			Expected: "hello ``world",
		},
		{
			Case:     "PowerShell: template",
			Shell:    PWSH,
			Value:    Template(`hello "world"`),
			Expected: "hello `\"world`\"",
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: tc.Shell})
		if len(tc.Shell) == 0 {
			tc.Shell = BASH
		}
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestMatch(t *testing.T) {
	text := `{{ match .Variable "hello" "world"}}`
	cases := []struct {
		Case     string
		Variable string
		Expected string
	}{
		{
			Case:     "match",
			Variable: "hello",
			Expected: `true`,
		},
		{
			Case:     "match",
			Variable: "world",
			Expected: `true`,
		},
		{
			Case:     "noMatch",
			Variable: "goodbye",
			Expected: `false`,
		},
	}

	for _, tc := range cases {
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestTemplateHostname(t *testing.T) {
	text := `{{ .Hostname }}`
	useRuntime(t, &context.Runtime{Shell: BASH, Hostname: "my-host"})

	got, err := parse(text, context.GetCurrent())
	assert.NoError(t, err)
	assert.Equal(t, "my-host", got)
}

func TestTemplateWSL(t *testing.T) {
	text := `{{ .WSL }}`
	useRuntime(t, &context.Runtime{Shell: BASH, WSL: true})

	got, err := parse(text, context.GetCurrent())
	assert.NoError(t, err)
	assert.Equal(t, "true", got)
}

func TestTemplateShellLike(t *testing.T) {
	text := `{{ .ShellLike }}`
	useRuntime(t, &context.Runtime{Shell: BASH, ShellLike: true})

	got, err := parse(text, context.GetCurrent())
	assert.NoError(t, err)
	assert.Equal(t, "true", got)
}

func TestSetArg(t *testing.T) {
	text := `{{ setArg "TARGET_HOST" .Index }}`
	cases := []struct {
		Case     string
		Shell    string
		Index    any
		Expected string
	}{
		{Case: "bash", Shell: BASH, Index: 1, Expected: "TARGET_HOST=$1"},
		{Case: "zsh", Shell: ZSH, Index: 1, Expected: "TARGET_HOST=$1"},
		{Case: "fish", Shell: FISH, Index: 1, Expected: "set TARGET_HOST $argv[1]"},
		{Case: "pwsh", Shell: PWSH, Index: 1, Expected: "$TARGET_HOST = $args[0]"},
		{Case: "powershell", Shell: POWERSHELL, Index: 1, Expected: "$TARGET_HOST = $args[0]"},
		{Case: "nu", Shell: NU, Index: 1, Expected: "$TARGET_HOST = $args.0"},
		{Case: "xonsh", Shell: XONSH, Index: 1, Expected: "TARGET_HOST=$argv[1]"},
		{Case: "tcsh", Shell: TCSH, Index: 1, Expected: "set TARGET_HOST=$1"},
		{Case: "cmd", Shell: CMD, Index: 1, Expected: "set TARGET_HOST=%1"},
		{Case: "string index", Shell: BASH, Index: "2", Expected: "TARGET_HOST=$2"},
		{Case: "invalid index", Shell: BASH, Index: "nope", Expected: ""},
		{Case: "unknown shell", Shell: "unknown", Index: 1, Expected: ""},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: tc.Shell})
		got, err := parse(text, tc)
		assert.NoError(t, err)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestTemplateEnv(t *testing.T) {
	text := `{{ .Env.DOTFILES }}`
	useRuntime(t, &context.Runtime{
		Shell: BASH,
		Env: map[string]string{
			"DOTFILES": "/home/test/.dotfiles",
		},
	})

	got, err := parse(text, context.GetCurrent())
	assert.NoError(t, err)
	assert.Equal(t, "/home/test/.dotfiles", got)
}

func TestTemplateEnvMissingValueBehavesAsEmptyString(t *testing.T) {
	text := `{{ eq .Env.TMUX "" }}`
	useRuntime(t, &context.Runtime{
		Shell: BASH,
		Env: map[string]string{
			"DOTFILES": "/home/test/.dotfiles",
		},
	})

	got, err := parse(text, context.GetCurrent())
	assert.NoError(t, err)
	assert.Equal(t, "true", got)
}

func TestHasCommand(t *testing.T) {
	text := `{{ hasCommand .Command}}`
	t.Cleanup(clearHasCommandCache)
	clearHasCommandCache()

	cases := []struct {
		Case     string
		Command  string
		Expected string
	}{
		{
			Case:     "hasCommand",
			Command:  "go",
			Expected: `true`,
		},
		{
			Case:     "noCommand",
			Command:  "notACommand",
			Expected: `false`,
		},
	}

	for _, tc := range cases {
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestHasCommandUsesCache(t *testing.T) {
	commandName := "aliae-hascommand-cache-test"
	tempDir := t.TempDir()
	originalPath := os.Getenv("PATH")

	t.Cleanup(func() {
		_ = os.Setenv("PATH", originalPath)
		clearHasCommandCache()
	})
	clearHasCommandCache()

	missing, err := parse(`{{ hasCommand .Command }}`, struct{ Command string }{Command: commandName})
	assert.NoError(t, err)
	assert.Equal(t, "false", missing)

	commandFile := filepath.Join(tempDir, commandName+executableExtension())
	content := []byte("#!/bin/sh\nexit 0\n")
	if runtime.GOOS == "windows" {
		content = []byte("@echo off\r\nexit /b 0\r\n")
	}
	assert.NoError(t, os.WriteFile(commandFile, content, 0o700))

	sep := string(os.PathListSeparator)
	assert.NoError(t, os.Setenv("PATH", tempDir+sep+originalPath))

	// Cached result remains false even though command is now available in PATH.
	stillMissing, err := parse(`{{ hasCommand .Command }}`, struct{ Command string }{Command: commandName})
	assert.NoError(t, err)
	assert.Equal(t, "false", stillMissing)

	clearHasCommandCache()
	found, err := parse(`{{ hasCommand .Command }}`, struct{ Command string }{Command: commandName})
	assert.NoError(t, err)
	assert.Equal(t, "true", found)
}

func TestHasCommandNoCacheBypassesCache(t *testing.T) {
	commandName := "aliae-hascommand-nocache-test"
	tempDir := t.TempDir()
	originalPath := os.Getenv("PATH")

	t.Cleanup(func() {
		_ = os.Setenv("PATH", originalPath)
		clearHasCommandCache()
	})
	clearHasCommandCache()

	missingCached, err := parse(`{{ hasCommand .Command }}`, struct{ Command string }{Command: commandName})
	assert.NoError(t, err)
	assert.Equal(t, "false", missingCached)

	commandFile := filepath.Join(tempDir, commandName+executableExtension())
	content := []byte("#!/bin/sh\nexit 0\n")
	if runtime.GOOS == "windows" {
		content = []byte("@echo off\r\nexit /b 0\r\n")
	}
	assert.NoError(t, os.WriteFile(commandFile, content, 0o700))

	sep := string(os.PathListSeparator)
	assert.NoError(t, os.Setenv("PATH", tempDir+sep+originalPath))

	stillMissingCached, err := parse(`{{ hasCommand .Command }}`, struct{ Command string }{Command: commandName})
	assert.NoError(t, err)
	assert.Equal(t, "false", stillMissingCached)

	foundNoCache, err := parse(`{{ hasCommandNoCache .Command }}`, struct{ Command string }{Command: commandName})
	assert.NoError(t, err)
	assert.Equal(t, "true", foundNoCache)
}

// writeFakeWslpath drops a script named "wslpath" (plus a Windows-executable
// extension when needed) into a temporary directory. The script prints output
// and exits with exitCode.
func writeFakeWslpath(t *testing.T, output string, exitCode int) string {
	t.Helper()

	dir := t.TempDir()
	if runtime.GOOS == "windows" {
		script := "@echo off\r\n"
		if output != "" {
			script += "echo " + output + "\r\n"
		}
		script += fmt.Sprintf("exit /b %d\r\n", exitCode)
		assert.NoError(t, os.WriteFile(filepath.Join(dir, "wslpath.cmd"), []byte(script), 0o755))

		return dir
	}

	script := "#!/bin/sh\n"
	if output != "" {
		script += "echo " + output + "\n"
	}
	script += fmt.Sprintf("exit %d\n", exitCode)
	assert.NoError(t, os.WriteFile(filepath.Join(dir, "wslpath"), []byte(script), 0o755))

	return dir
}

func TestWslPath(t *testing.T) {
	originalPath := os.Getenv("PATH")
	t.Cleanup(func() { _ = os.Setenv("PATH", originalPath) })

	t.Run("wslpath not on PATH returns the input unchanged", func(t *testing.T) {
		assert.NoError(t, os.Setenv("PATH", t.TempDir()))

		assert.Equal(t, `C:\Documents\theme.omp.yml`, wslPath(`C:\Documents\theme.omp.yml`))
	})

	t.Run("wslpath converts the path", func(t *testing.T) {
		dir := writeFakeWslpath(t, "/mnt/c/Documents/theme.omp.yml", 0)
		assert.NoError(t, os.Setenv("PATH", dir+string(os.PathListSeparator)+originalPath))

		assert.Equal(t, "/mnt/c/Documents/theme.omp.yml", wslPath(`C:\Documents\theme.omp.yml`))
	})

	t.Run("wslpath failure returns the input unchanged", func(t *testing.T) {
		dir := writeFakeWslpath(t, "", 1)
		assert.NoError(t, os.Setenv("PATH", dir+string(os.PathListSeparator)+originalPath))

		assert.Equal(t, `C:\Documents\theme.omp.yml`, wslPath(`C:\Documents\theme.omp.yml`))
	})
}

func TestDirAccessible(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	assert.NoError(t, os.WriteFile(file, []byte("hello"), 0o644))

	text := `{{ dirAccessible .Path }}`
	cases := []struct {
		Case     string
		Path     string
		Expected string
	}{
		{
			Case:     "existing directory",
			Path:     dir,
			Expected: `true`,
		},
		{
			Case:     "existing file, not a directory",
			Path:     file,
			Expected: `false`,
		},
		{
			Case:     "nonexistent path",
			Path:     filepath.Join(dir, "does-not-exist"),
			Expected: `false`,
		},
	}

	for _, tc := range cases {
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestPathAccessible(t *testing.T) {
	dir := t.TempDir()
	file := filepath.Join(dir, "file.txt")
	assert.NoError(t, os.WriteFile(file, []byte("hello"), 0o644))

	text := `{{ pathAccessible .Path }}`
	cases := []struct {
		Case     string
		Path     string
		Expected string
	}{
		{
			Case:     "existing directory",
			Path:     dir,
			Expected: `true`,
		},
		{
			Case:     "existing file",
			Path:     file,
			Expected: `true`,
		},
		{
			Case:     "nonexistent path",
			Path:     filepath.Join(dir, "does-not-exist"),
			Expected: `false`,
		},
	}

	for _, tc := range cases {
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestFileExists(t *testing.T) {
	text := `{{ fileExists .Path }}`
	tempDir := t.TempDir()
	useRuntime(t, &context.Runtime{Shell: BASH, Home: tempDir})
	relExisting := filepath.Join(tempDir, ".cache", "aliae")
	absExisting := filepath.Join(tempDir, "absolute.txt")
	assert.NoError(t, os.MkdirAll(filepath.Dir(relExisting), 0o700))
	assert.NoError(t, os.WriteFile(relExisting, []byte("ok"), 0o600))
	assert.NoError(t, os.WriteFile(absExisting, []byte("ok"), 0o600))

	t.Cleanup(clearPathExistsCache)

	cases := []struct {
		Case     string
		Path     string
		Expected string
	}{
		{
			Case:     "relative to home file exists",
			Path:     ".cache/aliae",
			Expected: "true",
		},
		{
			Case:     "absolute file exists",
			Path:     absExisting,
			Expected: "true",
		},
		{
			Case:     "relative file does not exist",
			Path:     ".cache/missing",
			Expected: "false",
		},
	}

	for _, tc := range cases {
		clearPathExistsCache()
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}

	cached := filepath.Join(tempDir, "cached.txt")
	clearPathExistsCache()
	initial, _ := parse(text, struct{ Path string }{Path: "cached.txt"})
	assert.Equal(t, "false", initial, "cached non-existent file")
	assert.NoError(t, os.WriteFile(cached, []byte("now exists"), 0o600))
	cachedResult, _ := parse(text, struct{ Path string }{Path: "cached.txt"})
	assert.Equal(t, "false", cachedResult, "should reuse cached result")
}

func TestDirExists(t *testing.T) {
	text := `{{ dirExists .Path }}`
	testDirExistsTemplate(t, text)
}

func TestFileExistsAndDirExistsShareCache(t *testing.T) {
	tempDir := t.TempDir()
	useRuntime(t, &context.Runtime{Shell: BASH, Home: tempDir})
	target := filepath.Join(tempDir, "target")
	assert.NoError(t, os.MkdirAll(target, 0o700))

	t.Cleanup(clearPathExistsCache)
	clearPathExistsCache()

	fileCheck, _ := parse(`{{ fileExists .Path }}`, struct{ Path string }{Path: target})
	assert.Equal(t, "false", fileCheck)

	// dirExists should read the same cached stat result and report directory truthfully.
	dirCheck, _ := parse(`{{ dirExists .Path }}`, struct{ Path string }{Path: target})
	assert.Equal(t, "true", dirCheck)
}

func testDirExistsTemplate(t *testing.T, text string) {
	t.Helper()
	tempDir := t.TempDir()
	useRuntime(t, &context.Runtime{Shell: BASH, Home: tempDir})
	relDir := filepath.Join(tempDir, ".cache", "aliae")
	absDir := filepath.Join(tempDir, "absolute-dir")
	assert.NoError(t, os.MkdirAll(relDir, 0o700))
	assert.NoError(t, os.MkdirAll(absDir, 0o700))

	t.Cleanup(clearPathExistsCache)

	cases := []struct {
		Case     string
		Path     string
		Expected string
	}{
		{
			Case:     "relative to home directory exists",
			Path:     ".cache/aliae",
			Expected: "true",
		},
		{
			Case:     "absolute directory exists",
			Path:     absDir,
			Expected: "true",
		},
		{
			Case:     "directory does not exist",
			Path:     ".cache/missing-dir",
			Expected: "false",
		},
	}

	for _, tc := range cases {
		clearPathExistsCache()
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}

func TestProgress(t *testing.T) {
	text := `{{ progress .Value }}`
	cases := []struct {
		Case     string
		Shell    string
		Value    any
		Expected string
	}{
		{
			Case:     "bash percentage",
			Shell:    BASH,
			Value:    71,
			Expected: `printf '\033]9;4;1;71\007'`,
		},
		{
			Case:     "bash reset",
			Shell:    BASH,
			Value:    "reset",
			Expected: `printf '\033]9;4;0;0\007'`,
		},
		{
			Case:     "pwsh percentage",
			Shell:    PWSH,
			Value:    71,
			Expected: `[Console]::Out.Write("$([char]27)]9;4;1;71$([char]7)")`,
		},
		{
			Case:     "powershell reset",
			Shell:    POWERSHELL,
			Value:    "reset",
			Expected: `[Console]::Out.Write("$([char]27)]9;4;0;0$([char]7)")`,
		},
		{
			Case:     "string percentage",
			Shell:    BASH,
			Value:    "100",
			Expected: `printf '\033]9;4;1;100\007'`,
		},
		{
			Case:     "invalid input",
			Shell:    BASH,
			Value:    "abc",
			Expected: ``,
		},
		{
			Case:     "out of range",
			Shell:    BASH,
			Value:    101,
			Expected: ``,
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: tc.Shell})
		got, _ := parse(text, tc)
		assert.Equal(t, tc.Expected, got, tc.Case)
	}
}
