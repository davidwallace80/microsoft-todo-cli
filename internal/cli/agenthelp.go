package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// agentGuide is the hand-written part of `todo agent-help`. The command
// reference below it is generated from the command tree, so it can't drift.
const agentGuide = `# todo: Microsoft To Do CLI, agent reference

Manage the user's Microsoft To Do lists and tasks. Personal Microsoft accounts.

## Rules

- Always pass --json (or set TODO_OUTPUT=json). stdout then holds only JSON data;
  errors go to stderr as one line: {"error":{"code":"...","message":"..."}}.
- Nothing prompts. If the user isn't signed in you get exit code 3
  (auth_required): ask the user to run ` + "`todo login`" + ` themselves; it needs a browser.
- Refer to tasks by the "id" from JSON output. Row numbers (1, 2, 3...) belong to
  the user's last human ` + "`todo ls`" + ` and may be stale; avoid them. ` + "`ls --json`" + ` never
  renumbers rows.
- A task ID is found in whatever list it's in; pass --list <list_id> to skip the search.
- Lists can be given by "id", exact name, or unique name prefix (case-insensitive).
  An ambiguous name fails with exit 5 listing the candidates; it is never guessed.
- To retry an add safely, use --if-missing: an open task with the same title is
  returned ("existed": true) instead of a duplicate being created.
- Batches (done/undo/rm with several refs, add --stdin) check every ref/line first:
  if any is bad, nothing is changed.
- rm deletes permanently with no prompt. Confirm with the user before deleting
  anything they didn't explicitly ask to delete. ` + "`lists rm`" + ` deletes a list and every
  task in it, and refuses without --yes; its error says how many tasks would go.
- Steps are referred to by their number in "steps" (1-based, in order) or their "id".
- mv copies a task to the new list and deletes the original: the task gets a NEW id
  (the result's "from_id" is the old one). Use the new id afterwards.
- ` + "`clear`" + ` deletes every completed task in a list and refuses without --yes. Only
  run it when the user asks to clear out completed tasks.
- ` + "`note`" + ` appends a line to a task's note; ` + "`edit --note`" + ` replaces the whole note.
- Tags are To Do categories: add --tag, edit --tag/--untag/--clear-tags, ls --tag.
- My Day and start dates aren't in Microsoft's API; don't promise them.
- A repeating task always has a due date. Completing it makes To Do create the next
  occurrence as a new task with a new id.

## Exit codes

0 ok · 1 error (incl. config_missing, config_invalid) · 2 usage · 3 auth_required ·
4 not_found · 5 ambiguous · 6 unavailable (Graph throttled or down; retry later)

## Dates

Input DATE: today, tomorrow, yesterday, mon..sun (next such day, today included),
+3d, +2w, YYYY-MM-DD. Output dates are YYYY-MM-DD in the user's local time zone.
Input DATETIME (--remind): 9am, 14:30 (next time it comes round), tomorrow 9am,
fri 14:30, +30m, +2h, YYYY-MM-DD HH:MM. Output reminders are RFC 3339, local offset.
REPEAT: daily, weekdays, weekly, fortnightly, monthly, yearly, every N
days/weeks/months/years, or weekdays like "mon,thu". "none" clears due/remind/repeat
in edit.

## JSON shapes

Task (ls, add, edit, done, undo; show adds "steps"; add adds "existed"):
  {"id", "list_id", "list", "title",
   "status": "notStarted|inProgress|completed|waitingOnOthers|deferred",
   "completed": bool, "important": bool,
   "due": "YYYY-MM-DD"|null, "completed_date": "YYYY-MM-DD"|null,
   "reminder": RFC3339|null, "recurring": bool, "repeat": string|null,
   "note": string|null,
   "categories": [string], "created": RFC3339, "modified": RFC3339,
   "steps": [{"id", "title", "checked": bool}]}
List (lists):
  {"id", "name", "kind": "default|flagged_emails|custom", "is_default": bool,
   "is_owner": bool, "is_shared": bool}
Deleted (rm, clear): {"id", "list_id", "list", "title", "deleted": true}
Moved (mv): Task + {"from_id", "from_list_id", "from_list", "moved": bool}
  ("moved": false when it was already in that list; then id == from_id)
Deleted list (lists rm): {"id", "name", "deleted": true, "tasks": N}
ls, done, undo, rm, mv, clear and add --stdin return arrays; show, add, edit, note, step * and
lists add/rename return one object (step commands return the task with "steps").

## Recipes

  todo lists --json                              # find lists
  todo ls --json                                 # open tasks, default list
  todo ls -A --due-by today --json               # due today or overdue, every list
  todo ls work --search invoice --all --json     # search a list, incl. completed
  todo add "Call dentist" --due fri --if-missing --json
  todo add "Buy milk" -l groceries --json
  todo add "Bins out" --due tue --repeat weekly --remind "mon 7pm" --json
  todo add "Pack" --step passport --step charger --json
  todo step check <id> 1 2 --json                # tick steps 1 and 2
  todo lists add "Holiday" --if-missing --json
  todo mv <id> --to Work --json                  # returns the task's new id
  todo note <id> "Waiting on a quote" --json     # append to the note
  todo add "Call plumber" --tag Home --json
  todo ls -A --tag Home --json
  printf '%s\n' '{"title":"a","due":"+2d"}' '{"title":"b","list":"Work"}' | todo add --stdin --json
  todo edit <id> --due none --note "updated note" --json
  todo done <id> <id> --json
  todo show <id> --json                          # includes note and steps
  todo api /me/todo/lists/<list_id>/tasks/<id>/checklistItems   # raw Graph escape hatch

`

func newAgentHelpCmd(a *app) *cobra.Command {
	return &cobra.Command{
		Use:   "agent-help",
		Short: "Print a complete reference for AI agents (Markdown)",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			w := a.out.Out
			io.WriteString(w, agentGuide)
			writeCommandReference(w, cmd.Root())
			return nil
		},
	}
}

// writeCommandReference prints every runnable command with its flags.
func writeCommandReference(w io.Writer, root *cobra.Command) {
	fmt.Fprintln(w, "## Commands")
	fmt.Fprintln(w)
	fmt.Fprintln(w, "Global: --json  output JSON (also TODO_OUTPUT=json)")
	var walk func(c *cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" || sub.Name() == "completion" || sub.Name() == "agent-help" || sub.Name() == "skill" {
				continue
			}
			if sub.Runnable() {
				fmt.Fprintf(w, "\n%s %s\n  %s\n", c.CommandPath(), sub.Use, sub.Short)
				sub.LocalNonPersistentFlags().VisitAll(func(f *pflag.Flag) {
					if f.Hidden {
						return
					}
					name := "--" + f.Name
					if f.Shorthand != "" {
						name = "-" + f.Shorthand + ", " + name
					}
					if f.Value.Type() != "bool" {
						name += " " + strings.ToUpper(f.Value.Type())
					}
					fmt.Fprintf(w, "    %-24s %s\n", name, f.Usage)
				})
			}
			walk(sub)
		}
	}
	walk(root)
}
