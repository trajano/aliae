package config

import (
	"bytes"
	context_ "context"
	"fmt"
	"io"
	"net"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/goccy/go-yaml"
	"github.com/jandedobbeleer/aliae/src/filesystem"
	"github.com/jandedobbeleer/aliae/src/shell"
	aliaeState "github.com/jandedobbeleer/aliae/src/state"
	yamlv3 "go.yaml.in/yaml/v3"
)

type httpClient interface {
	Do(req *http.Request) (*http.Response, error)
}

var (
	defaultTransport http.RoundTripper = &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout: 10 * time.Second,
		}).DialContext,
		TLSHandshakeTimeout:   10 * time.Second,
		ResponseHeaderTimeout: 10 * time.Second,
	}
	client httpClient = &http.Client{Transport: defaultTransport}

	configPathCache string
)

func LoadConfig(configPath string) (*Aliae, error) {
	return loadConfig(configPath, "", true)
}

func LoadConfigWithoutVars(configPath string) (*Aliae, error) {
	return loadConfig(configPath, "", false)
}

// LoadConfigWithCacheDirectory loads configuration using an absolute directory
// for its local config cache. Script state uses the usual Aliae state directory.
func LoadConfigWithCacheDirectory(configPath, cacheDirectory string) (*Aliae, error) {
	if !filepath.IsAbs(cacheDirectory) {
		return nil, fmt.Errorf("config cache directory must be absolute: %q", cacheDirectory)
	}
	return loadConfig(configPath, cacheDirectory, true)
}

func loadConfig(configPath, cacheDirectory string, computeVars bool) (*Aliae, error) {
	setLastLoadUsedCache(false)

	configPathCache = resolveConfigPath(configPath)
	setTemplateConfigContext(configPathCache)
	rootProgress, _ := loadRootProgress(configPathCache)
	rootCache, _ := loadRootCache(configPathCache)
	if isCacheBypassed() {
		rootCache = false
	}

	if strings.HasPrefix(configPathCache, "http://") || strings.HasPrefix(configPathCache, "https://") {
		return loadRemoteSettings(configPathCache, computeVars, rootCache, rootProgress)
	}
	return loadLocalSettings(configPathCache, cacheDirectory, computeVars, rootCache, rootProgress)
}

// Load and validate settings from a remote root configuration.
func loadRemoteSettings(configPath string, computeVars, rootCache bool, rootProgress Progress) (*Aliae, error) {
	aliae, err := getRemoteConfig(configPath, computeVars)
	if err != nil {
		return nil, err
	}
	if aliae.Git.Config != "" {
		aliae.Git.Config, err = resolveBasedPath(aliae.Git.Config, aliae.Git.RelativeTo, configPath)
		if err != nil {
			return nil, err
		}
	}
	if err := prepareLoadedSettings(aliae, rootCache, rootProgress); err != nil {
		return nil, err
	}
	return aliae, nil
}

// Load local settings, reusing the merged configuration cache when possible.
func loadLocalSettings(configPath, cacheDirectory string, computeVars, rootCache bool, rootProgress Progress) (*Aliae, error) {
	aliae, err := readLocalSettings(configPath, cacheDirectory, computeVars, rootCache)
	if err != nil {
		return nil, err
	}
	if err := prepareLoadedSettings(aliae, rootCache, rootProgress); err != nil {
		return nil, err
	}
	filesystem.SetStatTimeout(aliae.StatTimeout)
	return aliae, nil
}

// Read cached local settings or load them from their configuration sources.
func readLocalSettings(configPath, cacheDirectory string, computeVars, rootCache bool) (*Aliae, error) {
	if rootCache {
		cached, ok, cacheErr := loadConfigCache(configPath, cacheDirectory, computeVars)
		if cacheErr == nil && ok {
			if err := computeLoadedVars(cached, computeVars); err != nil {
				return nil, err
			}
			setLastLoadUsedCache(true)
			return cached, nil
		}
	}
	aliae, inputFiles, err := loadLocalConfigWithInputs(configPath)
	if err != nil {
		return nil, err
	}
	if err := computeLoadedVars(aliae, computeVars); err != nil {
		return nil, err
	}
	if rootCache {
		_ = storeConfigCache(configPath, cacheDirectory, computeVars, inputFiles, aliae)
	}
	return aliae, nil
}

// Compute loaded variables only when the caller requested them.
func computeLoadedVars(aliae *Aliae, requested bool) error {
	if requested {
		return aliae.computeVars(nil)
	}
	return nil
}

// Validate common settings and retain root-only options.
func prepareLoadedSettings(aliae *Aliae, rootCache bool, rootProgress Progress) error {
	applyCygpathDefaults(aliae)
	if err := validateCygpathMode(aliae); err != nil {
		return err
	}
	setRuntimeCygpathMode(aliae)
	if err := validateScriptStateRuntime(aliae); err != nil {
		return err
	}

	// progress.internal is root-only and must ignore included/extended sources.
	aliae.Progress.Internal = rootProgress.Internal
	aliae.Cache = rootCache
	return nil
}

func getRemoteConfig(configURL string, computeVars bool) (*Aliae, error) {
	req, err := http.NewRequestWithContext(context_.Background(), "GET", configURL, nil)
	if err != nil {
		return nil, err
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("failed to download config file: %s\n→ %s", configURL, resp.Status)
	}

	data, err := io.ReadAll(resp.Body)
	if err != nil {
		return nil, err
	}

	return parseConfig(data, computeVars)
}

