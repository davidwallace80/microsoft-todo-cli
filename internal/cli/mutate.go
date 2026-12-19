package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/dates"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
	"github.com/davidwallace80/microsoft-todo-cli/internal/recur"
	"github.com/davidwallace80/microsoft-todo-cli/internal/state"
)

// AddResult is a created (or, with --if-missing, found) task.
type AddResult struct {
	TaskView
	Existed bool `json:"existed"` // true when --if-missing matched an open task
}

// addSpec is one task to add, from flags or a --stdin JSON line.
type addSpec struct {
	Title     string   `json:"title"`
	List      string   `json:"list"`
	Due       string   `json:"due"`
	Remind    string   `json:"remind"`
	Repeat    string   `json:"repeat"`
	Important bool     `json:"important"`
	Note      *string  `json:"note"`
	Steps     []string `json:"steps"`
	Tags      []string `json:"tags"`
}

func newAddCmd(a *app) *cobra.Command {
	var spec addSpec
	var note string
	var ifMissing, fromStdin bool
	cmd := &cobra.Command{
		Use:   "add <title>",
		Short: "Add a task",
		Long: "Add a task to a list (default list unless --list is given).\n\n" +
			"--if-missing returns an open task with the same title (case-insensitive) instead\n" +
			"of creating a duplicate, so retries are safe. The result has \"existed\": true then.\n\n" +
			"--tag sets a category (Outlook categories, shown as tags in To Do); repeat it for several.\n" +
			"--repeat makes it recurring (" + recur.Help + ").\n" +
			"A recurring task needs a due date; without --due it starts on the first matching day from today.\n\n" +
			"--stdin reads JSON lines, one task each:\n" +
			"  {\"title\": \"...\", \"list\": \"...\", \"due\": \"fri\", \"remind\": \"fri 9am\", \"repeat\": \"weekly\",\n" +
			"   \"important\": true, \"note\": \"...\", \"steps\": [\"...\"], \"tags\": [\"...\"]}\n" +
			"Flags apply to every line as defaults. Output is a JSON array. All lines are\n" +
			"validated before anything is created.",
		Example: "  todo add \"Buy milk\" -l groceries --due tomorrow\n" +
			"  todo add \"Renew passport\" --important --note \"form at the post office\" --remind \"mon 9am\"\n" +
			"  todo add \"Bins out\" --repeat weekly --due tue\n" +
			"  todo add \"Pack for trip\" --step passport --step charger\n" +
			"  todo add \"Call plumber\" --tag Home --tag Urgent\n" +
			"  printf '%s\\n' '{\"title\":\"a\"}' '{\"title\":\"b\",\"due\":\"+2d\"}' | todo add --stdin --json",
		Args: func(cmd *cobra.Command, args []string) error {
			if fromStdin && len(args) > 0 {
				return apperr.New(apperr.CodeUsage, "give a title or --stdin, not both")
			}
			if !fromStdin && len(args) != 1 {
				return apperr.New(apperr.CodeUsage, "add takes exactly one title (quote it); use --stdin for several")
			}
			return nil
		},
		RunE: func(cmd *cobra.Command, args []string) error {
			if cmd.Flags().Changed("note") {
				spec.Note = &note
			}
			if fromStdin {
				specs, err := readAddSpecs(os.Stdin, spec)
				if err != nil {
					return err
				}
				return a.runAdd(cmd.Context(), specs, ifMissing, true)
			}
			spec.Title = args[0]
			return a.runAdd(cmd.Context(), []addSpec{spec}, ifMissing, false)
		},
	}
	f := cmd.Flags()
	f.StringVarP(&spec.List, "list", "l", "", "list name or ID")
	f.StringVarP(&spec.Due, "due", "d", "", "due date (today, tomorrow, fri, +3d, 2026-12-25)")
	f.StringVarP(&spec.Remind, "remind", "r", "", "reminder (9am, tomorrow 9am, fri 14:30, +2h, 2026-12-25 09:00)")
	f.StringVar(&spec.Repeat, "repeat", "", "repeat: "+recur.Help)
	f.BoolVarP(&spec.Important, "important", "i", false, "mark as important")
	f.StringVar(&note, "note", "", "note text")
	f.StringArrayVar(&spec.Steps, "step", nil, "add a step (repeatable)")
	f.StringArrayVar(&spec.Tags, "tag", nil, "add a category (repeatable)")
	f.BoolVar(&ifMissing, "if-missing", false, "return an existing open task with the same title instead of adding")
	f.BoolVar(&fromStdin, "stdin", false, "read tasks as JSON lines from stdin")
	return cmd
}

