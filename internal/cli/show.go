package cli

import (
	"fmt"
	"io"
	"strings"
	"time"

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
	st := a.out.Style
	box := "[ ]"
	if v.Completed {
		box = "[x]"
	}
	fmt.Fprintf(w, "%s %s\n", box, st.Bold(v.Title))
	field := func(k, val string) { fmt.Fprintf(w, "  %s %s\n", st.Dim(fmt.Sprintf("%-10s", k+":")), val) }
	field("List", v.List)
	field("Status", humanStatus(v.Status))
	if v.Important {
		field("Important", st.Bold("yes"))
	}
	if v.Due != nil {
		due := fmt.Sprintf("%s (%s)", dates.Human(*v.Due, now), *v.Due)
		today := now.Format(dates.Layout)
		switch {
		case !v.Completed && *v.Due < today:
			due = st.Red(due + " overdue")
		case !v.Completed && *v.Due == today:
			due = st.Yellow(due)
		}
		field("Due", due)
	}
	if v.CompletedDate != nil {
		field("Completed", *v.CompletedDate)
	}
	if v.Reminder != nil {
		field("Reminder", humanReminder(*v.Reminder, now))
	}
	if v.Repeat != nil {
		field("Repeats", *v.Repeat)
	}
	if len(v.Categories) > 0 {
		field("Categories", strings.Join(v.Categories, ", "))
	}
	if v.Note != nil {
		fmt.Fprintln(w, "  "+st.Dim("Note:"))
		for _, line := range strings.Split(*v.Note, "\n") {
			fmt.Fprintf(w, "    %s\n", line)
		}
	}
	if v.Steps != nil && len(*v.Steps) > 0 {
		fmt.Fprintln(w, "  "+st.Dim("Steps:"))
		for i, s := range *v.Steps {
			mark := "[ ]"
			if s.Checked {
				mark = "[x]"
			}
			title := s.Title
			if s.Checked {
				title = st.Dim(title)
			}
			fmt.Fprintf(w, "    %d. %s %s\n", i+1, mark, title)
		}
	}
	field("ID", st.Dim(v.ID))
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

// humanReminder shows an RFC 3339 reminder as "tomorrow 9:00am" or "Fri 26 Dec 2:30pm".
func humanReminder(rfc string, now time.Time) string {
	t, err := time.Parse(time.RFC3339, rfc)
	if err != nil {
		return rfc
	}
	t = t.In(now.Location())
	return dates.Human(t.Format(dates.Layout), now) + " " + strings.ToLower(t.Format("3:04PM"))
}
