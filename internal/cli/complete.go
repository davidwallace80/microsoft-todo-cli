package cli

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

// Shell completion: list names come from Graph (one quick call), task refs
// from the row numbers of the last `todo ls`, with their titles as hints.

func (a *app) completeLists(cmd *cobra.Command, _ []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	g, err := a.graph()
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	lists, err := a.allLists(ctx, g)
	if err != nil {
		return nil, cobra.ShellCompDirectiveNoFileComp
	}
	var out []string
	for _, l := range lists {
		if strings.HasPrefix(strings.ToLower(l.DisplayName), strings.ToLower(toComplete)) {
			out = append(out, l.DisplayName)
		}
	}
	return out, cobra.ShellCompDirectiveNoFileComp
}

func (a *app) completeTasks(_ *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
	var out []string
	for i, r := range a.state().Rows {
		n := strconv.Itoa(i + 1)
		if slices.Contains(args, n) || !strings.HasPrefix(n, toComplete) {
			continue
		}
		if r.Title != "" {
			n += "\t" + r.Title
		}
		out = append(out, n)
	}
	return out, cobra.ShellCompDirectiveNoFileComp | cobra.ShellCompDirectiveKeepOrder
}

type completer func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective)

// first completes only the first positional argument.
func first(c completer) completer {
	return func(cmd *cobra.Command, args []string, toComplete string) ([]string, cobra.ShellCompDirective) {
		if len(args) > 0 {
			return nil, cobra.ShellCompDirectiveNoFileComp
		}
		return c(cmd, args, toComplete)
	}
}

// setupCompletion wires completion into the command tree.
func (a *app) setupCompletion(root *cobra.Command) {
	args := map[string]completer{
		"todo show":            first(a.completeTasks),
		"todo edit":            first(a.completeTasks),
		"todo note":            first(a.completeTasks),
		"todo done":            a.completeTasks,
		"todo undo":            a.completeTasks,
		"todo rm":              a.completeTasks,
		"todo mv":              a.completeTasks,
		"todo step add":        first(a.completeTasks),
		"todo step check":      first(a.completeTasks),
		"todo step uncheck":    first(a.completeTasks),
		"todo step rename":     first(a.completeTasks),
		"todo step rm":         first(a.completeTasks),
		"todo ls":              first(a.completeLists),
		"todo clear":           first(a.completeLists),
		"todo lists rename":    first(a.completeLists),
		"todo lists rm":        first(a.completeLists),
		"todo config set":      first(fixed("client_id", "default_list")),
		"todo config unset":    first(fixed("client_id", "default_list")),
		"todo config get":      first(fixed("client_id", "default_list")),
		"todo skill install":   noFiles,
		"todo agent-help":      noFiles,
		"todo lists add":       noFiles,
		"todo add":             noFiles,
		"todo whoami":          noFiles,
		"todo login":           noFiles,
		"todo logout":          noFiles,
		"todo skill uninstall": noFiles,
	}
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		if fn, ok := args[c.CommandPath()]; ok && c.ValidArgsFunction == nil {
			c.ValidArgsFunction = fn
		}
		for _, name := range []string{"list", "to"} {
			if c.LocalFlags().Lookup(name) != nil {
				_ = c.RegisterFlagCompletionFunc(name, a.completeLists)
			}
		}
		for _, sub := range c.Commands() {
			walk(sub)
		}
	}
	walk(root)
}

func fixed(vals ...string) completer {
	return func(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
		return vals, cobra.ShellCompDirectiveNoFileComp
	}
}

func noFiles(*cobra.Command, []string, string) ([]string, cobra.ShellCompDirective) {
	return nil, cobra.ShellCompDirectiveNoFileComp
}
