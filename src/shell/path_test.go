package shell

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/jandedobbeleer/aliae/src/context"
	"github.com/stretchr/testify/assert"
)

func TestPath(t *testing.T) {
	cases := []struct {
		Case     string
		Shell    string
		Path     *Path
		OS       string
		Expected string
	}{
		{
			Case:  "Unknown shell",
			Shell: testShellUnknown,
			Path:  &Path{Value: testUsrLocalBin},
		},
		{
			Case:     "PWSH - single item",
			Shell:    PWSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `$env:PATH = "/usr/local/bin" + ':' + $env:PATH`,
		},
		{
			Case:     "PWSH - Windows converts separators",
			Shell:    PWSH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: "C:/Users/jan/.tools/bin"},
			Expected: testPathPwshWindows,
		},
		{
			Case:     "PWSH - Windows converts MSYS paths",
			Shell:    PWSH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: "/c/Users/jan/.tools/bin"},
			Expected: testPathPwshWindows,
		},
		{
			Case:     "PWSH - single item with template",
			Shell:    PWSH,
			Path:     &Path{Value: "{{ .Home }}/.tools/bin"},
			Expected: `$env:PATH = "/Users/jan/.tools/bin" + ':' + $env:PATH`,
		},
		{
			Case:  "PWSH - single item with blank line",
			Shell: PWSH,
			Path:  &Path{Value: testUsrLocalBin + "\n\n" + testUsrBin},
			Expected: `$env:PATH = "/usr/local/bin" + ':' + $env:PATH
$env:PATH = "/usr/bin" + ':' + $env:PATH`,
		},
		{
			Case:  "PWSH - multiple items",
			Shell: PWSH,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `$env:PATH = "/usr/local/bin" + ':' + $env:PATH
$env:PATH = "/usr/bin" + ':' + $env:PATH`,
		},
		{
			Case:     "CMD - single item",
			Shell:    CMD,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `os.setenv("PATH", "/usr/local/bin;" .. os.getenv("PATH"))`,
		},
		{
			Case:  "CMD - multiple items",
			Shell: CMD,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `os.setenv("PATH", "/usr/local/bin;" .. os.getenv("PATH"))
os.setenv("PATH", "/usr/bin;" .. os.getenv("PATH"))`,
		},
		{
			Case:     "FISH - single item",
			Shell:    FISH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `fish_add_path /usr/local/bin`,
		},
		{
			Case:  "FISH - multiple items",
			Shell: FISH,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `fish_add_path /usr/local/bin
fish_add_path /usr/bin`,
		},
		{
			Case:     "NU - single item",
			Shell:    NU,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `$env.PATH = ($env.PATH | prepend "/usr/local/bin")`,
		},
		{
			Case:     "NU - single item, already in PATH",
			Shell:    NU,
			Path:     &Path{Value: "/usr/local/bin/src"},
			Expected: "",
		},
		{
			Case:  "NU - multiple items",
			Shell: NU,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `$env.PATH = ($env.PATH | prepend "/usr/local/bin")
$env.PATH = ($env.PATH | prepend "/usr/bin")`,
		},
		{
			Case:  "NU - Windows",
			Shell: NU,
			OS:    context.WINDOWS,
			Path:  &Path{Value: testWindowsBins},
			Expected: `$env.Path = ($env.Path | prepend "C:\\bin")
$env.Path = ($env.Path | prepend "D:\\bin")`,
		},
		{
			Case:     "TCSH - single item",
			Shell:    TCSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `set path = ( /usr/local/bin $path );`,
		},
		{
			Case:  "TCSH - multiple items",
			Shell: TCSH,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `set path = ( /usr/local/bin $path );
set path = ( /usr/bin $path );`,
		},
		{
			Case:     "XONSH - single item",
			Shell:    XONSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `$PATH.add('/usr/local/bin', True, False)`,
		},
		{
			Case:  "XONSH - multiple items",
			Shell: XONSH,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `$PATH.add('/usr/local/bin', True, False)
$PATH.add('/usr/bin', True, False)`,
		},
		{
			Case:     "ZSH - single item",
			Shell:    ZSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `export PATH="/usr/local/bin:$PATH"`,
		},
		{
			Case:  "ZSH - multiple items",
			Shell: ZSH,
			Path:  &Path{Value: testUsrLocalBinAndUsrBin},
			Expected: `export PATH="/usr/local/bin:$PATH"
export PATH="/usr/bin:$PATH"`,
		},
		{
			Case:     "ZSH - Windows",
			Shell:    ZSH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `export PATH="/usr/local/bin;$PATH"`,
		},
		{
			Case:     "BASH - Windows",
			Shell:    BASH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: `export PATH="/usr/local/bin:$PATH"`,
		},
		{
			Case:     "BASH - Windows with home template",
			Shell:    BASH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: "{{ .Home }}/.tools/bin"},
			Expected: `export PATH="/Users/jan/.tools/bin:$PATH"`,
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: tc.Shell, Home: testHomeUnix, OS: tc.OS, Path: &context.Path{testUsrLocalBin + "/src"}})
		assert.Equal(t, tc.Expected, tc.Path.string(), tc.Case)
	}
}

