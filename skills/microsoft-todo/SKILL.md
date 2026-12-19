---
name: microsoft-todo
description: Read and manage the user's Microsoft To Do tasks and lists with the `todo` CLI. Use when the user asks about their to-dos, tasks, reminders or lists in Microsoft To Do, wants to add, find, complete, change or delete a task, asks what is due or overdue, or wants to capture action items into To Do.
---

# Microsoft To Do via `todo`

The `todo` command talks to the user's Microsoft To Do through Microsoft Graph.

## Before the first call

If `todo` isn't found, try `~/go/bin/todo` (Go's install folder may not be on
the shell's PATH); if that fails too, tell the user it isn't installed.

Run `todo agent-help` once per session and follow it. It is the complete, current
reference: rules, every command and flag, JSON shapes and exit codes.

## Essentials

- Always pass `--json`. Parse stdout; on failure, stderr has `{"error":{"code","message"}}`.
- Exit 3 (`auth_required`): the user isn't signed in. Ask them to run `todo login`
  in their own terminal (it needs a browser). Don't run it yourself.
- Refer to tasks by the `id` in JSON output, not by row numbers.
- Use `todo add ... --if-missing` so a retried add can't create a duplicate.
- `todo lists rm` deletes a whole list with its tasks; only run it (with `--yes`)
  when the user has explicitly asked to delete that list.
- `todo rm` deletes permanently without a prompt. Only delete what the user asked
  you to delete; when in doubt, mark it done instead or ask.
- `todo mv` gives the task a new `id` (the old one is `from_id`); use the new one after.
- `todo clear --yes` deletes all completed tasks in a list; only when the user asks.
- Exit 5 (`ambiguous`): a list name matched several lists. Pick one with the user
  or use the list `id`.

## Common requests

| User says | Run |
|---|---|
| What's on my list? | `todo ls --json` |
| What's due today / overdue? | `todo ls -A --due-by today --json` |
| Add "X" for Friday | `todo add "X" --due fri --if-missing --json` |
| Add these to Groceries | `todo add --stdin -l groceries --json` with one JSON line per item |
| I did X | find it with `todo ls -A --search "X" --json`, then `todo done <id> --json` |
| Push X to next week | `todo edit <id> --due +7d --json` |
| Remind me to X at 3pm | `todo add "X" --remind 3pm --if-missing --json` |
| Put bins out every Tuesday | `todo add "Bins out" --repeat tue --json` |
| Break X into steps | `todo step add <id> "step one" "step two" --json` |
| Start a list for the trip | `todo lists add "Trip" --if-missing --json` |
| Move X to my Work list | `todo mv <id> --to Work --json` |
| Note that I called them | `todo note <id> "Called them" --json` |
| Tag X as urgent / what's tagged Home? | `todo edit <id> --tag Urgent --json` / `todo ls -A --tag Home --json` |
| Put this in My Day | My Day isn't available through the API; offer a due date of today instead |

When you report tasks back, use plain titles and friendly dates ("tomorrow",
"Fri 26 Dec"), not IDs.
