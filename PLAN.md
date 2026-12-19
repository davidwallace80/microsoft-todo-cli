# microsoft-todo-cli — plan

A Go CLI (`todo`) for Microsoft To Do, used by humans **and by AI agents**
(e.g. Claude Code) to create, read and update tasks.

## Decisions

| Area        | Choice |
|-------------|--------|
| Language    | Go (official release, 1.27.x) |
| Module      | `microsoft-todo-cli`, binary `todo` |
| CLI         | Cobra |
| API         | Microsoft Graph v1.0 `/me/todo/...` via a small hand-written `net/http` client (no msgraph-sdk-go) |
| Auth        | MSAL Go, device code flow, authority `https://login.microsoftonline.com/consumers` (personal accounts) |
| Scopes      | `Tasks.ReadWrite`, `User.Read`, `offline_access` |
| Token cache | `~/.config/microsoft-todo-cli/token.json`, mode 0600 |
| Config      | `~/.config/microsoft-todo-cli/config.toml` (`client_id`, `default_list`); env overrides `TODO_CLIENT_ID`, `TODO_LIST` |
| Client ID   | Built-in default (`config.DefaultClientID`, the project's own registration); override via config/env/`--client-id` |
| Local cache | `~/.cache/microsoft-todo-cli/state.json`: last `ls` row numbers + task→list index (`TODO_CACHE_DIR` overrides) |

### Azure app registration (one-time, manual)
- Entra admin center → App registrations → New.
- Supported account types: **Personal Microsoft accounts only**.
  (Registering needs some Entra directory; any tenant you own works, the app
  still signs in personal accounts.)
- Authentication → **Allow public client flows: Yes**.
- API permissions (delegated): `Tasks.ReadWrite`, `User.Read`, `offline_access`.
- Copy the Application (client) ID into config. It is not a secret.

## Agent-first design

These are the rules agents depend on; humans get nice defaults on top.

1. **Never interactive.** No prompts or pagers in any command except `login`.
   If the token is missing or expired and can't refresh, fail fast with exit
   code 3 and the message "run `todo login`".
2. **Structured output.** Every command supports `--json` (or `TODO_OUTPUT=json`).
   - stdout holds only data. Logs, warnings and progress go to stderr.
   - Errors in JSON mode: `{"error":{"code":"not_found","message":"..."}}` on stderr.
   - Stable field names (snake_case), ISO-8601 dates, `null` rather than missing keys.
   - Writes echo the resulting object(s), so agents get the ID back from `add`.
3. **Stable references.** JSON always includes the full Graph `id` and `list_id`.
   Commands accept a full task ID or a row number from the last human `ls`.
   (ID prefixes are useless: all IDs in an account share a ~70-char prefix.)
   Row numbers are stateful, so agents should use IDs; `ls --json` never
   renumbers rows, so agent calls can't shift a human's numbering.
   An unknown ID is looked up in `--list`, else its remembered list, else the
   default list and then every other list.
   Lists are matched by ID, exact name, or a unique case-insensitive prefix.
   An ambiguous match is an error (exit 5) listing the candidates; it never guesses.
4. **Exit codes:** 0 ok · 1 error · 2 usage · 3 auth required · 4 not found ·
   5 ambiguous · 6 Graph throttled/unavailable (after retries).
   Error codes: `error`, `usage`, `config_missing`, `config_invalid` (app
   registration rejected), `auth_required`, `not_found`, `ambiguous`, `unavailable`.
5. **Safe retries.** `add --if-missing` returns the existing open task with the
   same title in that list instead of creating a duplicate. `done` on a task
   that's already done succeeds and changes nothing.
6. **Bulk.** `done`/`rm` take many refs; `add --stdin` reads JSON lines
   (`{"title":..,"due":..,"important":..,"note":..,"list":..}`).
7. **Self-describing.** `todo agent-help` prints a short, complete reference
   (commands, flags, JSON shapes, exit codes) in Markdown. Ship a Claude Code
   skill (`skills/microsoft-todo/SKILL.md`) that points at it.
8. **Resilience.** Honour Graph `429`/`503` `Retry-After` with a capped backoff,
   and follow `@odata.nextLink` paging transparently. POST (create) retries only
   on 429, since a 5xx might hide a create that succeeded.
9. **Batches fail early.** `done`/`undo`/`rm` resolve every ref before changing
   anything; `add --stdin` validates every line before creating anything.

## Commands (v1)

```
todo login | logout | whoami
todo lists [--json]
todo ls [list] [-A|--all-lists] [--all|--done] [--important] [--due-by DATE] [--search TEXT] [--limit N] [--json]
todo show <ref> [-l list] [--json]            # includes "steps"
todo api [-X METHOD] [-d JSON|@-] <path>       # raw Graph escape hatch
todo config get|set|unset|path
todo add "title" [-l list] [--due DATE] [--important] [--note TEXT] [--if-missing] [--json]
todo add --stdin [-l list] [--json]
todo edit <ref> [--title ..] [--due DATE|none] [--important=bool] [--note ..] [--json]
todo done <ref>... [--json]
todo undo <ref>... [--json]
todo rm <ref>... [--json]
todo agent-help
todo completion bash|zsh|fish
```

DATE accepts `today`, `tomorrow`, `yesterday`, weekday names (`mon`; the next such
day, today included), `+3d`/`+2w`, and `YYYY-MM-DD`.

To Do stores a due date as local midnight converted to UTC (due 20 Dec in Sydney
comes back as `2026-12-19T13:00:00` UTC), so due dates are converted to the local
zone before taking the date. Completion dates come back as midnight UTC, date only.

Writing a due date sends local midnight *with the local IANA zone name*
(`{"dateTime":"2026-12-20T00:00:00","timeZone":"Australia/Sydney"}`). Graph keeps
only the calendar date in the zone given, so sending the UTC instant shifts the
date. The zone comes from `TZ`, else `/etc/localtime` (Linux/macOS, IANA name) or the
registry's `TimeZoneKeyName` (Windows name, e.g. "AUS Eastern Standard Time"):
Graph accepts both kinds. Go's `time.Local` is unnamed. `time/tzdata` is
embedded so IANA names resolve on Windows without Go installed.

`ls` sorting: open tasks by due date (undated last), important first, then oldest
created; completed tasks after, newest completion first.

### JSON task shape
```json
{
  "id": "AQMk...", "list_id": "AQMk...", "list": "Groceries",
  "title": "Buy milk", "status": "notStarted", "completed": false,
  "important": false, "due": "2026-12-20", "completed_date": null,
  "reminder": null, "recurring": false, "note": null, "categories": [],
  "created": "2026-12-19T09:30:00Z", "modified": "2026-12-19T09:30:00Z"
}
```
`show` adds `"steps": [{"id", "title", "checked"}]`. `add` adds `"existed": bool`
(true when `--if-missing` matched). `done`/`undo` return arrays of tasks; `rm`
returns `[{"id", "list_id", "list", "title", "deleted": true}]`. Lists:
```json
{"id": "...", "name": "Tasks", "kind": "default|flagged_emails|custom",
 "is_default": true, "is_owner": true, "is_shared": false}
```

## Layout

```
cmd/todo/main.go
internal/
  auth/     MSAL device code flow, file token cache, silent refresh
  graph/    HTTP client, retries/paging, types, list & task endpoints
  config/   config file + env
  resolve/  ref → ID resolution (ID or row number), list matching
  state/    last-ls row map, task→list index
  dates/    due date parsing
  output/   table / plain / JSON renderers, error envelope, exit codes
  cli/      Cobra commands
skills/microsoft-todo/SKILL.md
```

## Phases

1. ✅ **Scaffold:** install Go, `git init`, `go mod init`, Cobra, Makefile (`build`, `test`, `lint`, `install`), `.gitignore`.
2. ✅ **Auth:** `login`, `logout`, `whoami`, silent refresh, exit code 3 path.
3. ✅ **Read:** `lists`, `ls`, `show`, output layer (`--json`, error envelope), ref resolution.
4. ✅ **Write:** `add` (incl. `--if-missing`, `--stdin`), `edit`, `done`, `undo`, `rm`.
5. ✅ **Agent polish:** `agent-help`, Claude Code skill, retry/backoff, completion.
6. ✅ **Ship:** CI on Linux/macOS/Windows (`.github/workflows/ci.yml`); tag `v*`
   to release binaries with GoReleaser (`.github/workflows/release.yml`).
7. ✅ **Features:** reminders (`--remind`), recurrence (`--repeat`), steps
   (`todo step ...`, `add --step`), list management (`todo lists add|rename|rm`),
   colour output (`NO_COLOR` respected). Reminders keep their exact time and are
   sent as UTC; recurrence anchors on the due date (Graph sets one if missing);
   completing a recurring task makes Graph create the next occurrence.
8. ✅ **Organise:** `todo mv` (copy + delete with rollback; Graph has no move; new ID,
   rows follow), categories (`--tag`, `--untag`, `--clear-tags`, `ls --tag`),
   `todo note` (append), `todo clear --yes` (delete completed), shell completion of
   list names and row numbers. Start dates dropped: Graph v1.0 ignores
   `startDateTime` (and PATCHing it on a repeating task spawned an extra occurrence).
9. **Later:** delta sync/offline cache, TUI, richer repeats (first Monday, end dates),
   file attachments.

## Testing
- `httptest` fake Graph server: client, paging, 429 retry, error mapping.
- Golden tests for `--json` output, so the JSON shapes stay stable for agents.
- Table-driven tests for date parsing and ref resolution.