func TestWSLConvertsPathAndCDPathEntries(t *testing.T) {
	dir := writeFakeWslpath(t, "/mnt/c/Users/jan/.tools/bin", 0)
	testPath := dir + string(os.PathListSeparator) + os.Getenv("PATH")

	cases := []struct {
		shell          string
		expectedPath   string
		expectedCDPath string
	}{
		{
			shell:          BASH,
			expectedPath:   `export PATH="/mnt/c/Users/jan/.tools/bin:$PATH"`,
			expectedCDPath: `export CDPATH="${CDPATH:+$CDPATH:}/mnt/c/Users/jan/.tools/bin"`,
		},
		{
			shell:          ZSH,
			expectedPath:   `export PATH="/mnt/c/Users/jan/.tools/bin:$PATH"`,
			expectedCDPath: `cdpath=( $cdpath /mnt/c/Users/jan/.tools/bin )`,
		},
		{
			shell:          FISH,
			expectedPath:   `fish_add_path /mnt/c/Users/jan/.tools/bin`,
			expectedCDPath: `set -g cdpath $cdpath /mnt/c/Users/jan/.tools/bin`,
		},
	}

	for _, tc := range cases {
		t.Run(tc.shell, func(t *testing.T) {
			// Rendering mutates the process environment with the simulated WSL delimiter.
			t.Setenv("PATH", testPath)
			t.Setenv("CDPATH", "")
			useRuntime(t, &context.Runtime{
				Shell:  tc.shell,
				OS:     context.LINUX,
				WSL:    true,
				Path:   &context.Path{},
				CDPath: &context.Path{},
			})

			path := &Path{Value: `C:\Users\jan\.tools\bin`}
			assert.Equal(t, tc.expectedPath, path.string())

			cdpath := &CDPath{Value: `C:\Users\jan\.tools\bin`}
			assert.Equal(t, tc.expectedCDPath, cdpath.string())
		})
	}
}

func TestPathRender(t *testing.T) {
	cases := []struct {
		Case           string
		Shell          string
		OS             string
		Expected       string
		Paths          Paths
		NonEmptyScript bool
	}{
		{
			Case:  "PWSH - No PATHS",
			Paths: Paths{},
			Shell: PWSH,
		},
		{
			Case: "PWSH - If false",
			Paths: Paths{
				&Path{Value: testUsrBin, If: `eq .Shell "fish"`},
			},
			Shell: PWSH,
		},
		{
			Case: "PWSH - If true",
			Paths: Paths{
				&Path{Value: testUsrBin, If: `eq .Shell "pwsh"`},
			},
			Shell:    PWSH,
			Expected: `$env:PATH = "/usr/bin" + ':' + $env:PATH`,
		},
		{
			Case: "PWSH - Windows path separators",
			Paths: Paths{
				&Path{Value: "C:/Users/jan/.tools/bin"},
			},
			Shell:    PWSH,
			OS:       context.WINDOWS,
			Expected: `$env:PATH = "C:\Users\jan\.tools\bin" + ';' + $env:PATH`,
		},
		{
			Case: "PWSH - 1 PATH definition",
			Paths: Paths{
				&Path{Value: testUsrBin},
			},
			Shell:    PWSH,
			Expected: `$env:PATH = "/usr/bin" + ':' + $env:PATH`,
		},
		{
			Case: "PWSH - Single PATH, non empty",
			Paths: Paths{
				&Path{Value: testUsrBin},
			},
			Shell:          PWSH,
			NonEmptyScript: true,
			Expected: `foo

$env:PATH = "/usr/bin" + ':' + $env:PATH`,
		},
		{
			Case: "PWSH - 2 PATH definitions",
			Paths: Paths{
				&Path{Value: testUsrBin},
				&Path{Value: testHomeUnix + "/.tools/bin"},
			},
			Shell: PWSH,
			Expected: `$env:PATH = "/usr/bin" + ':' + $env:PATH
$env:PATH = "/Users/jan/.tools/bin" + ':' + $env:PATH`,
		},
		{
			Case: "PWSH - 2 PATH definitions with conditional",
			Paths: Paths{
				&Path{Value: testUsrBin, If: `eq .Shell "fish"`},
				&Path{Value: testHomeUnix + "/.tools/bin"},
			},
			Shell:    PWSH,
			Expected: `$env:PATH = "/Users/jan/.tools/bin" + ':' + $env:PATH`,
		},
	}

	for _, tc := range cases {
		ResetRenderOutput()
		if tc.NonEmptyScript {
			WriteRenderOutput("foo")
		}
		useRuntime(t, &context.Runtime{Shell: tc.Shell, OS: tc.OS, Path: &context.Path{}})
		tc.Paths.Render()
		assert.Equal(t, tc.Expected, strings.TrimSpace(RenderOutputString()), tc.Case)
	}
}

