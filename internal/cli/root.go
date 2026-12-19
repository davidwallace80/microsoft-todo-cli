// Package cli wires up the todo command tree.
package cli

import (
	"context"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"github.com/spf13/cobra"

	"microsoft-todo-cli/internal/apperr"
	"microsoft-todo-cli/internal/auth"
	"microsoft-todo-cli/internal/config"
	"microsoft-todo-cli/internal/graph"
	"microsoft-todo-cli/internal/output"
)

// Set at build time via -ldflags "-X microsoft-todo-cli/internal/cli.version=...".
var version = "dev"

// app holds state shared by all commands.
type app struct {
	out  *output.Printer
	json bool
}

// authenticator builds an Authenticator from config, failing with a clear
// config_missing error when no client ID is set.
func (a *app) authenticator() (*auth.Authenticator, error) {
	cfg, err := config.Load()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeError, err, "loading config")
	}
	if cfg.ClientID == "" {
		return nil, apperr.New(apperr.CodeConfigMissing,
			"no client_id configured; run `todo config set client_id <id>` or `todo login --client-id <id>`")
	}
	dir, err := config.Dir()
	if err != nil {
		return nil, apperr.Wrap(apperr.CodeError, err, "locating config dir")
	}
	return auth.New(cfg.ClientID, dir)
}

// graph returns a Graph client authenticated with the cached session.
func (a *app) graph() (*graph.Client, error) {
	au, err := a.authenticator()
	if err != nil {
		return nil, err
	}
	return graph.New(au), nil
}

func newRootCmd(a *app) *cobra.Command {
	root := &cobra.Command{
		Use:   "todo",
		Short: "Microsoft To Do from the command line",
		Long: "todo manages Microsoft To Do lists and tasks via Microsoft Graph.\n" +
			"Use --json for machine-readable output. Run `todo agent-help` for a machine-oriented reference.",
		Version:       version,
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			a.out.JSON = a.json
		},
	}
	root.PersistentFlags().BoolVar(&a.json, "json", os.Getenv("TODO_OUTPUT") == "json",
		"output JSON (also TODO_OUTPUT=json)")
	root.SetFlagErrorFunc(func(_ *cobra.Command, err error) error {
		return apperr.Wrap(apperr.CodeUsage, err, "invalid usage")
	})

	root.AddCommand(
		newLoginCmd(a),
		newLogoutCmd(a),
		newWhoamiCmd(a),
		newConfigCmd(a),
	)
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// JSON mode must be known even if flag parsing fails, so errors are still JSON.
	jsonMode := os.Getenv("TODO_OUTPUT") == "json" || slices.Contains(os.Args[1:], "--json")
	a := &app{out: &output.Printer{JSON: jsonMode, Out: os.Stdout, Err: os.Stderr}}

	root := newRootCmd(a)
	if err := root.ExecuteContext(ctx); err != nil {
		// Errors not raised by our commands come from Cobra itself: bad args, unknown commands.
		if _, ok := err.(*apperr.Error); !ok {
			err = apperr.Wrap(apperr.CodeUsage, err, "invalid usage")
		}
		return a.out.Error(err)
	}
	return apperr.ExitOK
}
