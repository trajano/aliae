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
	"github.com/goccy/go-yaml/parser"
	"github.com/jandedobbeleer/aliae/src/shell"
)

type Aliae struct {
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
	newline := []byte("\n")

	s := bytes.Split(b, newline)

	for i, line := range s {
		for _, tag := range []string{"!include_dir", "!include"} {
			if !bytes.Contains(line, []byte(tag)) {
				continue
			}

			parts := bytes.Fields(line)
			if len(parts) < 3 {
				return nil, fmt.Errorf("invalid %s directive: \n%s", tag, line)
			}

			pathParts, condition, hasCondition := splitIncludeCondition(parts)
			if len(pathParts) < 3 {
				return nil, fmt.Errorf("invalid %s directive: \n%s", tag, line)
			}

			if hasCondition && shell.If(condition).Ignore() {
				s[i] = skippedIncludeLine(pathParts[0])
				break
			}

			folder := string(bytes.Join(pathParts[2:], []byte(" ")))
			path, err := validatePath(folder)
			if err != nil {
				return nil, err
			}

			section := strings.TrimSuffix(string(pathParts[0]), ":")
			if !includeSection(section) {
				section = ""
			}
			var data []byte
			if tag == "!include_dir" {
				data, err = readIncludeDir(path, section, inputs)
			} else if data, err = os.ReadFile(path); err == nil {
				*inputs = append(*inputs, path)
				data, err = extractIncludeSection(data, section)
			}
			if err != nil {
				return nil, fmt.Errorf("include %s: %w", path, err)
			}
			if len(data) == 0 {
				s[i] = skippedIncludeLine(pathParts[0])
				break
			}

			splitted := bytes.Split(data, newline)
			for i, line := range splitted {
				splitted[i] = indent(line)
			}

			indented := bytes.Join(splitted, newline)

			result := pathParts[0][0:]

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

// splitIncludeCondition separates a trailing if="..." condition from an include directive.
// The path remains whitespace-preserving so quoted paths containing spaces continue to work.
func splitIncludeCondition(parts [][]byte) (pathParts [][]byte, condition string, ok bool) {
	ifPrefix := []byte("if=")

	for index := 2; index < len(parts); index++ {
		if !bytes.HasPrefix(parts[index], ifPrefix) {
			continue
		}

		raw := string(bytes.Join(parts[index:], []byte(" ")))
		raw = strings.TrimPrefix(raw, "if=")
		raw = strings.ReplaceAll(raw, `\"`, `"`)
		return parts[:index], trimQuotes(raw), true
	}

	return parts, "", false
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

func isRemoteConfigPath(configPath string) bool {
	return strings.HasPrefix(configPath, "https://") || strings.HasPrefix(configPath, "http://")
}

func isYAMLExtension(fileName string) bool {
	ext := strings.ToLower(filepath.Ext(fileName))
	return ext == ".yml" || ext == ".yaml"
}
