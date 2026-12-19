package cli

import (
	"context"
	"io"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
)

func newStepCmd(a *app) *cobra.Command {
	cmd := &cobra.Command{
		Use:     "step",
		Aliases: []string{"steps"},
		Short:   "Add, check, rename or remove a task's steps",
		Long: "Manage a task's steps (checklist items).\n" +
			"<task> is a task ID or a row number from the last `todo ls`. <step> is a step\n" +
			"number as shown by `todo show` (1, 2, ...) or a step ID. Every subcommand prints\n" +
			"the task with its steps afterwards.",
	}
	var list string
	withTask := func(c *cobra.Command) *cobra.Command {
		c.Flags().StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
		return c
	}

	add := withTask(&cobra.Command{
		Use:     "add <task> <step>...",
		Short:   "Add steps to a task",
		Example: "  todo step add 2 \"Book flights\" \"Renew passport\"",
		Args:    cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			var titles []string
			for _, t := range args[1:] {
				if t = strings.TrimSpace(t); t == "" {
					return apperr.New(apperr.CodeUsage, "step text can't be empty")
				}
				titles = append(titles, t)
			}
			return a.changeSteps(cmd.Context(), args[0], list, nil, func(g *graph.Client, l *graph.TaskList, t *graph.Task, _ []graph.ChecklistItem) error {
				for _, title := range titles {
					if _, err := g.CreateChecklistItem(cmd.Context(), l.ID, t.ID, title, false); err != nil {
						return err
					}
				}
				return nil
			})
		},
	})

	setChecked := func(use, short string, checked bool) *cobra.Command {
		return withTask(&cobra.Command{
			Use:   use + " <task> <step>...",
			Short: short,
			Args:  cobra.MinimumNArgs(2),
			RunE: func(cmd *cobra.Command, args []string) error {
				return a.changeSteps(cmd.Context(), args[0], list, args[1:], func(g *graph.Client, l *graph.TaskList, t *graph.Task, steps []graph.ChecklistItem) error {
					for _, s := range steps {
						if s.IsChecked == checked {
							continue
						}
						if _, err := g.UpdateChecklistItem(cmd.Context(), l.ID, t.ID, s.ID, graph.StepInput{Checked: &checked}); err != nil {
							return err
						}
					}
					return nil
				})
			},
		})
	}

	rename := withTask(&cobra.Command{
		Use:   "rename <task> <step> <new text>",
		Short: "Change a step's text",
		Args:  cobra.ExactArgs(3),
		RunE: func(cmd *cobra.Command, args []string) error {
			title := strings.TrimSpace(args[2])
			if title == "" {
				return apperr.New(apperr.CodeUsage, "step text can't be empty")
			}
			return a.changeSteps(cmd.Context(), args[0], list, args[1:2], func(g *graph.Client, l *graph.TaskList, t *graph.Task, steps []graph.ChecklistItem) error {
				_, err := g.UpdateChecklistItem(cmd.Context(), l.ID, t.ID, steps[0].ID, graph.StepInput{Title: &title})
				return err
			})
		},
	})

	rm := withTask(&cobra.Command{
		Use:     "rm <task> <step>...",
		Aliases: []string{"delete"},
		Short:   "Remove steps from a task",
		Args:    cobra.MinimumNArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			return a.changeSteps(cmd.Context(), args[0], list, args[1:], func(g *graph.Client, l *graph.TaskList, t *graph.Task, steps []graph.ChecklistItem) error {
				for _, s := range steps {
					if err := g.DeleteChecklistItem(cmd.Context(), l.ID, t.ID, s.ID); err != nil {
						return err
					}
				}
				return nil
			})
		},
	})

	cmd.AddCommand(add, setChecked("check", "Tick steps", true), setChecked("uncheck", "Untick steps", false), rename, rm)
	return cmd
}

// changeSteps finds the task and the steps named by stepRefs (all of them are
// resolved before anything changes), applies fn, then prints the task with its
// current steps.
func (a *app) changeSteps(ctx context.Context, taskRef, list string, stepRefs []string,
	fn func(g *graph.Client, l *graph.TaskList, t *graph.Task, steps []graph.ChecklistItem) error) error {
	g, err := a.graph()
	if err != nil {
		return err
	}
	t, l, err := a.findTask(ctx, g, taskRef, list)
	if err != nil {
		return err
	}
	items, err := g.ChecklistItems(ctx, l.ID, t.ID)
	if err != nil {
		return err
	}
	var chosen []graph.ChecklistItem
	for _, ref := range stepRefs {
		s, err := resolveStep(items, ref, t.Title)
		if err != nil {
			return err
		}
		chosen = append(chosen, s)
	}
	if err := fn(g, l, t, chosen); err != nil {
		return err
	}
	if items, err = g.ChecklistItems(ctx, l.ID, t.ID); err != nil {
		return err
	}
	v := taskView(*t, *l, a.now().Location())
	steps := stepViews(items)
	v.Steps = &steps
	return a.out.Result(v, func(w io.Writer) { printTask(w, v, a) })
}

func resolveStep(items []graph.ChecklistItem, ref, task string) (graph.ChecklistItem, error) {
	ref = strings.TrimSpace(ref)
	if n, err := strconv.Atoi(ref); err == nil {
		if n < 1 || n > len(items) {
			return graph.ChecklistItem{}, apperr.New(apperr.CodeNotFound,
				"step %d is out of range; %q has %d step(s)", n, task, len(items))
		}
		return items[n-1], nil
	}
	for _, it := range items {
		if it.ID == ref {
			return it, nil
		}
	}
	return graph.ChecklistItem{}, apperr.New(apperr.CodeNotFound, "no step %q in %q", ref, task)
}
