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
	gitConfigCache map[string]string
)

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
	if match, OK := gitConfigCache[strings.ToLower(a.Name)]; OK && match == string(a.Value) {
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

	config, err := a.getGitAliasOutput()
	if err != nil {
		return err
	}

	a.parsegitConfig(config)

	return nil
}

func (a *Alias) getGitAliasOutput() (string, error) {
	path, err := exec.LookPath("git")
	if err != nil {
		return "", err
	}
	cmd := exec.CommandContext(context_.Background(), path, "config", "--get-regexp", "^alias\\.")
	// when no aliae have been set, it causes git to panic
	raw, _ := cmd.Output()
	return string(raw), nil
}

func (a *Alias) parsegitConfig(config string) {
	gitConfigCache = make(map[string]string)

	for line := range strings.SplitSeq(config, "\n") {
		if len(line) == 0 {
			continue
		}

		parts := strings.SplitN(line, " ", 2)

		if len(parts) != 2 || !strings.HasPrefix(parts[0], "alias.") {
			continue
		}

		gitConfigCache[parts[0][6:]] = parts[1]
	}
}
