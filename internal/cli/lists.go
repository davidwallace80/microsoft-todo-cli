package cli

import (
	"context"
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/resolve"
)

func newListsCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "lists",
		Short: "Show, add, rename or delete task lists",
		Long: "Without a subcommand, show all task lists.\n" +
			"To Do's built-in lists (Tasks, Flagged Emails) can't be renamed or deleted.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			g, err := a.graph()
			if err != nil {
				return err
			}
			lists, err := a.allLists(cmd.Context(), g)
			if err != nil {
				return err
			}
			cfg, err := a.config()
			if err != nil {
				return err
			}
			var defaultID string
			if d, err := resolve.List(lists, "", cfg.DefaultList); err == nil {
				defaultID = d.ID
			}
			views := make([]ListView, len(lists))
			for i, l := range lists {
				views[i] = listView(l, l.ID == defaultID)
			}
			return a.out.Result(views, func(w io.Writer) {
				for _, v := range views {
					marks := ""
					if v.IsDefault {
						marks += " (default)"
					}
					if v.IsShared {
						marks += " (shared)"
					}
					fmt.Fprintf(w, "%s%s\n", v.Name, marks)
				}
			})
		},
	}
	cmd.AddCommand(newListsAddCmd(a), newListsRenameCmd(a), newListsRmCmd(a))
	return cmd
}

func newListsAddCmd(a *app) *cobra.Command {
	var ifMissing bool
	return withFlags(&cobra.Command{
		Use:   "add <name>",
		Short: "Create a list",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[0])
			if name == "" {
				return apperr.New(apperr.CodeUsage, "list name can't be empty")
			}
			g, err := a.graph()
			if err != nil {
				return err
			}
			lists, err := a.allLists(cmd.Context(), g)
			if err != nil {
				return err
			}
			for _, l := range lists {
				if strings.EqualFold(l.DisplayName, name) {
					if ifMissing {
						v := listView(l, false)
						return a.out.Result(v, func(w io.Writer) { fmt.Fprintf(w, "Already there: %s\n", v.Name) })
					}
					return apperr.New(apperr.CodeError, "a list called %q already exists (use --if-missing to reuse it)", l.DisplayName)
				}
			}
			l, err := g.CreateList(cmd.Context(), name)
			if err != nil {
				return err
			}
			v := listView(*l, false)
			return a.out.Result(v, func(w io.Writer) { fmt.Fprintf(w, "Created list: %s\n", v.Name) })
		},
	}, func(c *cobra.Command) {
		c.Flags().BoolVar(&ifMissing, "if-missing", false, "if a list with this name exists, return it instead of failing")
	})
}

func newListsRenameCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "rename <list> <new name>",
		Short: "Rename a list",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			name := strings.TrimSpace(args[1])
			if name == "" {
				return apperr.New(apperr.CodeUsage, "list name can't be empty")
			}
			g, l, err := a.customList(cmd.Context(), args[0], "renamed")
			if err != nil {
				return err
			}
			updated, err := g.RenameList(cmd.Context(), l.ID, name)
			if err != nil {
				return err
			}
			v := listView(*updated, false)
			return a.out.Result(v, func(w io.Writer) { fmt.Fprintf(w, "Renamed %s to %s\n", l.DisplayName, v.Name) })
		},
	}
}

// DeletedList is the JSON result of `lists rm`.
type DeletedList struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Deleted bool   `json:"deleted"`
	Tasks   int    `json:"tasks"` // tasks deleted with it, completed included
}

func newListsRmCmd(a *app) *cobra.Command {
	var yes bool
	return withFlags(&cobra.Command{
		Use:     "rm <list>",
		Aliases: []string{"delete"},
		Short:   "Delete a list and every task in it (needs --yes)",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, l, err := a.customList(cmd.Context(), args[0], "deleted")
			if err != nil {
				return err
			}
			tasks, err := g.Tasks(cmd.Context(), l.ID, graph.TaskQuery{})
			if err != nil {
				return err
			}
			if !yes {
				return apperr.New(apperr.CodeUsage,
					"deleting list %q also deletes its %d task(s); pass --yes to confirm", l.DisplayName, len(tasks))
			}
			if err := g.DeleteList(cmd.Context(), l.ID); err != nil {
				return err
			}
			res := DeletedList{ID: l.ID, Name: l.DisplayName, Deleted: true, Tasks: len(tasks)}
			return a.out.Result(res, func(w io.Writer) {
				fmt.Fprintf(w, "Deleted list %s (%d task(s))\n", res.Name, res.Tasks)
			})
		},
	}, func(c *cobra.Command) {
		c.Flags().BoolVarP(&yes, "yes", "y", false, "confirm deleting the list and all its tasks")
	})
}

// customList resolves a list the user may change; built-in lists are refused.
func (a *app) customList(ctx context.Context, ref, verb string) (*graph.Client, *graph.TaskList, error) {
	g, err := a.graph()
	if err != nil {
		return nil, nil, err
	}
	lists, err := a.allLists(ctx, g)
	if err != nil {
		return nil, nil, err
	}
	// Match the named list only; an empty ref must not mean "the default list" here.
	if strings.TrimSpace(ref) == "" {
		return nil, nil, apperr.New(apperr.CodeUsage, "name the list")
	}
	l, err := resolve.List(lists, ref, "")
	if err != nil {
		return nil, nil, err
	}
	if l.WellknownListName != "" && l.WellknownListName != "none" {
		return nil, nil, apperr.New(apperr.CodeUsage, "%q is a built-in To Do list and can't be %s", l.DisplayName, verb)
	}
	return g, l, nil
}

func withFlags(c *cobra.Command, add func(*cobra.Command)) *cobra.Command {
	add(c)
	return c
}
