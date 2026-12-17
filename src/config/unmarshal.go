package config

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/lexer"
	"github.com/goccy/go-yaml/parser"
	"github.com/goccy/go-yaml/token"
	"github.com/jandedobbeleer/aliae/src/shell"
)

type Aliae struct {
	Git         GitConfig     `yaml:"git"`
	Cygpath     string        `yaml:"cygpath"`
	Extends     []Extend      `yaml:"extends,omitempty"`
	Aliae       shell.Aliae   `yaml:"alias"`
	Vars        Vars          `yaml:"var"`
	Envs        shell.Envs    `yaml:"env"`
	Paths       shell.Paths   `yaml:"path"`
	CDPaths     shell.CDPaths `yaml:"cdpath"`
	Scripts     shell.Scripts `yaml:"script"`
	Links       shell.Links   `yaml:"link"`
	Progress    Progress      `yaml:"progress,omitempty"`
	StatTimeout time.Duration `yaml:"stat_timeout"`
	Cache       bool          `yaml:"cache,omitempty"`

	progressWeightsPrepared   bool    `yaml:"-"`
	progressTotalWeightCached float64 `yaml:"-"`
	progressVarWeightCached   float64 `yaml:"-"`
}

type GitConfig struct {
	Config     string `yaml:"config"`
	RelativeTo string `yaml:"relativeTo"`
}

func aliaeUnmarshaler(a *Aliae, b []byte) error {
	data, err := includeUnmarshaler(b)
	if err != nil {
		return err
	}

	decoder := yaml.NewDecoder(
		bytes.NewBuffer(data),
		yaml.CustomUnmarshaler(templateUmarshaler),
		yaml.CustomUnmarshaler(progressUnmarshaler),
	)
	if err = decoder.Decode(a); err != nil {
		return err
	}

	if err = hydrateProgressFromYAML(a, data); err != nil {
		return err
	}

	return nil
}

// includeUnmarshaler handles unmarshaling of !include and !include_dir tags
func includeUnmarshaler(b []byte) ([]byte, error) {
	var inputs []string
	return expandIncludes(b, &inputs)
}

func expandIncludes(b []byte, inputs *[]string) ([]byte, error) {
	if legacyIncludesDisabled {
		return b, rejectLegacyIncludes(b)
	}

	newline := []byte("\n")

	s := bytes.Split(b, newline)
	tagNames := [][]byte{
		[]byte("!include_dir"),
		[]byte("!include"),
	}

	for i, line := range s {
		for _, tag := range tagNames {
			if !bytes.Contains(line, tag) {
				continue
			}

			parts := bytes.Fields(line)
			if len(parts) < 3 {
				return nil, fmt.Errorf("invalid %s directive: \n%s", tag, line)
			}

			tagIndex := bytes.Index(line, tag)
			argument := bytes.TrimSpace(line[tagIndex+len(tag):])
			content, ok := unquoteArgument(argument)
			if !ok {
				return nil, fmt.Errorf("invalid %s directive: \n%s", tag, line)
			}

			folder, condition, hasCondition := splitIncludeCondition(content)
			if hasCondition && shell.If(condition).Ignore() {
				s[i] = skippedIncludeLine(parts[0])
				break
			}

			path, err := validatePath(folder)
			if err != nil {
				return nil, err
			}

			section := strings.TrimSuffix(string(parts[0]), ":")
			if !includeSection(section) {
				section = ""
			}
			var data []byte
			if string(tag) == "!include_dir" {
				data, err = readIncludeDir(path, section, inputs)
			} else if data, err = os.ReadFile(path); err == nil {
				*inputs = append(*inputs, path)
				data, err = extractIncludeSection(data, section)
			}
			if err != nil {
				return nil, fmt.Errorf("include %s: %w", path, err)
			}
			if len(data) == 0 {
				s[i] = skippedIncludeLine(parts[0])
				break
			}

			splitted := bytes.Split(data, newline)
			for i, line := range splitted {
				splitted[i] = indent(line)
			}

			indented := bytes.Join(splitted, newline)

			result := parts[0][0:]

			switch string(result) {
			case "-":
				// check if we're in the list instead of the key
				// if so, drop the dash and start with a newline
				result = newline
			default:
				result = append(result, newline...)
			}

			result = append(result, indented...)

			s[i] = result
			break
		}
	}

	data := bytes.Join(s, newline)
	if len(data) == len(b) {
		return data, nil
	}

	return expandIncludes(data, inputs)
}