func readAddSpecs(r io.Reader, defaults addSpec) ([]addSpec, error) {
	var specs []addSpec
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64*1024), 1024*1024)
	for n := 1; sc.Scan(); n++ {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		s := defaults
		dec := json.NewDecoder(strings.NewReader(line))
		dec.DisallowUnknownFields()
		if err := dec.Decode(&s); err != nil {
			return nil, apperr.Wrap(apperr.CodeUsage, err, "stdin line %d", n)
		}
		specs = append(specs, s)
	}
	if err := sc.Err(); err != nil {
		return nil, apperr.Wrap(apperr.CodeError, err, "reading stdin")
	}
	if len(specs) == 0 {
		return nil, apperr.New(apperr.CodeUsage, "no tasks on stdin")
	}
	return specs, nil
}

type plannedAdd struct {
	list  *graph.TaskList
	input graph.TaskInput
	title string
	steps []string
}

func (a *app) runAdd(ctx context.Context, specs []addSpec, ifMissing, asArray bool) error {
	g, err := a.graph()
	if err != nil {
		return err
	}
	lists, err := a.allLists(ctx, g)
	if err != nil {
		return err
	}

	// Validate everything before creating anything.
	zone := dates.LocalZoneName()
	plans := make([]plannedAdd, len(specs))
	for i, s := range specs {
		where := ""
		if asArray {
			where = fmt.Sprintf("line %d: ", i+1)
		}
		title := strings.TrimSpace(s.Title)
		if title == "" {
			return apperr.New(apperr.CodeUsage, "%stitle is empty", where)
		}
		l, err := a.resolveList(lists, s.List)
		if err != nil {
			return err
		}
		in := graph.TaskInput{Title: &title, Note: s.Note}
		if s.Important {
			in.Importance = ptr("high")
		}
		if err := a.timing(&in, s.Due, s.Repeat, s.Remind, nil, false, zone); err != nil {
			return apperr.Wrap(apperr.From(err).Code, err, "%sinvalid task", where)
		}
		if tags := cleanTags(s.Tags); len(tags) > 0 {
			in.Categories = &tags
		}
		var steps []string
		for _, st := range s.Steps {
			if st = strings.TrimSpace(st); st != "" {
				steps = append(steps, st)
			}
		}
		plans[i] = plannedAdd{list: l, input: in, title: title, steps: steps}
	}
	if zone == "" && hasDue(plans) {
		fmt.Fprintln(a.out.Err, "warning: local time zone unknown (set TZ); due dates are sent as UTC dates")
	}

	loc := a.now().Location()
	st := a.state()
	results := []AddResult{}
	existing := map[string][]graph.Task{} // list ID → open tasks, for --if-missing
	var failure error
	for _, p := range plans {
		if ifMissing {
			open, ok := existing[p.list.ID]
			if !ok {
				open, err = g.Tasks(ctx, p.list.ID, graph.TaskQuery{Filter: "status ne 'completed'"})
				if err != nil {
					failure = err
					break
				}
				existing[p.list.ID] = open
			}
			if t := findByTitle(open, p.title); t != nil {
				results = append(results, AddResult{taskView(*t, *p.list, loc), true})
				continue
			}
		}
		t, err := g.CreateTask(ctx, p.list.ID, p.input)
		if err != nil {
			failure = err
			break
		}
		if ifMissing {
			existing[p.list.ID] = append(existing[p.list.ID], *t)
		}
		st.Remember([]state.Row{{ID: t.ID, ListID: p.list.ID}})
		v := taskView(*t, *p.list, loc)
		if len(p.steps) > 0 {
			var items []graph.ChecklistItem
			for _, title := range p.steps {
				item, err := g.CreateChecklistItem(ctx, p.list.ID, t.ID, title, false)
				if err != nil {
					failure = apperr.Wrap(apperr.From(err).Code, err, "task %q was added, but adding step %q failed", p.title, title)
					break
				}
				items = append(items, *item)
			}
			steps := stepViews(items)
			v.Steps = &steps
		}
		results = append(results, AddResult{v, false})
		if failure != nil {
			break
		}
	}
	_ = st.Save()

	var printErr error
	if asArray {
		printErr = a.out.Result(results, func(w io.Writer) { printAdded(w, results, a) })
	} else if len(results) == 1 {
		printErr = a.out.Result(results[0], func(w io.Writer) { printAdded(w, results, a) })
	}
	if failure != nil {
		if len(results) > 0 {
			return apperr.Wrap(apperr.From(failure).Code, failure, "stopped after adding %d of %d task(s)", len(results), len(plans))
		}
		return failure
	}
	return printErr
}

