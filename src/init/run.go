package init

import (
	"strings"
	"time"

	cfg "github.com/jandedobbeleer/aliae/src/config"
	"github.com/jandedobbeleer/aliae/src/context"
	"github.com/jandedobbeleer/aliae/src/shell"
)

type runOptions struct {
	computeVars bool
	primeState  bool
}

func runWithObserver(configPath, sh string, observer Observer, options runOptions) (string, error) {
	var output strings.Builder
	restoreOutput := shell.SetRenderOutput(&output)
	defer restoreOutput()
	restoreRuntime := shell.SetRuntime(nil)
	defer restoreRuntime()
	restoreTemplateRuntime := shell.SetTemplateRuntime(nil)
	defer restoreTemplateRuntime()

	var aliae *cfg.Aliae
	var renderCache *renderCacheState
	if err := runPhase(observer, PhaseContextInit, func() error {
		runtime := context.NewRuntime(sh)
		context.SetCurrent(runtime)
		restoreRuntime = shell.SetRuntime(runtime)
		restoreTemplateRuntime = shell.SetTemplateRuntime(runtime)
		return nil
	}); err != nil {
		return "", err
	}

	if err := runPhase(observer, PhaseLoadConfig, func() error {
		var err error
		if options.computeVars {
			aliae, err = cfg.LoadConfig(configPath)
		} else {
			aliae, err = cfg.LoadConfigWithoutVars(configPath)
		}
		if err != nil {
			return err
		}
		return shell.ConfigureGitAliases(aliae.Git.Config)
	}); err != nil {
		return "", err
	}

	if options.computeVars {
		cfg.MarkInitInternalProgressConfigValidated()

		renderCache = prepareRenderCache(configPath, sh, aliae)
		if script, ok := renderCache.load(); ok {
			cfg.MarkInitInternalProgressReadyToOutput()
			return script, nil
		}
	} else {
		if err := runPhase(observer, PhaseEvaluateVars, func() error {
			return aliae.ComputeVars()
		}); err != nil {
			return "", err
		}
	}

	if err := primeScriptState(aliae, observer, options.primeState); err != nil {
		return "", err
	}

	emitVisits(aliae, observer)
	cfg.PrecomputeProgressWeights(aliae)

	if err := runPhase(observer, PhaseAutoProgressOn, func() error {
		shell.StartAutoProgress(cfg.AutoProgressConfig(aliae))
		return nil
	}); err != nil {
		return "", err
	}
	shell.AdvanceAutoProgress(cfg.ProgressVarWeight(aliae))

	if err := runRenderPhases(aliae, observer); err != nil {
		return "", err
	}

	if err := runPhase(observer, PhaseAutoProgressOff, func() error {
		shell.EndAutoProgress()
		return nil
	}); err != nil {
		return "", err
	}
	if options.computeVars {
		cfg.MarkInitInternalProgressStatPhaseComplete()
	}

	result := ""
	if err := runPhase(observer, PhaseOutputForm, func() error {
		result = shell.RenderOutputString()
		if strings.Contains(strings.ToLower(result), "aliae error:") {
			return errInitFailed
		}
		return nil
	}); err != nil {
		return "", err
	}
	finishRender(result, renderCache, options.computeVars)

	return result, nil
}

// Mark completed output and store it when caching is enabled.
func finishRender(result string, renderCache *renderCacheState, computeVars bool) {
	if computeVars {
		cfg.MarkInitInternalProgressOutputFormulated()
		cfg.MarkInitInternalProgressReadyToOutput()
		renderCache.store(result)
	}
}

// Prime script state and notify the appropriate progress observer.
func primeScriptState(aliae *cfg.Aliae, observer Observer, direct bool) error {
	if direct {
		stateChecks := aliae.Scripts.PrimeState(time.Now())
		cfg.MarkInitInternalProgressStateChecksComplete(stateChecks)
		return nil
	}
	return runPhase(observer, PhaseStatePrime, func() error {
		_ = aliae.Scripts.PrimeState(time.Now())
		return nil
	})
}

func runRenderPhases(aliae *cfg.Aliae, observer Observer) error {
	if aliae == nil {
		return nil
	}

	if observer == nil {
		aliae.Envs.Render()
		aliae.Paths.Render()
		aliae.CDPaths.Render()
		aliae.Aliae.Render()
		aliae.Links.Render()
		aliae.Scripts.Render()
		return nil
	}

	if err := runPhase(observer, PhaseRenderEnv, func() error {
		aliae.Envs.Render()
		return nil
	}); err != nil {
		return err
	}

	if err := runPhase(observer, PhaseRenderPath, func() error {
		aliae.Paths.Render()
		return nil
	}); err != nil {
		return err
	}

	if err := runPhase(observer, PhaseRenderCDPath, func() error {
		aliae.CDPaths.Render()
		return nil
	}); err != nil {
		return err
	}

	if err := runPhase(observer, PhaseRenderAlias, func() error {
		aliae.Aliae.Render()
		return nil
	}); err != nil {
		return err
	}

	if err := runPhase(observer, PhaseRenderLink, func() error {
		aliae.Links.Render()
		return nil
	}); err != nil {
		return err
	}

	return runPhase(observer, PhaseRenderScript, func() error {
		aliae.Scripts.Render()
		return nil
	})
}

func emitVisits(aliae *cfg.Aliae, observer Observer) {
	if observer == nil || aliae == nil {
		return
	}

	cfg.WalkConfig(aliae, cfg.ConfigVisitorFuncs{
		OnExtend: func(item *cfg.Extend) {
			key := strings.TrimSpace(item.Path)
			if key == "" {
				key = strings.TrimSpace(item.Dir)
			}
			runVisit(observer, SectionExtend, key)
		},
		OnVar: func(item *cfg.Var) {
			runVisit(observer, SectionVar, item.Name)
		},
		OnEnv: func(item *shell.Env) {
			runVisit(observer, SectionEnv, item.Name)
		},
		OnPath: func(item *shell.Path) {
			runVisit(observer, SectionPath, firstLine(string(item.Value)))
		},
		OnCDPath: func(item *shell.CDPath) {
			runVisit(observer, SectionCDPath, firstLine(string(item.Value)))
		},
		OnAlias: func(item *shell.Alias) {
			runVisit(observer, SectionAlias, item.Name)
		},
		OnLink: func(item *shell.Link) {
			runVisit(observer, SectionLink, firstLine(string(item.Name)))
		},
		OnScript: func(item *shell.Script) {
			runVisit(observer, SectionScript, firstLine(string(item.Value)))
		},
	})
}

func firstLine(value string) string {
	trimmed := strings.TrimSpace(value)
	if trimmed == "" {
		return ""
	}

	if line, _, found := strings.Cut(trimmed, "\n"); found {
		return strings.TrimSpace(line)
	}

	return trimmed
}
