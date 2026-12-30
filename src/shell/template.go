package shell

import (
	"bytes"
	"fmt"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"text/template"
	"time"

	"github.com/jandedobbeleer/aliae/src/context"
	"github.com/jandedobbeleer/aliae/src/filesystem"
)

type Template string

var (
	// Template helper caches are process-global and intentionally ephemeral.
	// The CLI is expected to finish quickly (sub-second target), so cache
	// lifetime is bounded to the process and tuned for startup throughput.
	hasCommandCache = map[string]bool{}

	pathExistsCache = map[string]pathInfo{}

	templateRuntime atomic.Pointer[context.Runtime]
)

type pathInfo struct {
	exists bool
	isDir  bool
}

func (t Template) Parse() Template {
	value, err := parse(string(t), currentRuntime())
	if err != nil {
		return t
	}

	return Template(value)
}

func (t Template) ParseWithRuntime(current *context.Runtime) Template {
	restore := SetTemplateRuntime(current)
	defer restore()

	value, err := parse(string(t), current)
	if err != nil {
		return t
	}

	return Template(value)
}

func (t Template) String() string {
	return string(t.Parse())
}

func parse(text string, ctx any) (string, error) {
	if !strings.Contains(text, "{{") || !strings.Contains(text, "}}") {
		return text, nil
	}

	ctx = templateContext(ctx)

	parsedTemplate, err := template.New("alias").Option("missingkey=zero").Funcs(shellTemplateFuncMap).Parse(text)
	if err != nil {
		return "", err
	}

	buffer := new(bytes.Buffer)
	defer buffer.Reset()

	err = parsedTemplate.Execute(buffer, ctx)
	if err != nil {
		return "", err
	}

	return buffer.String(), nil
}

func SetTemplateRuntime(current *context.Runtime) func() {
	previous := templateRuntime.Swap(current)

	return func() {
		templateRuntime.Store(previous)
	}
}

func currentTemplateRuntime() *context.Runtime {
	current := templateRuntime.Load()
	if current != nil {
		return current
	}

	return currentRuntime()
}

func formatString(variable any) any {
	switch variable.(type) {
	case string, Template, Option:
		return fmt.Sprintf(`"%s"`, escapeString(variable))
	default:
		return variable
	}
}

func splitString(variable any) any {
	switch variable := variable.(type) {
	case string:
		variable = strings.TrimSpace(variable)
		if len(variable) == 0 {
			return []string{variable}
		}

		if strings.Contains(variable, "\n") {
			return strings.Split(variable, "\n")
		}

		return strings.Fields(variable)
	case Template:
		return splitString(variable.String())
	default:
		return variable
	}
}

func formatArray(variable any, delim ...string) any {
	delimiter := " "
	if len(delim) > 0 {
		delimiter = delim[0]
	}

	switch variable := variable.(type) {
	case string:
		split := splitString(variable).([]string)
		array := []string{}

		for _, value := range split {
			array = append(array, formatString(value).(string))
		}

		return strings.Join(array, delimiter)
	case Template:
		return formatArray(variable.String())
	default:
		return variable
	}
}

func escapeString(variable any) any {
	switch v := variable.(type) {
	case Template:
		value := v.String()
		return formatStrategyForShell(currentShellName()).EscapeString(value)
	case string:
		return formatStrategyForShell(currentShellName()).EscapeString(v)
	default:
		return variable
	}
}

func match(variable string, values ...string) bool {
	return slices.Contains(values, variable)
}

func hasCommand(command string) bool {
	cached, ok := hasCommandCache[command]
	if ok {
		return cached
	}

	current := currentTemplateRuntime()
	search := exec.LookPath
	if current != nil && current.CommandSearch != nil {
		search = current.CommandSearch.LookPath
	}
	observe := func(name string) (string, error) {
		return observeCommandLookup(current, name, search)
	}
	var result bool
	if current != nil && current.CommandCache != nil {
		result = current.CommandCache.Lookup(command, observe)
	} else {
		_, err := observe(command)
		result = err == nil
	}

	hasCommandCache[command] = result

	return result
}

func hasCommandNoCache(command string) bool {
	_, err := observeCommandLookup(currentTemplateRuntime(), command, exec.LookPath)
	return err == nil
}

func observeCommandLookup(current *context.Runtime, command string, search func(string) (string, error)) (string, error) {
	if current != nil && current.CommandLookupObserver != nil {
		start := time.Now()
		path, err := search(command)
		current.CommandLookupObserver(command, err == nil, time.Since(start))
		return path, err
	}
	return search(command)
}