func parseConfig(data []byte, computeVars bool) (*Aliae, error) {
	if err := validateScriptWeightsInYAML(data); err != nil {
		return nil, err
	}
	if err := validateScriptStateInYAML(data); err != nil {
		return nil, err
	}

	var aliae Aliae

	decoder := yaml.NewDecoder(bytes.NewBuffer(data), yaml.CustomUnmarshaler(aliaeUnmarshaler))
	err := decoder.Decode(&aliae)
	if err != nil {
		return nil, fmt.Errorf("failed to parse config file: %s", err)
	}

	filesystem.SetStatTimeout(aliae.StatTimeout)
	if computeVars {
		if err := aliae.computeVars(nil); err != nil {
			return nil, err
		}
	}

	return &aliae, nil
}

func validateScriptWeightsInYAML(data []byte) error {
	if len(data) == 0 {
		return nil
	}

	var root yamlv3.Node
	if err := yamlv3.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("failed to parse config file: %s", err)
	}

	if len(root.Content) == 0 {
		return nil
	}

	doc := root.Content[0]
	if doc == nil || doc.Kind != yamlv3.MappingNode {
		return nil
	}

	scriptNode := findMappingValue(doc, "script")
	if scriptNode == nil || scriptNode.Kind != yamlv3.SequenceNode {
		return nil
	}

	for i, item := range scriptNode.Content {
		if item == nil || item.Kind != yamlv3.MappingNode {
			continue
		}

		weightNode := findMappingValue(item, "weight")
		if weightNode == nil {
			continue
		}

		weight, err := strconv.ParseFloat(strings.TrimSpace(weightNode.Value), 64)
		if err != nil {
			return fmt.Errorf("invalid script[%d].weight: %q", i, weightNode.Value)
		}

		if weight <= 0 {
			return fmt.Errorf("invalid script[%d].weight: must be greater than 0", i)
		}
	}

	return nil
}

func validateScriptStateInYAML(data []byte) error {
	if len(data) == 0 {
		return nil
	}

	var root yamlv3.Node
	if err := yamlv3.Unmarshal(data, &root); err != nil {
		return fmt.Errorf("failed to parse config file: %s", err)
	}

	if len(root.Content) == 0 {
		return nil
	}

	doc := root.Content[0]
	if doc == nil || doc.Kind != yamlv3.MappingNode {
		return nil
	}

	scriptNode := findMappingValue(doc, "script")
	if scriptNode == nil || scriptNode.Kind != yamlv3.SequenceNode {
		return nil
	}

	entries := make([]scriptStateEntry, 0, len(scriptNode.Content))
	for i, item := range scriptNode.Content {
		if item == nil || item.Kind != yamlv3.MappingNode {
			continue
		}

		stateNode := findMappingValue(item, "state")
		if stateNode == nil || stateNode.Kind != yamlv3.MappingNode {
			continue
		}

		fileNode := findMappingValue(stateNode, "file")
		stateFile := ""
		if fileNode != nil {
			stateFile = fileNode.Value
		}

		runEveryNode := findMappingValue(stateNode, "runEvery")
		runEveryValue := ""
		if runEveryNode != nil {
			runEveryValue = runEveryNode.Value
		}

		entries = append(entries, scriptStateEntry{
			Index:    i,
			File:     stateFile,
			RunEvery: runEveryValue,
		})
	}

	return validateScriptStateEntries(entries)
}

func findMappingValue(node *yamlv3.Node, key string) *yamlv3.Node {
	if node == nil || node.Kind != yamlv3.MappingNode {
		return nil
	}

	for i := 0; i < len(node.Content)-1; i += 2 {
		if node.Content[i].Value == key {
			return node.Content[i+1]
		}
	}

	return nil
}

func validateScriptStateRuntime(aliae *Aliae) error {
	if aliae == nil {
		return nil
	}

	index := buildValidationIndex(aliae)
	entries := make([]scriptStateEntry, 0, len(aliae.Scripts))
	WalkConfig(aliae, ConfigVisitorFuncs{
		OnScript: func(script *shell.Script) {
			if len(script.State.File) == 0 {
				return
			}

			i := index.scriptIndex[script]
			entries = append(entries, scriptStateEntry{
				Index:    i,
				File:     string(script.State.File),
				RunEvery: script.State.RunEvery,
			})
		},
	})

	return validateScriptStateEntries(entries)
}

type scriptStateEntry struct {
	File     string
	RunEvery string
	Index    int
}

func validateScriptStateEntries(entries []scriptStateEntry) error {
	seenStateFiles := make(map[string]int)
	for _, entry := range entries {
		stateFile := strings.TrimSpace(entry.File)
		if !aliaeState.IsValidFileName(stateFile) {
			return fmt.Errorf("invalid script[%d].state.file: %q", entry.Index, stateFile)
		}

		if previousIndex, exists := seenStateFiles[stateFile]; exists {
			return fmt.Errorf("invalid script[%d].state.file: duplicates script[%d].state.file", entry.Index, previousIndex)
		}
		seenStateFiles[stateFile] = entry.Index

		if len(strings.TrimSpace(entry.RunEvery)) == 0 {
			continue
		}

		runEvery, err := time.ParseDuration(strings.TrimSpace(entry.RunEvery))
		if err != nil {
			return fmt.Errorf("invalid script[%d].state.runEvery: %q", entry.Index, entry.RunEvery)
		}
		if runEvery <= 0 {
			return fmt.Errorf("invalid script[%d].state.runEvery: must be greater than 0", entry.Index)
		}
	}

	return nil
}