var legacyIncludesDisabled bool

func SetLegacyIncludesDisabled(disabled bool) {
	legacyIncludesDisabled = disabled
}

func LegacyIncludesDisabled() bool {
	return legacyIncludesDisabled
}

func rejectLegacyIncludes(data []byte) error {
	if !bytes.Contains(data, []byte("!include")) {
		return nil
	}

	for _, item := range lexer.Tokenize(string(data)) {
		if item.Type == token.TagType && (item.Value == "!include" || item.Value == "!include_dir") {
			return fmt.Errorf("%s is disabled by --no-legacy-includes (%s:%d)", item.Value, configPathCache, item.Position.Line)
		}
	}

	return nil
}

// unquoteArgument strips one matching pair of outer quotes from an include directive's
// argument, e.g. !include "path.yaml" or !include 'path.yaml if="hasCommand kubectl"'.
// The condition (if any) must live inside these same outer quotes: the raw YAML document
// must be syntactically valid before any of this preprocessing ever runs, so nothing may
// follow the quoted argument on the line. A double-quoted argument supports `\"` to embed a
// literal double quote; a single-quoted argument treats its content literally.
func unquoteArgument(argument []byte) (content string, ok bool) {
	if len(argument) == 0 {
		return "", false
	}

	quote := argument[0]
	if quote != '"' && quote != '\'' {
		// bare, unquoted argument: a plain YAML scalar can't carry a trailing
		// condition (that would be a second value on the same line), so the
		// whole argument is the path.
		return string(argument), true
	}

	if len(argument) < 2 {
		return "", false
	}

	if quote == '\'' {
		if argument[len(argument)-1] != '\'' {
			return "", false
		}

		return string(argument[1 : len(argument)-1]), true
	}

	var builder strings.Builder

	for idx := 1; idx < len(argument)-1; idx++ {
		if argument[idx] == '\\' && idx+1 < len(argument)-1 && argument[idx+1] == '"' {
			builder.WriteByte('"')
			idx++

			continue
		}

		builder.WriteByte(argument[idx])
	}

	if argument[len(argument)-1] != '"' {
		return "", false
	}

	return builder.String(), true
}

// splitIncludeCondition splits an unquoted include argument into its path and an optional
// trailing `if=<condition>` marker, e.g. `path.yaml if=hasCommand "kubectl"`.
func splitIncludeCondition(content string) (path, condition string, ok bool) {
	marker := " if="

	before, after, ok := strings.Cut(content, marker)
	if !ok {
		return content, "", false
	}

	return before, after, true
}

// skippedIncludeLine turns a skipped map include into a YAML null value and
// removes a skipped list include entirely.
func skippedIncludeLine(key []byte) []byte {
	if string(key) == "-" {
		return []byte{}
	}

	result := key[0:]
	result = append(result, []byte(" null")...)
	return result
}

func trimQuotes(s string) string {
	if len(s) < 2 {
		return s
	}

	if s[0] == '"' && s[len(s)-1] == '"' {
		return s[1 : len(s)-1]
	}

	return s
}

func indent(data []byte) []byte {
	newData := make([]byte, len(data)+2)
	newData[0] = ' '
	newData[1] = ' '

	copy(newData[2:], data)

	return newData
}