// wslPath converts a Windows path to its WSL equivalent via the wslpath binary.
// wslpath only exists inside WSL's interop layer, so its presence on PATH is
// itself the WSL signal; path is returned unchanged when the binary isn't found
// or fails to convert it.
func wslPath(path string) string {
	return context.WSLPath(path)
}

func fileExists(path string) bool {
	info := pathExists(resolveFromHome(path))
	return info.exists && !info.isDir
}

func dirExists(path string) bool {
	info := pathExists(resolveFromHome(path))
	return info.exists && info.isDir
}

func pathAccessible(path string) bool {
	_, err := filesystem.StatWithTimeout(path, filesystem.StatTimeout())
	return err == nil && canReadPath(path)
}

func dirAccessible(path string) bool {
	info, err := filesystem.StatWithTimeout(path, filesystem.StatTimeout())
	return err == nil && info.IsDir() && canTraverseDir(path)
}

func pathExists(path string) pathInfo {
	if cached, ok := pathExistsCache[path]; ok {
		return cached
	}

	info, err := filesystem.StatWithTimeout(path, filesystem.StatTimeout())
	result := pathInfo{
		exists: err == nil,
		isDir:  err == nil && info.IsDir(),
	}

	pathExistsCache[path] = result

	return result
}

func resolveFromHome(path string) string {
	if filepath.IsAbs(path) || strings.HasPrefix(path, "/") {
		return path
	}

	current := currentTemplateRuntime()
	if current != nil && strings.TrimSpace(current.Home) != "" {
		return filepath.Join(current.Home, path)
	}

	return filepath.Join(context.Home(), path)
}

func clearPathExistsCache() {
	pathExistsCache = map[string]pathInfo{}
}

func clearHasCommandCache() {
	hasCommandCache = map[string]bool{}
}

// ResetTemplateCaches clears in-memory caches used by template helper functions.
func ResetTemplateCaches() {
	clearHasCommandCache()
	clearPathExistsCache()
}

func executableExtension() string {
	if runtime.GOOS == context.WINDOWS {
		return ".cmd"
	}

	return ""
}

func setArg(name string, index any) string {
	name = strings.TrimSpace(name)
	if name == "" {
		return ""
	}

	oneBasedIndex, ok := toPositiveInt(index)
	if !ok {
		return ""
	}

	return formatStrategyForShell(currentShellName()).FormatSetArg(name, oneBasedIndex)
}

func toPositiveInt(value any) (int, bool) {
	switch v := value.(type) {
	case int:
		return v, v > 0
	case int8:
		i := int(v)
		return i, i > 0
	case int16:
		i := int(v)
		return i, i > 0
	case int32:
		i := int(v)
		return i, i > 0
	case int64:
		i := int(v)
		return i, i > 0
	case uint:
		i := int(v)
		return i, i > 0
	case uint8:
		i := int(v)
		return i, i > 0
	case uint16:
		i := int(v)
		return i, i > 0
	case uint32:
		i := int(v)
		return i, i > 0
	case uint64:
		i := int(v)
		return i, i > 0
	case string:
		i, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			return 0, false
		}
		return i, i > 0
	default:
		return 0, false
	}
}

func isDir(path string) bool {
	info, err := filesystem.StatWithTimeout(path, filesystem.StatTimeout())
	if err != nil {
		return false
	}

	return info.IsDir()
}

func progress(value any) string {
	state := 1
	percentage := 0

	switch v := value.(type) {
	case int:
		percentage = v
	case int8:
		percentage = int(v)
	case int16:
		percentage = int(v)
	case int32:
		percentage = int(v)
	case int64:
		percentage = int(v)
	case uint:
		percentage = int(v)
	case uint8:
		percentage = int(v)
	case uint16:
		percentage = int(v)
	case uint32:
		percentage = int(v)
	case uint64:
		percentage = int(v)
	case string:
		text := strings.TrimSpace(v)
		if strings.EqualFold(text, "reset") {
			state = 0
			percentage = 0
			break
		}
		parsed, err := strconv.Atoi(text)
		if err != nil {
			return ""
		}
		percentage = parsed
	default:
		return ""
	}

	if percentage < 0 || percentage > 100 {
		return ""
	}

	return formatStrategyForShell(currentShellName()).FormatProgress(state, percentage)
}

func currentShellName() string {
	current := currentTemplateRuntime()
	if current == nil {
		return ""
	}

	return current.Shell
}
