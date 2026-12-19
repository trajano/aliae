package main

import (
	"github.com/jandedobbeleer/aliae/src/app"
	"github.com/spf13/cobra"
)

var (
	Version = "development"
)

func main() {
	cobra.MousetrapHelpText = ""
	app.Execute(Version)
}
