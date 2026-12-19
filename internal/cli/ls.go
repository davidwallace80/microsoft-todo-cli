package cli

import (
	"context"
	"fmt"
	"io"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/dates"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/output"
	"github.com/davidwallace80/microsoft-todo-cli/internal/state"
)

type lsOpts struct {
	list      string
	allLists  bool
	all       bool
	done      bool
	important bool
	dueBy     string
	search    string
	tag       string
	limit     int
}

func newLsCmd(a *app) *cobra.Command {
	o := &lsOpts{}
	cmd := &cobra.Command{
		Use:   "ls [list]",
		Short: "List tasks (open tasks in the default list unless told otherwise)",
		Long: "List tasks. Without a list, uses default_list from config or To Do's \"Tasks\" list.\n" +
			"Rows are numbered; the numbers work as task references until the next `ls`.\n" +
			"Sorted: open tasks by due date (undated last), important first; then completed, newest first.",
		Example: "  todo ls\n  todo ls groceries\n  todo ls -A --tag Urgent\n  todo ls -A --due-by today\n  todo ls --done --limit 5 --json",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				if o.list != "" {
					return apperr.New(apperr.CodeUsage, "give the list as an argument or --list, not both")
				}
				o.list = args[0]
			}
			return a.runLs(cmd.Context(), o)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&o.list, "list", "l", "", "list name or ID")
	f.BoolVarP(&o.allLists, "all-lists", "A", false, "search every list")
	f.BoolVarP(&o.all, "all", "a", false, "include completed tasks")
	f.BoolVar(&o.done, "done", false, "only completed tasks")
	f.BoolVarP(&o.important, "important", "i", false, "only important tasks")
	f.StringVar(&o.dueBy, "due-by", "", "only tasks due on or before DATE (today, fri, +3d, 2026-12-25)")
	f.StringVarP(&o.search, "search", "s", "", "only tasks whose title or note contains TEXT (case-insensitive)")
	f.StringVarP(&o.tag, "tag", "t", "", "only tasks with this category (case-insensitive)")
	f.IntVarP(&o.limit, "limit", "n", 0, "show at most N tasks")
	return cmd
}

func (a *app) runLs(ctx context.Context, o *lsOpts) error {
	if o.all && o.done {
		return apperr.New(apperr.CodeUsage, "--all and --done can't be combined")
	}
	if o.allLists && o.list != "" {
		return apperr.New(apperr.CodeUsage, "--all-lists can't be combined with a list")
	}
	if o.limit < 0 {
		return apperr.New(apperr.CodeUsage, "--limit must be positive")
	}
	now := a.now()
	var dueBy string
	if o.dueBy != "" {
		t, err := dates.Parse(o.dueBy, now)
		if err != nil {
			return apperr.Wrap(apperr.CodeUsage, err, "--due-by")
		}
		dueBy = t.Format(dates.Layout)
	}

	g, err := a.graph()
	if err != nil {
		return err
	}
	lists, err := a.allLists(ctx, g)
	if err != nil {
		return err
	}
	targets := lists
	if !o.allLists {
		l, err := a.resolveList(lists, o.list)
		if err != nil {
			return err
		}
		targets = []graph.TaskList{*l}
	}

	var filters []string
	switch {
	case o.done:
		filters = append(filters, "status eq 'completed'")
	case !o.all:
		filters = append(filters, "status ne 'completed'")
	}
	if o.important {
		filters = append(filters, "importance eq 'high'")
	}
	q := graph.TaskQuery{Filter: strings.Join(filters, " and ")}

	views, err := fetchTasks(ctx, g, targets, q, a)
	if err != nil {
		return err
	}

	search := strings.ToLower(o.search)
	kept := views[:0]
	for _, v := range views {
		if dueBy != "" && (v.Due == nil || *v.Due > dueBy) {
			continue
		}
		if o.tag != "" && !containsFold(v.Categories, o.tag) {
			continue
		}
		if search != "" && !strings.Contains(strings.ToLower(v.Title), search) &&
			(v.Note == nil || !strings.Contains(strings.ToLower(*v.Note), search)) {
			continue
		}
		kept = append(kept, v)
	}
	sortTasks(kept)
	if o.limit > 0 && len(kept) > o.limit {
		kept = kept[:o.limit]
	}

	st := a.state()
	rows := make([]state.Row, len(kept))
	for i, v := range kept {
		rows[i] = state.Row{ID: v.ID, ListID: v.ListID, Title: v.Title}
	}
	if a.out.JSON {
		// Don't renumber from agent calls: it would shift a human's row numbers.
		st.Remember(rows)
	} else {
		st.SetRows(rows, now)
	}
	_ = st.Save()

	heading := targets[0].DisplayName
	if o.allLists {
		heading = "all lists"
	}
	filtered := o.done || o.important || o.dueBy != "" || o.search != "" || o.tag != ""
	return a.out.Result(kept, func(w io.Writer) { printTaskTable(w, kept, heading, o.allLists, filtered, a) })
}

