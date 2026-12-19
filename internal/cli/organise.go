package cli

import (
	"context"
	"fmt"
	"html"
	"io"
	"os"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/davidwallace80/microsoft-todo-cli/internal/apperr"
	"github.com/davidwallace80/microsoft-todo-cli/internal/dates"
	"github.com/davidwallace80/microsoft-todo-cli/internal/graph"
)

func newNoteCmd(a *app) *cobra.Command {
	var list string
	cmd := &cobra.Command{
		Use:   "note <ref> <text>",
		Short: "Add a line to the end of a task's note",
		Long: "Append text to a task's note, on a new line. Give - as the text to read it from stdin.\n" +
			"The rest of the note is kept. To replace or clear the whole note, use `todo edit <ref> --note`.",
		Example: "  todo note 3 \"Called them, waiting on a quote\"\n" +
			"  git log -1 --format=%s | todo note 3 -",
		Args: cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			text := args[1]
			if text == "-" {
				b, err := io.ReadAll(io.LimitReader(os.Stdin, 1<<20))
				if err != nil {
					return apperr.Wrap(apperr.CodeError, err, "reading stdin")
				}
				text = string(b)
			}
			text = strings.TrimSpace(text)
			if text == "" {
				return apperr.New(apperr.CodeUsage, "nothing to add; the text is empty")
			}
			g, err := a.graph()
			if err != nil {
				return err
			}
			t, l, err := a.findTask(cmd.Context(), g, args[0], list)
			if err != nil {
				return err
			}
			body := appendNote(t.Body, text)
			u, err := g.UpdateTask(cmd.Context(), l.ID, t.ID, graph.TaskInput{Body: &body})
			if err != nil {
				return err
			}
			v := taskView(*u, *l, a.now().Location())
			return a.out.Result(v, func(w io.Writer) { fmt.Fprintf(w, "Note updated: %s\n", v.Title) })
		},
	}
	cmd.Flags().StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
	return cmd
}

// appendNote adds text on a new line, keeping an HTML note HTML.
func appendNote(cur *graph.ItemBody, text string) graph.ItemBody {
	if cur == nil || strings.TrimSpace(cur.Content) == "" {
		return graph.ItemBody{Content: text, ContentType: "text"}
	}
	if strings.EqualFold(cur.ContentType, "html") {
		line := strings.ReplaceAll(html.EscapeString(text), "\n", "<br>")
		return graph.ItemBody{Content: cur.Content + "<br>" + line, ContentType: "html"}
	}
	return graph.ItemBody{Content: strings.TrimRight(cur.Content, " \t\r\n") + "\n" + text, ContentType: "text"}
}

func newClearCmd(a *app) *cobra.Command {
	var list string
	var allLists, yes bool
	cmd := &cobra.Command{
		Use:   "clear [list]",
		Short: "Delete the completed tasks in a list",
		Long: "Delete every completed task in a list (the default list unless one is given), or in\n" +
			"every list with -A. Open tasks are never touched. Needs --yes; without it nothing is\n" +
			"deleted and the error says how many tasks would go. Output is a JSON array of the deleted tasks.",
		Example: "  todo clear groceries --yes\n  todo clear -A --yes --json",
		Args:    cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 1 {
				if list != "" {
					return apperr.New(apperr.CodeUsage, "give the list as an argument or --list, not both")
				}
				list = args[0]
			}
			if allLists && list != "" {
				return apperr.New(apperr.CodeUsage, "--all-lists can't be combined with a list")
			}
			ctx := cmd.Context()
			g, err := a.graph()
			if err != nil {
				return err
			}
			lists, err := a.allLists(ctx, g)
			if err != nil {
				return err
			}
			targets := lists
			where := "all lists"
			if !allLists {
				l, err := a.resolveList(lists, list)
				if err != nil {
					return err
				}
				targets = []graph.TaskList{*l}
				where = l.DisplayName
			}
			done, err := fetchTasks(ctx, g, targets, graph.TaskQuery{Filter: "status eq 'completed'"}, a)
			if err != nil {
				return err
			}
			if len(done) > 0 && !yes {
				return apperr.New(apperr.CodeUsage,
					"this deletes %d completed task(s) from %s; add --yes to go ahead", len(done), where)
			}
			st := a.state()
			results := []Deleted{}
			var first error
			for _, v := range done {
				if err := g.DeleteTask(ctx, v.ListID, v.ID); err != nil {
					if first == nil {
						first = err
					}
					fmt.Fprintf(a.out.Err, "warning: %q: %v\n", v.Title, err)
					continue
				}
				st.Forget(v.ID)
				results = append(results, Deleted{ID: v.ID, ListID: v.ListID, List: v.List, Title: v.Title, Deleted: true})
			}
			_ = st.Save()
			if perr := a.out.Result(results, func(w io.Writer) {
				fmt.Fprintf(w, "Deleted %d completed task(s) from %s\n", len(results), where)
			}); perr != nil {
				return perr
			}
			return first
		},
	}
	f := cmd.Flags()
	f.StringVarP(&list, "list", "l", "", "list name or ID")
	f.BoolVarP(&allLists, "all-lists", "A", false, "clear completed tasks from every list")
	f.BoolVarP(&yes, "yes", "y", false, "confirm deleting")
	return cmd
}

