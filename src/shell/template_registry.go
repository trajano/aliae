package shell

import (
	"text/template"

	"github.com/jandedobbeleer/aliae/src/context"
	"github.com/jandedobbeleer/aliae/src/shell/templatefunc"
	"github.com/jandedobbeleer/aliae/src/shell/templatevar"
)

var shellTemplateFuncProviders = []templatefunc.Provider{
	templatefunc.IsPwshOption(isPwshOption),
	templatefunc.IsPwshScope(isPwshScope),
	templatefunc.FormatString(formatString),
	templatefunc.FormatArray(formatArray),
	templatefunc.EscapeString(escapeString),
	templatefunc.Env(),
	templatefunc.Match(match),
	templatefunc.HasCommand(hasCommand),
	templatefunc.HasCommandNoCache(hasCommandNoCache),
	templatefunc.WslPath(wslPath),
	templatefunc.FileExists(fileExists),
	templatefunc.DirExists(dirExists),
	templatefunc.PathAccessible(pathAccessible),
	templatefunc.DirAccessible(dirAccessible),
	templatefunc.IsDir(isDir),
	templatefunc.SetArg(setArg),
	templatefunc.Progress(progress),
}

var shellTemplateVariableProviders = []templatevar.Provider{
	templatevar.Shell(),
	templatevar.ShellLike(),
	templatevar.WSL(),
	templatevar.Home(),
	templatevar.OS(),
	templatevar.Arch(),
	templatevar.Hostname(),
	templatevar.ConfigPath(),
	templatevar.ConfigDir(),
	templatevar.Env(),
	templatevar.Var(),
}

var shellTemplateFuncMap template.FuncMap

func init() {
	shellTemplateFuncMap = make(template.FuncMap, len(shellTemplateFuncProviders))
	for _, provider := range shellTemplateFuncProviders {
		shellTemplateFuncMap[provider.Name()] = provider.Func()
	}
}

func templateContext(ctx any) any {
	switch current := ctx.(type) {
	case *context.Runtime:
		if current != nil {
			return current
		}
		return templatevar.Context(current, shellTemplateVariableProviders)
	case context.Runtime:
		return current
	default:
		return ctx
	}
}
