package commandcache

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"golang.org/x/sys/windows"
)

// ColdLookup shares a directory index across cold probes during one config load.
type ColdLookup struct {
	names       map[string]map[string]struct{}
	directories []string
	extensions  []string
	environment lookupEnvironment
	enabled     bool
}

type lookupEnvironment struct {
	path, pathExt, cwd string
	skipCurrent        bool
}

// LookPath uses the Windows index when the search can preserve Go's lookup rules.
func (cold *ColdLookup) LookPath(name string) (string, error) {
	if !indexableName(name) {
		return exec.LookPath(name)
	}
	cwd, err := os.Getwd()
	if err != nil {
		return exec.LookPath(name)
	}
	_, skipCurrent := os.LookupEnv("NoDefaultCurrentDirectoryInExePath")
	environment := lookupEnvironment{os.Getenv("PATH"), os.Getenv("PATHEXT"), cwd, skipCurrent}
	if cold.names == nil || cold.environment != environment {
		cold.reset(environment)
	}
	if !cold.enabled || !skipCurrent && cold.mayContain(cwd, name) {
		// Go resolves implicit current-directory matches and ErrDot.
		return exec.LookPath(name)
	}
	for _, directory := range cold.directories {
		if !cold.mayContain(directory, name) {
			continue
		}
		// Ask Go to verify the candidate and select its extension.
		if path, err := exec.LookPath(filepath.Join(directory, name)); err == nil {
			return path, nil
		}
	}
	return "", &exec.Error{Name: name, Err: exec.ErrNotFound}
}

func (cold *ColdLookup) reset(environment lookupEnvironment) {
	*cold = ColdLookup{environment: environment, names: make(map[string]map[string]struct{})}
	for _, directory := range filepath.SplitList(environment.path) {
		if directory == "" {
			continue
		}
		if !filepath.IsAbs(directory) {
			return
		}
		cold.directories = append(cold.directories, filepath.Clean(directory))
	}
	cold.extensions, cold.enabled = lookupExtensions(environment.pathExt)
}

func (cold *ColdLookup) mayContain(directory, name string) bool {
	names, indexed := cold.names[directory]
	if !indexed {
		names = readDirectoryNames(directory)
		cold.names[directory] = names
	}
	if names == nil {
		return true
	}
	key := foldedName(name)
	if _, found := names[key]; found {
		return true
	}
	for _, extension := range cold.extensions {
		if _, found := names[key+extension]; found {
			return true
		}
	}
	return false
}

func indexableName(name string) bool {
	const allowed = "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789._-"
	return filepath.IsLocal(name) && !strings.HasSuffix(name, ".") && strings.Trim(name, allowed) == ""
}

func foldedName(name string) string { return strings.ToUpper(strings.ToLower(name)) }

// lookupExtensions limits the index to conventional forms of PATHEXT.
// Go still resolves extension order and verifies the selected candidate.
func lookupExtensions(value string) ([]string, bool) {
	if value == "" {
		return []string{".COM", ".EXE", ".BAT", ".CMD"}, true
	}
	var extensions []string
	for extension := range strings.SplitSeq(value, ";") {
		if extension == "" {
			continue
		}
		if !strings.HasPrefix(extension, ".") {
			extension = "." + extension
		}
		if !indexableName("name" + extension) {
			return nil, false
		}
		extensions = append(extensions, foldedName(extension))
	}
	return extensions, true
}

// readDirectoryNames includes Win32 short names. A nil result asks the caller
// to probe this directory normally instead of treating it as empty.
func readDirectoryNames(directory string) map[string]struct{} {
	if strings.HasPrefix(directory, `\\`) {
		return nil
	}
	pattern, err := windows.UTF16PtrFromString(filepath.Join(directory, "*"))
	if err != nil {
		return nil
	}
	var data windows.Win32finddata
	handle, err := windows.FindFirstFile(pattern, &data)
	if err != nil {
		return nil
	}
	defer func() { _ = windows.FindClose(handle) }()

	names := make(map[string]struct{})
	for {
		names[foldedName(windows.UTF16ToString(data.FileName[:]))] = struct{}{}
		if data.AlternateFileName[0] != 0 {
			names[foldedName(windows.UTF16ToString(data.AlternateFileName[:]))] = struct{}{}
		}
		err := windows.FindNextFile(handle, &data)
		if errors.Is(err, windows.ERROR_NO_MORE_FILES) {
			return names
		}
		if err != nil {
			return nil
		}
	}
}