// Moved is the JSON result of mv: the task as it is now, plus where it came from.
// Moving gives a task a new ID; from_id is the old one.
type Moved struct {
	TaskView
	FromID     string `json:"from_id"`
	FromListID string `json:"from_list_id"`
	FromList   string `json:"from_list"`
	Moved      bool   `json:"moved"` // false when it was already in the target list
}

func newMvCmd(a *app) *cobra.Command {
	var list, to string
	var force bool
	cmd := &cobra.Command{
		Use:     "mv <ref>... --to <list>",
		Aliases: []string{"move"},
		Short:   "Move tasks to another list",
		Long: "Move tasks to another list. Graph has no move, so each task is copied (title, status,\n" +
			"importance, note, due date, reminder, repeat, tags, steps and links) and the original is\n" +
			"deleted once the copy is complete. If copying fails, the copy is removed and the original\n" +
			"is left alone.\n\n" +
			"The moved task gets a NEW ID (the result has the old one as from_id) and a new created\n" +
			"date; a completed task's completion date becomes today. Row numbers from the last `ls`\n" +
			"follow the task. File attachments can't be copied: a task with any is refused unless\n" +
			"--force, which moves it without them. Output is a JSON array.",
		Example: "  todo mv 3 --to Work\n  todo mv 2 5 7 --to groceries --json",
		Args:    cobra.MinimumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if strings.TrimSpace(to) == "" {
				return apperr.New(apperr.CodeUsage, "--to is required: the list to move the tasks to")
			}
			ctx := cmd.Context()
			g, err := a.graph()
			if err != nil {
				return err
			}
			lists, err := a.allLists(ctx, g)
			if err != nil {
				return err
			}
			dest, err := resolveNamedList(a, lists, to)
			if err != nil {
				return err
			}
			if dest.WellknownListName == "flaggedEmails" {
				return apperr.New(apperr.CodeUsage, "tasks can't be moved into Flagged Emails")
			}
			type target struct {
				t *graph.Task
				l *graph.TaskList
			}
			// Resolve and check everything before moving anything.
			var targets []target
			for _, ref := range args {
				t, l, err := a.findTask(ctx, g, ref, list)
				if err != nil {
					return err
				}
				if t.HasAttachments && !force && l.ID != dest.ID {
					return apperr.New(apperr.CodeUsage,
						"task %q has file attachments, which can't be copied; --force moves it without them", t.Title)
				}
				targets = append(targets, target{t, l})
			}

			loc := a.now().Location()
			zone := dates.LocalZoneName()
			st := a.state()
			results := []Moved{}
			var first error
			for _, tg := range targets {
				if tg.l.ID == dest.ID {
					results = append(results, Moved{taskView(*tg.t, *tg.l, loc), tg.t.ID, tg.l.ID, tg.l.DisplayName, false})
					continue
				}
				nt, err := moveTask(ctx, g, tg.t, tg.l, dest, loc, zone)
				if nt != nil {
					st.Replace(tg.t.ID, nt.ID, dest.ID)
					results = append(results, Moved{taskView(*nt, *dest, loc), tg.t.ID, tg.l.ID, tg.l.DisplayName, true})
				}
				if err != nil {
					if first == nil {
						first = err
					}
					fmt.Fprintf(a.out.Err, "warning: %q: %v\n", tg.t.Title, err)
				}
			}
			_ = st.Save()
			if len(results) > 0 || first == nil {
				if perr := a.out.Result(results, func(w io.Writer) {
					for _, r := range results {
						if r.Moved {
							fmt.Fprintf(w, "Moved: %s (%s → %s)\n", r.Title, r.FromList, r.List)
						} else {
							fmt.Fprintf(w, "Already in %s: %s\n", r.List, r.Title)
						}
					}
				}); perr != nil {
					return perr
				}
			}
			return first
		},
	}
	f := cmd.Flags()
	f.StringVarP(&list, "list", "l", "", "list to look in (name or ID)")
	f.StringVar(&to, "to", "", "list to move the tasks to (name or ID)")
	f.BoolVar(&force, "force", false, "move tasks with file attachments, dropping the attachments")
	return cmd
}

