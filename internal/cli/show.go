package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/dates"
)

func newShowCmd(a *app) *cobra.Command {
	var list string
	cmd := &cobra.Command{
		Use:   "show <ref>",
		Short: "Show one task with its note and steps",
		Long: "Show a task. <ref> is a task ID, or a row number from the last `todo ls`.\n" +
			"A task ID is looked up in --list if given; otherwise in the list it was last seen in,\n" +
			"or the default list and then every other list.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			g, err := a.graph()
			if err != nil {
				return err
			}
			t, l, err := a.findTask(cmd.Context(), g, args[0], list)
			if err != nil {
				return err
			}
			items, err := g.ChecklistItems(cmd.Context(), l.ID, t.ID)
			if err != nil {
				return err
			}
			v := taskView(*t, *l, a.now().Location())
			steps := stepViews(items)
			v.Steps = &steps
			return a.out.Result(v, func(w io.Writer) { printTask(w, v, a) })
		},
	}
	cmd.Flags().StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
	return cmd
}

func printTask(w io.Writer, v TaskView, a *app) {
	now := a.now()
	box := "[ ]"
	if v.Completed {
		box = "[x]"
	}
	fmt.Fprintf(w, "%s %s\n", box, v.Title)
	field := func(k, val string) { fmt.Fprintf(w, "  %-10s %s\n", k+":", val) }
	field("List", v.List)
	field("Status", humanStatus(v.Status))
	if v.Important {
		field("Important", "yes")
	}
	if v.Due != nil {
		field("Due", fmt.Sprintf("%s (%s)", dates.Human(*v.Due, now), *v.Due))
	}
	if v.CompletedDate != nil {
		field("Completed", *v.CompletedDate)
	}
	if v.Reminder != nil {
		field("Reminder", *v.Reminder)
	}
	if v.Recurring {
		field("Repeats", "yes")
	}
	if len(v.Categories) > 0 {
		field("Categories", strings.Join(v.Categories, ", "))
	}
	if v.Note != nil {
		fmt.Fprintln(w, "  Note:")
		for _, line := range strings.Split(*v.Note, "\n") {
			fmt.Fprintf(w, "    %s\n", line)
		}
	}
	if v.Steps != nil && len(*v.Steps) > 0 {
		fmt.Fprintln(w, "  Steps:")
		for _, s := range *v.Steps {
			mark := "[ ]"
			if s.Checked {
				mark = "[x]"
			}
			fmt.Fprintf(w, "    %s %s\n", mark, s.Title)
		}
	}
	field("ID", v.ID)
}

func humanStatus(s string) string {
	switch s {
	case "notStarted":
		return "not started"
	case "inProgress":
		return "in progress"
	case "waitingOnOthers":
		return "waiting on others"
	}
	return s
}
