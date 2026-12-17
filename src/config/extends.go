package config

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	contextpkg "github.com/jandedobbeleer/aliae/src/context"
	"github.com/jandedobbeleer/aliae/src/shell"
	yamlv3 "go.yaml.in/yaml/v3"
)

const maxExtendsDepth = 10

type Extend struct {
	FailOnMissing *bool    `yaml:"failOnMissing"`
	Path          string   `yaml:"path"`
	Dir           string   `yaml:"dir"`
	If            shell.If `yaml:"if"`
	Recursive     bool     `yaml:"recursive"`
}

func (e *Extend) UnmarshalYAML(decode func(any) error) error {
	var path string
	if err := decode(&path); err == nil {
		e.Path = path
		return nil
	}

	type rawExtend Extend
	var raw rawExtend
	if err := decode(&raw); err != nil {
		return err
	}

	*e = Extend(raw)
	return nil
}

func (e Extend) shouldFailOnMissing() bool {
	return e.FailOnMissing == nil || *e.FailOnMissing
}

func loadLocalConfigWithInputs(configPath string) (*Aliae, []string, error) {
	return loadLocalConfigRecursive(configPath, nil, 1)
}

func loadLocalConfigRecursive(configPath string, stack []string, depth int) (*Aliae, []string, error) {
	absPath, err := validateLocalConfigPath(configPath, stack, depth)
	if err != nil {
		return nil, nil, err
	}

	restoreContext := enterConfigContext(absPath)
	defer restoreContext()

	data, err := os.ReadFile(absPath)
	if err != nil {
		return nil, nil, err
	}

	inputs := []string{absPath}
	includedData, err := expandIncludes(data, &inputs)
	if err != nil {
		return nil, nil, err
	}
	if err := validateScriptWeightsInYAML(includedData); err != nil {
		return nil, nil, err
	}
	if err := validateScriptStateInYAML(includedData); err != nil {
		return nil, nil, err
	}

	extends, err := parseExtends(includedData)
	if err != nil {
		return nil, nil, err
	}
	if depth == 1 {
		MarkInitInternalProgressDiscoveryComplete()
	}

	merged := &Aliae{}
	nextStack := make([]string, len(stack)+1)
	copy(nextStack, stack)
	nextStack[len(stack)] = absPath
	parentInputs, err := mergeExtendedConfigs(merged, extends, absPath, nextStack, depth)
	if err != nil {
		return nil, nil, err
	}
	inputs = append(inputs, parentInputs...)

	currentConfig, err := decodeAliae(includedData)
	if err != nil {
		return nil, nil, err
	}
	if currentConfig.Git.Config != "" {
		currentConfig.Git.Config, err = resolveBasedPath(currentConfig.Git.Config, currentConfig.Git.RelativeTo, absPath)
		if err != nil {
			return nil, nil, err
		}
	}

	merged.merge(currentConfig)

	return merged, inputs, nil
}

// Check recursion limits and normalize a local configuration path.
func validateLocalConfigPath(configPath string, stack []string, depth int) (string, error) {
	if depth > maxExtendsDepth {
		return "", fmt.Errorf("extends depth limit exceeded: max %d", maxExtendsDepth)
	}
	absPath, err := filepath.Abs(configPath)
	if err != nil {
		absPath = configPath
	}
	absPath = filepath.Clean(absPath)
	if slices.Contains(stack, absPath) {
		return "", fmt.Errorf("extends cycle detected for %s", absPath)
	}
	if stat, statErr := os.Stat(absPath); os.IsNotExist(statErr) || (statErr == nil && stat.IsDir()) {
		return "", fmt.Errorf("config file not found: %s", absPath)
	}
	return absPath, nil
}

// Set the config context for one recursive load and restore it afterward.
func enterConfigContext(configPath string) func() {
	previousConfigPath := configPathCache
	configPathCache = configPath
	runtime := contextpkg.GetCurrent()
	previousTemplatePath, previousTemplateDir := "", ""
	if runtime != nil {
		previousTemplatePath, previousTemplateDir = runtime.ConfigPath, runtime.ConfigDir
	}
	setTemplateConfigContext(configPath)
	return func() {
		configPathCache = previousConfigPath
		if runtime := contextpkg.GetCurrent(); runtime != nil {
			runtime.ConfigPath, runtime.ConfigDir = previousTemplatePath, previousTemplateDir
		}
	}
}

// Load extended configurations in declaration order and merge their inputs.
func mergeExtendedConfigs(merged *Aliae, extends []Extend, configPath string, stack []string, depth int) ([]string, error) {
	var inputs []string
	for _, item := range extends {
		paths, err := resolveExtendsPaths(item, configPath)
		if err != nil {
			return nil, err
		}
		for _, path := range paths {
			parent, parentInputs, err := loadLocalConfigRecursive(path, stack, depth+1)
			if err != nil {
				return nil, err
			}
			merged.merge(applyExtendsCondition(parent, item.If))
			inputs = append(inputs, parentInputs...)
			if depth == 1 {
				MarkInitInternalProgressLinkedConfigLoaded()
			}
		}
	}
	return inputs, nil
}