// fetchTasks gets tasks from each list, a few lists at a time.
func fetchTasks(ctx context.Context, g *graph.Client, lists []graph.TaskList, q graph.TaskQuery, a *app) ([]TaskView, error) {
	results := make([][]TaskView, len(lists))
	errs := make([]error, len(lists))
	sem := make(chan struct{}, 4)
	var wg sync.WaitGroup
	loc := a.now().Location()
	for i, l := range lists {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			tasks, err := g.Tasks(ctx, l.ID, q)
			if err != nil {
				errs[i] = err
				return
			}
			vs := make([]TaskView, len(tasks))
			for j, t := range tasks {
				vs[j] = taskView(t, l, loc)
			}
			results[i] = vs
		}()
	}
	wg.Wait()
	var all []TaskView
	for i := range lists {
		if errs[i] != nil {
			return nil, errs[i]
		}
		all = append(all, results[i]...)
	}
	if all == nil {
		all = []TaskView{} // JSON [] rather than null
	}
	return all, nil
}

func sortTasks(ts []TaskView) {
	sort.SliceStable(ts, func(i, j int) bool {
		a, b := ts[i], ts[j]
		if a.Completed != b.Completed {
			return !a.Completed
		}
		if a.Completed {
			return deref(a.CompletedDate) > deref(b.CompletedDate)
		}
		if (a.Due == nil) != (b.Due == nil) {
			return a.Due != nil
		}
		if a.Due != nil && *a.Due != *b.Due {
			return *a.Due < *b.Due
		}
		if a.Important != b.Important {
			return a.Important
		}
		return a.Created < b.Created
	})
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

func printTaskTable(w io.Writer, ts []TaskView, heading string, showList, filtered bool, a *app) {
	if len(ts) == 0 {
		if filtered {
			fmt.Fprintf(w, "No matching tasks in %s\n", heading)
		} else {
			fmt.Fprintf(w, "No open tasks in %s\n", heading)
		}
		return
	}
	st := a.out.Style
	now := a.now()
	today := now.Format(dates.Layout)
	anyTags := false
	for _, t := range ts {
		anyTags = anyTags || len(t.Categories) > 0
	}
	rows := make([][]output.Cell, len(ts))
	for i, t := range ts {
		box := "[ ]"
		if t.Completed {
			box = "[x]"
		}
		title := box + " " + t.Title
		if t.Important {
			title += " !"
		}
		if t.Repeat != nil {
			title += " ↻"
		}
		titleStyle := (func(string) string)(nil)
		switch {
		case t.Completed:
			titleStyle = st.Dim
		case t.Important:
			titleStyle = st.Bold
		}
		when, whenStyle := "", (func(string) string)(nil)
		if t.Due != nil {
			when = dates.Human(*t.Due, now)
			switch {
			case t.Completed:
				whenStyle = st.Dim
			case *t.Due < today:
				when += " (overdue)"
				whenStyle = st.Red
			case *t.Due == today:
				whenStyle = st.Yellow
			}
		}
		row := []output.Cell{
			{Text: strconv.Itoa(i + 1), Style: st.Dim},
			{Text: title, Style: titleStyle},
			{Text: when, Style: whenStyle},
		}
		if showList {
			row = append(row, output.Cell{Text: t.List, Style: st.Cyan})
		}
		if anyTags {
			tags := ""
			if len(t.Categories) > 0 {
				tags = "#" + strings.Join(t.Categories, " #")
			}
			row = append(row, output.Cell{Text: tags, Style: st.Dim})
		}
		rows[i] = row
	}
	output.Table(w, rows)
}