func readIncludeDir(dir, section string, inputs *[]string) ([]byte, error) {
	*inputs = append(*inputs, dir)
	files, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}

	var chunks [][]byte

	for _, file := range files {
		if file.IsDir() || !isYAMLExtension(file.Name()) {
			continue
		}

		path := filepath.Join(dir, file.Name())
		data, err := os.ReadFile(path)
		if err != nil {
			continue
		}
		*inputs = append(*inputs, path)
		data, err = extractIncludeSection(data, section)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
		if len(data) != 0 {
			chunks = append(chunks, data)
		}
	}

	return bytes.Join(chunks, []byte("\n")), nil
}

func extractIncludeSection(data []byte, section string) ([]byte, error) {
	if section == "" {
		return data, nil
	}

	// Inspect the YAML structure without decoding templates or nested include tags.
	file, err := parser.ParseBytes(data, 0)
	if err != nil || len(file.Docs) == 0 {
		return data, nil
	}
	mapping, ok := file.Docs[0].Body.(*ast.MappingNode)
	if !ok {
		return data, nil
	}

	wrapped := false
	var value ast.Node
	for _, entry := range mapping.Values {
		key := strings.Trim(entry.Key.String(), `"'`)
		wrapped = wrapped || includeSection(key)
		if key == section {
			value = entry.Value
		}
	}
	switch {
	case !wrapped:
		return data, nil
	case len(file.Docs) > 1:
		return nil, errors.New("multiple YAML documents in a section file")
	case value == nil || value.Type() == ast.NullType:
		return nil, nil
	}

	sequence, ok := value.(*ast.SequenceNode)
	if !ok {
		return []byte(value.String()), nil
	}
	if len(sequence.Values) == 0 {
		return nil, nil
	}

	// Match the indentation of bare list fragments before joining directory files.
	sequence.IsFlowStyle = false
	prefix := strings.Repeat(" ", sequence.GetToken().Position.Column-1)
	lines := strings.Split(sequence.String(), "\n")
	for i, line := range lines {
		lines[i] = strings.TrimPrefix(line, prefix)
	}
	return []byte(strings.Join(lines, "\n")), nil
}

func includeSection(key string) bool {
	switch key {
	case "alias", "env", "path", "cdpath", "script", "link":
		return true
	default:
		return false
	}
}

func validatePath(path string) (string, error) {
	path, err := resolveRelativePath(path, configPathCache)
	if err != nil {
		if isRemoteConfigPath(configPathCache) {
			return "", errors.New("remote files are not allowed to contain include directives")
		}

		return "", err
	}

	return path, nil
}

func resolveRelativePath(path, baseConfigPath string) (string, error) {
	// Allows for templating in the file path
	path = shell.Template(trimQuotes(path)).Parse().String()

	if filepath.IsAbs(path) {
		return path, nil
	}

	if len(baseConfigPath) == 0 {
		return "", errors.New("config file not found")
	}

	if isRemoteConfigPath(baseConfigPath) {
		return "", errors.New("remote files are not allowed to contain include directives")
	}

	// get the directory of the config file
	configPathCacheDir := filepath.Dir(baseConfigPath)

	// append the file to the directory
	path = filepath.Join(configPathCacheDir, path)

	return path, nil
}

// Resolve a path against the selected configuration base.
func resolveBasedPath(value, relativeTo, configPath string) (string, error) {
	if relativeTo != "" && relativeTo != "home" && relativeTo != "config" {
		return "", fmt.Errorf("invalid relativeTo %q", relativeTo)
	}
	if filepath.IsAbs(value) {
		return filepath.Clean(value), nil
	}
	switch relativeTo {
	case "", "config":
		return resolveRelativePath(value, configPath)
	case "home":
		return filepath.Join(contextHome(), value), nil
	}
	return "", fmt.Errorf("invalid relativeTo %q", relativeTo)
}

func isRemoteConfigPath(configPath string) bool {
	return strings.HasPrefix(configPath, "https://") || strings.HasPrefix(configPath, "http://")
}

func isYAMLExtension(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	return ext == ".yml" || ext == ".yaml"
}