func hasDue(ps []plannedAdd) bool {
	for _, p := range ps {
		if p.input.Due != nil {
			return true
		}
	}
	return false
}

func findByTitle(ts []graph.Task, title string) *graph.Task {
	for i := range ts {
		if strings.EqualFold(strings.TrimSpace(ts[i].Title), title) {
			return &ts[i]
		}
	}
	return nil
}

func printAdded(w io.Writer, rs []AddResult, a *app) {
	for _, r := range rs {
		verb := "Added"
		if r.Existed {
			verb = "Already there"
		}
		extra := ""
		if r.Due != nil {
			extra = ", due " + dates.Human(*r.Due, a.now())
		}
		fmt.Fprintf(w, "%s: %s (%s%s)\n", verb, r.Title, r.List, extra)
	}
}

func newEditCmd(a *app) *cobra.Command {
	var list, title, due, remind, repeat, note string
	var tags, untags []string
	var important, clearTags bool
	cmd := &cobra.Command{
		Use:   "edit <ref>",
		Short: "Change a task's title, due date, reminder, repeat, importance, note or tags",
		Long: "Change a task. Only the flags given are changed.\n" +
			"--tag adds a category and --untag removes one (both repeatable); --clear-tags removes all.\n" +
			"\"none\" clears --due, --remind and --repeat; --note \"\" clears the note;\n" +
			"--important=false unmarks. Clearing the due date also stops a task repeating.\n" +
			"--repeat without --due keeps the task's due date (or starts from today).",
		Example: "  todo edit 3 --due fri --remind \"fri 9am\"\n" +
			"  todo edit 3 --repeat \"every 2 weeks\"\n" +
			"  todo edit 3 --important=false --note \"\" --remind none\n" +
			"  todo edit 3 --tag Urgent --untag Someday",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			fl := cmd.Flags()
			var in graph.TaskInput
			if fl.Changed("title") {
				t := strings.TrimSpace(title)
				if t == "" {
					return apperr.New(apperr.CodeUsage, "--title can't be empty")
				}
				in.Title = &t
			}
			if fl.Changed("important") {
				in.Importance = ptr("normal")
				if important {
					in.Importance = ptr("high")
				}
			}
			if fl.Changed("note") {
				in.Note = &note
			}
			// An empty --due/--remind/--repeat means "none", as before.
			for _, f := range []struct {
				name string
				val  *string
			}{{"due", &due}, {"remind", &remind}, {"repeat", &repeat}} {
				if fl.Changed(f.name) && strings.TrimSpace(*f.val) == "" {
					*f.val = "none"
				}
			}
			timingChanged := fl.Changed("due") || fl.Changed("remind") || fl.Changed("repeat")
			tagsChanged := len(tags) > 0 || len(untags) > 0 || clearTags
			if clearTags && len(untags) > 0 {
				return apperr.New(apperr.CodeUsage, "--clear-tags and --untag can't be combined")
			}
			if in == (graph.TaskInput{}) && !timingChanged && !tagsChanged {
				return apperr.New(apperr.CodeUsage,
					"nothing to change; give --title, --due, --remind, --repeat, --important, --note, --tag, --untag or --clear-tags")
			}
			// Check the timing flags parse before touching the network.
			if timingChanged {
				if err := a.timing(&graph.TaskInput{}, due, repeat, remind, nil, true, ""); err != nil {
					return err
				}
			}

			g, err := a.graph()
			if err != nil {
				return err
			}
			t, l, err := a.findTask(cmd.Context(), g, args[0], list)
			if err != nil {
				return err
			}
			if timingChanged {
				var current *time.Time
				if cur := taskView(*t, *l, a.now().Location()).Due; cur != nil {
					if d, err := time.ParseInLocation(dates.Layout, *cur, a.now().Location()); err == nil {
						current = &d
					}
				}
				if err := a.timing(&in, due, repeat, remind, current, true, dates.LocalZoneName()); err != nil {
					return err
				}
				// A recurrence can't outlive its due date.
				if in.ClearDue && t.Recurrence != nil {
					in.ClearRecurrence = true
				}
			}
			if tagsChanged {
				next := editTags(t.Categories, tags, untags, clearTags)
				in.Categories = &next
			}
			updated, err := g.UpdateTask(cmd.Context(), l.ID, t.ID, in)
			if err != nil {
				return err
			}
			v := taskView(*updated, *l, a.now().Location())
			return a.out.Result(v, func(w io.Writer) { fmt.Fprintf(w, "Updated: %s\n", v.Title) })
		},
	}
	f := cmd.Flags()
	f.StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
	f.StringVar(&title, "title", "", "new title")
	f.StringVarP(&due, "due", "d", "", "new due date, or none")
	f.StringVarP(&remind, "remind", "r", "", "new reminder (9am, tomorrow 9am, fri 14:30, +2h), or none")
	f.StringVar(&repeat, "repeat", "", "new repeat ("+recur.Help+"), or none")
	f.BoolVarP(&important, "important", "i", false, "mark important (--important=false to unmark)")
	f.StringVar(&note, "note", "", "new note (\"\" clears it)")
	f.StringArrayVar(&tags, "tag", nil, "add a category (repeatable)")
	f.StringArrayVar(&untags, "untag", nil, "remove a category (repeatable, case-insensitive)")
	f.BoolVar(&clearTags, "clear-tags", false, "remove all categories")
	return cmd
}