// resolveNamedList resolves a list the caller named, so an empty name can't
// quietly mean the default list.
func resolveNamedList(a *app, lists []graph.TaskList, ref string) (*graph.TaskList, error) {
	if strings.TrimSpace(ref) == "" {
		return nil, apperr.New(apperr.CodeUsage, "list name is empty")
	}
	return a.resolveList(lists, ref)
}

// moveTask copies t from one list to another and deletes the original. It
// returns the new task whenever the copy exists, even if deleting the original
// failed; on any earlier failure it removes the partial copy and returns nil.
func moveTask(ctx context.Context, g *graph.Client, t *graph.Task, from, to *graph.TaskList, loc *time.Location, zone string) (*graph.Task, error) {
	steps, err := g.ChecklistItems(ctx, from.ID, t.ID)
	if err != nil {
		return nil, err
	}
	links, err := g.LinkedResources(ctx, from.ID, t.ID)
	if err != nil {
		return nil, err
	}

	in := graph.TaskInput{Title: &t.Title, Status: &t.Status, Importance: &t.Importance}
	if t.Body != nil && strings.TrimSpace(t.Body.Content) != "" {
		in.Body = t.Body
	}
	if len(t.Categories) > 0 {
		cats := t.Categories
		in.Categories = &cats
	}
	// Due dates go back as local midnight with the zone name, as when adding:
	// sending Graph's stored UTC value would land on the wrong day.
	if v := taskView(*t, *from, loc); v.Due != nil {
		if day, err := time.ParseInLocation(dates.Layout, *v.Due, loc); err == nil {
			dt, tz := dates.GraphDue(day, zone)
			in.Due = &graph.DateTimeTimeZone{DateTime: dt, TimeZone: tz}
		}
	}
	if t.Recurrence != nil && in.Due != nil {
		in.Recurrence = t.Recurrence
	}
	if t.IsReminderOn && t.ReminderDateTime != nil {
		in.Reminder = t.ReminderDateTime
	}

	nt, err := g.CreateTask(ctx, to.ID, in)
	if err != nil {
		return nil, apperr.Wrap(apperr.From(err).Code, err, "couldn't copy it to %s; nothing was moved", to.DisplayName)
	}
	undo := func(cause error, what string) error {
		code := apperr.From(cause).Code
		if derr := g.DeleteTask(ctx, to.ID, nt.ID); derr != nil {
			return apperr.Wrap(code, cause, "%s failed, and removing the partial copy (ID %s) from %s also failed; the original is untouched",
				what, nt.ID, to.DisplayName)
		}
		return apperr.Wrap(code, cause, "%s failed; nothing was moved", what)
	}
	for _, s := range steps {
		if _, err := g.CreateChecklistItem(ctx, to.ID, nt.ID, s.DisplayName, s.IsChecked); err != nil {
			return nil, undo(err, fmt.Sprintf("copying step %q", s.DisplayName))
		}
	}
	for _, r := range links {
		if err := g.CreateLinkedResource(ctx, to.ID, nt.ID, r); err != nil {
			return nil, undo(err, "copying a link")
		}
	}
	if err := g.DeleteTask(ctx, from.ID, t.ID); err != nil {
		return nt, apperr.Wrap(apperr.From(err).Code, err,
			"copied to %s, but deleting the original from %s failed, so it is in both lists", to.DisplayName, from.DisplayName)
	}
	return nt, nil
}