func TestPathForce(t *testing.T) {
	cases := []struct {
		Case     string
		Shell    string
		Path     *Path
		OS       string
		Expected string
	}{
		{
			Case:  "Unknown shell",
			Shell: testShellUnknown,
			Path:  &Path{Value: testUsrLocalBin},
		},
		{
			Case:     "PWSH - Force",
			Shell:    PWSH,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `$env:PATH = "/usr/local/bin" + ':' + $env:PATH`,
		},
		{
			Case:     "PWSH - Not Force",
			Shell:    PWSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:     "CMD - Force",
			Shell:    CMD,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `os.setenv("PATH", "/usr/local/bin;" .. os.getenv("PATH"))`,
		},
		{
			Case:     "CMD - Not Force",
			Shell:    CMD,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:     "FISH - Force",
			Shell:    FISH,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `fish_add_path /usr/local/bin`,
		},
		{
			Case:     "FISH - Not Force",
			Shell:    FISH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:     "NU - Force",
			Shell:    NU,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `$env.PATH = ($env.PATH | prepend "/usr/local/bin")`,
		},
		{
			Case:     "NU - Not Force",
			Shell:    NU,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:  "NU - Windows Force",
			Shell: NU,
			OS:    context.WINDOWS,
			Path:  &Path{Value: testWindowsBins, Force: true},
			Expected: `$env.Path = ($env.Path | prepend "C:\\bin")
$env.Path = ($env.Path | prepend "D:\\bin")`,
		},
		{
			Case:     "NU - Windows Not Force",
			Shell:    NU,
			OS:       context.WINDOWS,
			Path:     &Path{Value: testWindowsBins},
			Expected: ``,
		},
		{
			Case:     "TCSH - Force",
			Shell:    TCSH,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `set path = ( /usr/local/bin $path );`,
		},
		{
			Case:     "TCSH - Not Force",
			Shell:    TCSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:     "XONSH - Force",
			Shell:    XONSH,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `$PATH.add('/usr/local/bin', True, False)`,
		},
		{
			Case:     "XONSH - Not Force",
			Shell:    XONSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:     "ZSH - Force",
			Shell:    ZSH,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `export PATH="/usr/local/bin:$PATH"`,
		},
		{
			Case:     "ZSH - Not Force",
			Shell:    ZSH,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
		{
			Case:     "ZSH - Windows Force",
			Shell:    ZSH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `export PATH="/usr/local/bin;$PATH"`,
		},
		{
			Case:     "BASH - Windows Force",
			Shell:    BASH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: testUsrLocalBin, Force: true},
			Expected: `export PATH="/usr/local/bin:$PATH"`,
		},
		{
			Case:     "ZSH - Windows Not Force",
			Shell:    ZSH,
			OS:       context.WINDOWS,
			Path:     &Path{Value: testUsrLocalBin},
			Expected: ``,
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{Shell: tc.Shell, Home: testHomeUnix, OS: tc.OS, Path: &context.Path{testUsrLocalBin, "C:\\bin", "D:\\bin"}})
		assert.Equal(t, tc.Expected, tc.Path.string(), tc.Case)
	}
}

func TestPathIfExists(t *testing.T) {
	home := t.TempDir()
	existing := filepath.Join(home, "existing-bin")
	missing := filepath.Join(home, "missing-bin")
	assert.NoError(t, os.MkdirAll(existing, 0o700))

	cases := []struct {
		Case     string
		Path     *Path
		Expected string
	}{
		{
			Case: "ifExists true keeps only existing entries",
			Path: &Path{
				Value:    Template(existing + "\n" + missing),
				IfExists: true,
			},
			Expected: `export PATH="` + existing + `:$PATH"`,
		},
		{
			Case: "ifExists false keeps current behavior",
			Path: &Path{
				Value:    Template(missing),
				IfExists: false,
			},
			Expected: `export PATH="` + missing + `:$PATH"`,
		},
	}

	for _, tc := range cases {
		useRuntime(t, &context.Runtime{
			Shell: BASH,
			Home:  home,
			Path:  &context.Path{},
		})
		assert.Equal(t, tc.Expected, tc.Path.string(), tc.Case)
	}
}

func TestPathWindowsMSYS2Normalization(t *testing.T) {
	t.Setenv("MSYSTEM", "MINGW64")

	path := &Path{Value: "{{ .Home }}/AppData/Local/Android/Sdk/platform-tools"}
	useRuntime(t, &context.Runtime{
		Shell: BASH,
		OS:    context.WINDOWS,
		Home:  testHomeWindows,
		Path:  &context.Path{},
	})

	got := path.string()
	assert.Equal(t, `export PATH="/c/Users/trajano/AppData/Local/Android/Sdk/platform-tools:$PATH"`, got)
}

func TestPathWindowsWithoutMSYS2Normalization(t *testing.T) {
	t.Setenv("MSYSTEM", "")

	path := &Path{Value: "{{ .Home }}/AppData/Local/Android/Sdk/platform-tools"}
	useRuntime(t, &context.Runtime{
		Shell: BASH,
		OS:    context.WINDOWS,
		Home:  testHomeWindows,
		Path:  &context.Path{},
	})

	got := path.string()
	assert.Equal(t, `export PATH="C:\Users\trajano/AppData/Local/Android/Sdk/platform-tools:$PATH"`, got)
}
