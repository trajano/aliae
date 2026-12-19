package shell

import (
	context_ "context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"

	"github.com/go-git/gcfg"
)

// Configure Git alias discovery for this init run.
func ConfigureGitAliases(configPath string) error {
	gitError = false
	gitConfigCache = nil
	if configPath == "" {
		return nil
	}
	file, err := os.Open(configPath)
	if errors.Is(err, os.ErrNotExist) {
		gitConfigCache = make(map[string]string)
		return nil
	}
	if err != nil {
		return fmt.Errorf("open git config: %w", err)
	}
	defer file.Close()
	aliases := make(map[string]string)
	err = gcfg.ReadWithCallback(file, func(section, subsection, key, value string, _ bool) error {
		if strings.EqualFold(section, "alias") && subsection == "" && key != "" {
			aliases[strings.ToLower(key)] = value
		}
		return nil
	})
	if err != nil {
		return fmt.Errorf("parse git config: %w", err)
	}
	gitConfigCache = aliases
	return nil
}

var (
	gitError       bool
	gitConfigCache GitAliases
)

// GitAliases contains the effective Git alias definitions, keyed by alias name.
type GitAliases map[string]string

// Matches reports whether Git already has the requested definition.
func (aliases GitAliases) Matches(name, value string) bool {
	configured, exists := aliases[strings.ToLower(name)]
	return exists && configured == value
}

// ReadGitAliases reads effective aliases using the supplied process context.
func ReadGitAliases(ctx context_.Context, executable, directory string, environment []string) (GitAliases, error) {
	cmd := exec.CommandContext(ctx, executable, "config", "--null", "--get-regexp", "^alias\\.")
	cmd.Dir, cmd.Env = directory, environment
	output, err := cmd.Output()
	if err != nil {
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || len(exit.Stderr) != 0 {
			return nil, err
		}
	}
	aliases := make(GitAliases)
	for record := range strings.SplitSeq(string(output), "\x00") {
		key, value, ok := strings.Cut(record, "\n")
		if ok && strings.HasPrefix(key, "alias.") {
			aliases[strings.ToLower(key[6:])] = value
		}
	}
	return aliases, nil
}

func (a *Alias) git() string {
	if a.Ignore() {
		return ""
	}

	if gitError {
		return ""
	}

	// make sure we have the aliases
	if err := a.makeGitAliae(); err != nil {
		gitError = true
		return ""
	}

	// in case we already have this alias, we do not add it again
	if gitConfigCache.Matches(a.Name, string(a.Value)) {
		return ""
	}

	// safe to add the alias
	format := `git config --global alias.%s '%s'`
	runtime := currentRuntime()
	if runtime != nil && runtime.Shell == NU {
		format = `git config --global alias.%s r#'%s'#`
	}

	return fmt.Sprintf(format, a.Name, a.Value)
}

func (a *Alias) makeGitAliae() error {
	if gitConfigCache != nil {
		return nil
	}

	path, err := exec.LookPath("git")
	if err != nil {
		return err
	}
	gitConfigCache, err = ReadGitAliases(context_.Background(), path, "", nil)
	return err
}