func decodeAliae(data []byte) (*Aliae, error) {
	var aliae Aliae

	if err := yamlv3.Unmarshal(data, &aliae); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %s", err)
	}

	if err := hydrateProgressFromYAML(&aliae, data); err != nil {
		return nil, fmt.Errorf("failed to parse config file: %s", err)
	}

	return &aliae, nil
}

func parseExtends(data []byte) ([]Extend, error) {
	var doc struct {
		Extends []Extend `yaml:"extends"`
	}

	if err := yamlv3.Unmarshal(data, &doc); err != nil {
		return nil, fmt.Errorf("failed to parse extends block: %s", err)
	}

	return doc.Extends, nil
}

func resolveExtendsPaths(item Extend, configPath string) ([]string, error) {
	hasPath := len(strings.TrimSpace(item.Path)) > 0
	hasDir := len(strings.TrimSpace(item.Dir)) > 0

	if hasPath == hasDir {
		return nil, errors.New("extends entry must set exactly one of path or dir")
	}

	if hasPath {
		path, err := resolveRelativePath(item.Path, configPath)
		if err != nil {
			if !item.shouldFailOnMissing() && errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}

			return nil, err
		}

		stat, err := os.Stat(path)
		if err != nil {
			if !item.shouldFailOnMissing() && errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}

			return nil, err
		}

		if stat.IsDir() {
			return nil, fmt.Errorf("extends path is a directory: %s", path)
		}

		return []string{path}, nil
	}

	dir, err := resolveRelativePath(item.Dir, configPath)
	if err != nil {
		if !item.shouldFailOnMissing() && errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return nil, err
	}

	files, err := readExtendsDir(dir, item.Recursive)
	if err != nil {
		if !item.shouldFailOnMissing() && errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}

		return nil, err
	}

	return files, nil
}

func readExtendsDir(dir string, recursive bool) ([]string, error) {
	stat, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}

	if !stat.IsDir() {
		return nil, fmt.Errorf("extends dir is not a directory: %s", dir)
	}

	files := make([]string, 0)
	if recursive {
		walkErr := filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
			if err != nil {
				return err
			}

			if d.IsDir() || !isYAMLExtension(d.Name()) {
				return nil
			}

			files = append(files, path)
			return nil
		})
		if walkErr != nil {
			return nil, walkErr
		}
	} else {
		entries, readErr := os.ReadDir(dir)
		if readErr != nil {
			return nil, readErr
		}

		for _, entry := range entries {
			if entry.IsDir() || !isYAMLExtension(entry.Name()) {
				continue
			}

			files = append(files, filepath.Join(dir, entry.Name()))
		}
	}

	slices.Sort(files)
	return files, nil
}

func (a *Aliae) merge(other *Aliae) {
	if other == nil {
		return
	}
	if other.Git.Config != "" {
		a.Git = other.Git
	}

	a.Aliae = append(a.Aliae, other.Aliae...)
	a.Extends = append(a.Extends, other.Extends...)
	a.Vars = append(a.Vars, other.Vars...)
	a.Envs = append(a.Envs, other.Envs...)
	a.Paths = append(a.Paths, other.Paths...)
	a.CDPaths = append(a.CDPaths, other.CDPaths...)
	a.Scripts = append(a.Scripts, other.Scripts...)
	a.Links = append(a.Links, other.Links...)

	if other.StatTimeout > 0 {
		a.StatTimeout = other.StatTimeout
	}

	if len(strings.TrimSpace(other.Cygpath)) > 0 {
		a.Cygpath = other.Cygpath
	}

	if other.Progress.Enabled || other.Progress.EndPercentage.Reset || other.Progress.EndPercentage.Value > 0 || other.Progress.StartPercentage > 0 {
		a.Progress = other.Progress
	}
}

func applyExtendsCondition(aliae *Aliae, condition shell.If) *Aliae {
	if aliae == nil {
		return nil
	}

	if strings.TrimSpace(string(condition)) == "" {
		return aliae
	}

	WalkConfig(aliae, ConfigVisitorFuncs{
		OnAlias: func(alias *shell.Alias) {
			alias.If = andIf(alias.If, condition)
		},
		OnVar: func(variable *Var) {
			variable.If = andIf(variable.If, condition)
		},
		OnEnv: func(env *shell.Env) {
			env.If = andIf(env.If, condition)
		},
		OnPath: func(path *shell.Path) {
			path.If = andIf(path.If, condition)
		},
		OnCDPath: func(cdpath *shell.CDPath) {
			cdpath.If = andIf(cdpath.If, condition)
		},
		OnScript: func(script *shell.Script) {
			script.If = andIf(script.If, condition)
		},
		OnLink: func(link *shell.Link) {
			link.If = andIf(link.If, condition)
		},
	})

	return aliae
}

func andIf(existing, condition shell.If) shell.If {
	if strings.TrimSpace(string(existing)) == "" {
		return condition
	}

	if strings.TrimSpace(string(condition)) == "" {
		return existing
	}

	return shell.If(fmt.Sprintf("and (%s) (%s)", condition, existing))
}
