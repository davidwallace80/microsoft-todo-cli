// Package cli wires up the todo command tree.
package cli

import (
	"context"
	"fmt"
	"os"
	"os/signal"
	"runtime/debug"
	"slices"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/auth"
	"github.com/davidwallace80/microsoft-todo-cli/internal/config"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/output"
	"github.com/davidwallace80/microsoft-todo-cli/internal/resolve"
	"github.com/davidwallace80/microsoft-todo-cli/internal/state"
)

// Set at build time via -ldflags "-X github.com/davidwallace80/microsoft-todo-cli/internal/cli.version=...".
var version = "dev"

// buildVersion is the version shown by --version. Builds from the Makefile set
// version via -ldflags; `go install ...@v1.2.3` builds fall back to the module
// version Go records in the binary.
func buildVersion() string {
	if version != "dev" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return version
}

// app holds state shared by all commands.
type app struct {
	out  *output.Printer
	json bool

	// Overridable in tests.
	newGraph func() (*graph.Client, error)
	clock    func() time.Time

	cfg   *config.Config
	st    *state.State
	lists []graph.TaskList
}

// allLists fetches the user's lists once per command.
func (a *app) allLists(ctx context.Context, g *graph.Client) ([]graph.TaskList, error) {
	if a.lists == nil {
		ls, err := g.Lists(ctx)
		if err != nil {
			return nil, err
		}
		a.lists = ls
	}
	return a.lists, nil
}

func (a *app) now() time.Time {
	if a.clock != nil {
		return a.clock()
	}
	return time.Now()
}

func (a *app) config() (*config.Config, error) {
	if a.cfg == nil {
		c, err := config.Load()
		if err != nil {
			return nil, apperr.Wrap(apperr.CodeError, err, "loading config")
		}
		a.cfg = c
	}
	return a.cfg, nil
}

func (a *app) state() *state.State {
	if a.st == nil {
		a.st = state.Load()
	}
	return a.st
}

// resolveList finds a list by reference, falling back to the configured default.
func (a *app) resolveList(lists []graph.TaskList, ref string) (*graph.TaskList, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
	}
	return resolve.List(lists, ref, cfg.DefaultList)
}

// findTask resolves a task reference and fetches the task. The list is, in order:
// --list if given, the list cached for that task, or the default list.
func (a *app) findTask(ctx context.Context, g *graph.Client, ref, listRef string) (*graph.Task, *graph.TaskList, error) {
	st := a.state()
	tr, err := resolve.Task(ref, st)
	if err != nil {
		return nil, nil, err
	}
	lists, err := a.allLists(ctx, g)
	if err != nil {
		return nil, nil, err
	}
	// Candidate lists, in the order to try them.
	var candidates []*graph.TaskList
	switch {
	case listRef != "":
		l, err := a.resolveList(lists, listRef)
		if err != nil {
			return nil, nil, err
		}
		candidates = []*graph.TaskList{l}
	case tr.ListID != "":
		for i := range lists {
			if lists[i].ID == tr.ListID {
				candidates = []*graph.TaskList{&lists[i]}
			}
		}
		if candidates == nil {
			st.Forget(tr.ID)
			_ = st.Save()
			return nil, nil, apperr.New(apperr.CodeNotFound, "the list task %q was in no longer exists", ref)
		}
	default:
		// Unknown ID: default list first, then every other list.
		if def, err := a.resolveList(lists, ""); err == nil {
			candidates = append(candidates, def)
		}
		for i := range lists {
			if len(candidates) == 0 || lists[i].ID != candidates[0].ID {
				candidates = append(candidates, &lists[i])
			}
		}
	}

	var t *graph.Task
	var list *graph.TaskList
	for _, c := range candidates {
		t, err = g.Task(ctx, c.ID, tr.ID)
		if err == nil {
			list = c
			break
		}
		if !isMissing(err) {
			return nil, nil, err
		}
	}
	if list == nil {
		st.Forget(tr.ID)
		_ = st.Save()
		where := "any list"
		if len(candidates) == 1 {
			where = fmt.Sprintf("list %q", candidates[0].DisplayName)
		}
		return nil, nil, apperr.New(apperr.CodeNotFound, "task %q not found in %s", ref, where)
	}
	st.Remember([]state.Row{{ID: t.ID, ListID: list.ID}})
	_ = st.Save()
	return t, list, nil
}

// authenticator builds an Authenticator from config, failing with a clear
// config_missing error when no client ID is set.
func (a *app) authenticator() (*auth.Authenticator, error) {
	cfg, err := a.config()
	if err != nil {
		return nil, err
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
	if a.newGraph != nil {
		return a.newGraph()
	}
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
		Version:       buildVersion(),
		SilenceUsage:  true,
		SilenceErrors: true,
		PersistentPreRun: func(cmd *cobra.Command, _ []string) {
			a.out.JSON = a.json
			if a.json {
				a.out.Style = output.Style{}
			}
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
		newListsCmd(a),
		newLsCmd(a),
		newShowCmd(a),
		newAddCmd(a),
		newEditCmd(a),
		newDoneCmd(a),
		newUndoCmd(a),
		newRmCmd(a),
		newMvCmd(a),
		newNoteCmd(a),
		newClearCmd(a),
		newStepCmd(a),
		newAPICmd(a),
		newAgentHelpCmd(a),
		newSkillCmd(a),
	)
	a.setupCompletion(root)
	return root
}

// Execute runs the CLI and returns the process exit code.
func Execute() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// JSON mode must be known even if flag parsing fails, so errors are still JSON.
	jsonMode := os.Getenv("TODO_OUTPUT") == "json" || slices.Contains(os.Args[1:], "--json")
	a := &app{out: &output.Printer{JSON: jsonMode, Out: os.Stdout, Err: os.Stderr,
		Style: output.Style{On: !jsonMode && output.ColorEnabled(os.Stdout)}}}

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

// isMissing reports whether a Graph error means the task isn't in that list.
// Graph answers 400 (not 404) for an ID that belongs to another list or isn't an ID.
func isMissing(err error) bool {
	e := apperr.From(err)
	return e.Code == apperr.CodeNotFound || strings.Contains(e.Error(), "graph 400")
}
