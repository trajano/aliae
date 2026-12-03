package cli

import (
	"os"

	cfg "github.com/jandedobbeleer/aliae/src/config"
	"github.com/spf13/cobra"
)

var (
	config         string
	displayVersion bool

	// Version number of aliae
	cliVersion string
)

var RootCmd = newRootCommand()

func newRootCommand() *cobra.Command {
	return &cobra.Command{
		Use:   "aliae",
		Short: "aliae is a tool to do cross platform shell management",
		Long: `aliae is a tool to do cross platform shell management.
It can use the same configuration everywhere to offer a consistent
experience, regardless of where you are. For a detailed guide
on getting started, have a look at the docs at https://trajano.github.io/aliae.
This is a personal fork. For the official project and docs, see https://aliae.dev.`,
		Run: func(cmd *cobra.Command, _ []string) {
			if displayVersion {
				cmd.Println(cliVersion)
				return
			}
			_ = cmd.Help()
		},
	}
}

func NewRootCommand(version string) *cobra.Command {
	cliVersion = version
	config = ""
	displayVersion = false
	RootCmd = newRootCommand()
	registerRootFlags(RootCmd)
	registerCommands(RootCmd)

	return RootCmd
}

func Execute(version string) {
	// From https://github.com/JanDeDobbeleer/aliae/commit/5bb3245d34194a529fe62429098deb10ccbecdba
	// Cobra's mousetrap hook walks the full Windows process table on every
	// invocation to detect a double-click launch from Explorer, costing tens
	// of milliseconds per shell startup. Explorer never passes arguments, so
	// the check is only needed when there are none.
	if len(os.Args) > 1 {
		cobra.MousetrapHelpText = ""
	}

	if err := NewRootCommand(version).Execute(); err != nil {
		os.Exit(1)
	}
}

func registerRootFlags(root *cobra.Command) {
	var noLegacyIncludes bool
	root.PersistentFlags().StringVarP(&config, "config", "c", "", "config file path")
	root.PersistentFlags().BoolVar(&noLegacyIncludes, "no-legacy-includes", false, "reject legacy !include and !include_dir tags")
	root.PersistentPreRun = func(_ *cobra.Command, _ []string) {
		cfg.SetLegacyIncludesDisabled(noLegacyIncludes)
	}
	root.Flags().BoolVar(&displayVersion, "version", false, "version")
}

func registerCommands(root *cobra.Command) {
	registerInitCommand(root)
	registerGetCommand(root)
	registerStateCommand(root)
	registerValidateCommand(root)
	registerVersionCommand(root)
}