// cleanTags trims tags and drops blanks and case-insensitive duplicates.
func cleanTags(in []string) []string {
	out := []string{}
	for _, t := range in {
		t = strings.TrimSpace(t)
		if t != "" && !containsFold(out, t) {
			out = append(out, t)
		}
	}
	return out
}

// editTags applies --tag/--untag/--clear-tags to a task's categories.
func editTags(current, add, remove []string, clear bool) []string {
	out := []string{}
	if !clear {
		for _, c := range current {
			if !containsFold(remove, c) {
				out = append(out, c)
			}
		}
	}
	for _, t := range cleanTags(add) {
		if !containsFold(out, t) {
			out = append(out, t)
		}
	}
	return out
}

func containsFold(list []string, s string) bool {
	s = strings.TrimSpace(s)
	for _, v := range list {
		if strings.EqualFold(strings.TrimSpace(v), s) {
			return true
		}
	}
	return false
}

// forEachTask resolves refs up front, then applies fn to each, collecting
// results. It keeps going after a failure and returns the first error.
func (a *app) forEachTask(ctx context.Context, refs []string, list string,
	fn func(g *graph.Client, t *graph.Task, l *graph.TaskList) (any, error)) ([]any, error) {
	g, err := a.graph()
	if err != nil {
		return nil, err
	}
	type target struct {
		t *graph.Task
		l *graph.TaskList
	}
	// Resolve every ref first: a typo shouldn't leave half the batch applied.
	targets := make([]target, len(refs))
	for i, ref := range refs {
		t, l, err := a.findTask(ctx, g, ref, list)
		if err != nil {
			return nil, err
		}
		targets[i] = target{t, l}
	}
	results := []any{}
	var first error
	for _, tg := range targets {
		r, err := fn(g, tg.t, tg.l)
		if err != nil {
			if first == nil {
				first = err
			}
			fmt.Fprintf(a.out.Err, "warning: %q: %v\n", tg.t.Title, err)
			continue
		}
		results = append(results, r)
	}
	return results, first
}

func newStatusCmd(a *app, use, short, status, verb string) *cobra.Command {
	var list string
	cmd := &cobra.Command{
		Use:   use + " <ref>...",
		Short: short,
		Long: short + ". Refs are task IDs or row numbers from the last `todo ls`.\n" +
			"Tasks already in that state are left as they are and still reported. Output is a JSON array.",
		Args: cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			loc := a.now().Location()
			results, err := a.forEachTask(cmd.Context(), args, list, func(g *graph.Client, t *graph.Task, l *graph.TaskList) (any, error) {
				if (t.Status == "completed") == (status == "completed") {
					return taskView(*t, *l, loc), nil
				}
				u, err := g.UpdateTask(cmd.Context(), l.ID, t.ID, graph.TaskInput{Status: &status})
				if err != nil {
					return nil, err
				}
				return taskView(*u, *l, loc), nil
			})
			if len(results) > 0 || err == nil {
				if perr := a.out.Result(results, func(w io.Writer) {
					for _, r := range results {
						fmt.Fprintf(w, "%s: %s\n", verb, r.(TaskView).Title)
					}
				}); perr != nil {
					return perr
				}
			}
			return err
		},
	}
	cmd.Flags().StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
	return cmd
}

