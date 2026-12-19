// Package cli wires up the todo command tree.
package cli

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"
)

// Set at build time via -ldflags "-X microsoft-todo-cli/internal/cli.version=...".
var version = "dev"

// Exit codes are part of the agent contract; see PLAN.md.
const (
	ExitOK           = 0
	ExitError        = 1
	ExitUsage        = 2
	ExitAuthRequired = 3
	ExitNotFound     = 4
	ExitAmbiguous    = 5
	ExitUnavailable  = 6
)

type globalOpts struct {
	json bool
}

func newRootCmd() *cobra.Command {
	opts := &globalOpts{}
	root := &cobra.Command{
		Use:           "todo",
		Short:         "Microsoft To Do from the command line",
		Long:          "todo manages Microsoft To Do lists and tasks via Microsoft Graph.\nRun `todo agent-help` for a machine-oriented reference.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.PersistentFlags().BoolVar(&opts.json, "json", os.Getenv("TODO_OUTPUT") == "json",
		"output JSON (also TODO_OUTPUT=json)")
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	root := newRootCmd()
	if err := root.Execute(); err != nil {
		fmt.Fprintln(os.Stderr, "error:", err)
		return ExitUsage
	}
	return ExitOK
}
