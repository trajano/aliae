// Package commandcache persists named executable lookups between embedded runs.
package commandcache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"
)

const missLifetime = 30 * time.Second

type entry struct {
	Expires time.Time `json:"expires,omitempty"`
	Path    string    `json:"path,omitempty"`
}

type snapshot struct {
	Entries  map[string]entry `json:"entries"`
	Identity string           `json:"identity"`
}

// Cache belongs to one configuration load and is used serially.
type Cache struct {
	snapshot snapshot
	file     string
	changed  bool
}

// Open reads the previous lookup results if the search environment matches.
func Open(directory string) *Cache {
	cache := &Cache{file: filepath.Join(directory, "command-paths-v1.json")}
	cache.snapshot.Identity = searchIdentity()
	if data, err := os.ReadFile(cache.file); err == nil {
		var previous snapshot
		if json.Unmarshal(data, &previous) == nil && previous.Identity == cache.snapshot.Identity {
			cache.snapshot.Entries = previous.Entries
		}
	}
	if cache.snapshot.Entries == nil {
		cache.snapshot.Entries = make(map[string]entry)
	}
	return cache
}

// Lookup reuses an existing executable or a recent miss.
func (cache *Cache) Lookup(name string, search func(string) (string, error)) bool {
	if name == "" || filepath.Base(name) != name || filepath.VolumeName(name) != "" {
		_, err := search(name)
		return err == nil
	}
	now := time.Now()
	previous, exists := cache.snapshot.Entries[name]
	if exists && previous.valid(now) {
		return previous.Path != ""
	}
	path, err := search(name)
	switch {
	case err == nil && filepath.IsAbs(path):
		cache.snapshot.Entries[name] = entry{Path: path}
	case errors.Is(err, exec.ErrNotFound):
		cache.snapshot.Entries[name] = entry{Expires: now.Add(missLifetime)}
	default:
		delete(cache.snapshot.Entries, name)
	}
	cache.changed = true
	return err == nil
}

func (cached entry) valid(now time.Time) bool {
	if cached.Path == "" {
		return now.Before(cached.Expires) && !cached.Expires.After(now.Add(missLifetime))
	}
	if !filepath.IsAbs(cached.Path) {
		return false
	}
	info, err := os.Stat(cached.Path)
	return err == nil && validExecutableMode(info.Mode())
}

func validExecutableMode(mode fs.FileMode) bool {
	if runtime.GOOS == "windows" {
		// LookPath accepts non-directory app execution aliases on Windows.
		return !mode.IsDir()
	}
	return mode.IsRegular() && mode&0o111 != 0
}

// Close publishes a complete snapshot. Cache I/O failures leave lookups usable.
func (cache *Cache) Close() {
	if !cache.changed || os.MkdirAll(filepath.Dir(cache.file), 0o700) != nil {
		return
	}
	file, err := os.CreateTemp(filepath.Dir(cache.file), ".command-paths-*")
	if err != nil {
		return
	}
	defer os.Remove(file.Name())
	writeErr := json.NewEncoder(file).Encode(cache.snapshot)
	closeErr := file.Close()
	if writeErr == nil && closeErr == nil {
		_ = os.Rename(file.Name(), cache.file)
	}
}

func searchIdentity() string {
	directory, _ := os.Getwd()
	_, noDefaultDirectory := os.LookupEnv("NoDefaultCurrentDirectoryInExePath")
	values := []string{os.Getenv("PATH"), os.Getenv("PATHEXT"), directory,
		strconv.FormatBool(noDefaultDirectory), os.Getenv("GODEBUG")}
	sum := sha256.Sum256([]byte(strings.Join(values, "\x00")))
	return hex.EncodeToString(sum[:])
}