func newDoneCmd(a *app) *cobra.Command {
	return newStatusCmd(a, "done", "Mark tasks completed", "completed", "Done")
}

func newUndoCmd(a *app) *cobra.Command {
	return newStatusCmd(a, "undo", "Mark completed tasks as not done", "notStarted", "Reopened")
}

// Deleted is the JSON result of rm.
type Deleted struct {
	ID      string `json:"id"`
	ListID  string `json:"list_id"`
	List    string `json:"list"`
	Title   string `json:"title"`
	Deleted bool   `json:"deleted"`
}

func newRmCmd(a *app) *cobra.Command {
	var list string
	cmd := &cobra.Command{
		Use:     "rm <ref>...",
		Aliases: []string{"delete"},
		Short:   "Delete tasks",
		Long:    "Delete tasks permanently. Refs are task IDs or row numbers from the last `todo ls`. No prompt.",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			st := a.state()
			results, err := a.forEachTask(cmd.Context(), args, list, func(g *graph.Client, t *graph.Task, l *graph.TaskList) (any, error) {
				if err := g.DeleteTask(cmd.Context(), l.ID, t.ID); err != nil {
					return nil, err
				}
				st.Forget(t.ID)
				return Deleted{ID: t.ID, ListID: l.ID, List: l.DisplayName, Title: t.Title, Deleted: true}, nil
			})
			_ = st.Save()
			if len(results) > 0 || err == nil {
				if perr := a.out.Result(results, func(w io.Writer) {
					for _, r := range results {
						fmt.Fprintf(w, "Deleted: %s\n", r.(Deleted).Title)
					}
				}); perr != nil {
					return perr
				}
			}
			return err
		},
	}
	cmd.Flags().StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
	return cmd
}

func ptr[T any](v T) *T { return &v }

// timing fills the due date, recurrence and reminder parts of a task input.
// due/repeat/remind are user strings ("" = leave alone); in edit mode "none"
// clears each one. current is the task's existing due date, if any.
func (a *app) timing(in *graph.TaskInput, due, repeat, remind string, current *time.Time, editing bool, zone string) error {
	now := a.now()
	none := func(v string) bool { return editing && strings.EqualFold(strings.TrimSpace(v), "none") }

	var day *time.Time
	switch {
	case none(due):
		if repeat != "" && !none(repeat) {
			return apperr.New(apperr.CodeUsage, "a repeating task needs a due date; don't combine --repeat with --due none")
		}
		in.ClearDue = true
	case due != "":
		d, err := dates.Parse(due, now)
		if err != nil {
			return apperr.Wrap(apperr.CodeUsage, err, "--due")
		}
		day = &d
	}

	switch {
	case none(repeat):
		in.ClearRecurrence = true
	case repeat != "":
		spec, err := recur.Parse(repeat)
		if err != nil {
			return apperr.Wrap(apperr.CodeUsage, err, "--repeat")
		}
		if day == nil {
			if current != nil {
				day = current
			} else {
				d := spec.FirstDue(dates.Midnight(now))
				day = &d
			}
		}
		in.Recurrence = spec.Recurrence(*day)
	}

	if day != nil {
		dt, tz := dates.GraphDue(*day, zone)
		in.Due = &graph.DateTimeTimeZone{DateTime: dt, TimeZone: tz}
	}

	switch {
	case none(remind):
		in.ClearReminder = true
	case remind != "":
		t, err := dates.ParseDateTime(remind, now)
		if err != nil {
			return apperr.Wrap(apperr.CodeUsage, err, "--remind")
		}
		dt, tz := dates.GraphInstant(t)
		in.Reminder = &graph.DateTimeTimeZone{DateTime: dt, TimeZone: tz}
	}
	return nil
}
