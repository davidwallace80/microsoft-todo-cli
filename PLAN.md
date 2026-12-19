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
   Commands accept a full ID, a unique ID prefix, or a row number from the last
   `ls` (meant for humans; stateful, so agents should use IDs).
   Lists are matched by ID, exact name, or a unique case-insensitive prefix.
   An ambiguous match is an error (exit 5) listing the candidates; it never guesses.
4. **Exit codes:** 0 ok · 1 error · 2 usage · 3 auth required · 4 not found ·
   5 ambiguous · 6 Graph throttled/unavailable (after retries).
5. **Safe retries.** `add --if-missing` returns the existing open task with the
   same title in that list instead of creating a duplicate. `done` on a task
   that's already done succeeds and changes nothing.
6. **Bulk.** `done`/`rm` take many refs; `add --stdin` reads JSON lines
   (`{"title":..,"due":..,"important":..,"note":..,"list":..}`).
7. **Self-describing.** `todo agent-help` prints a short, complete reference
   (commands, flags, JSON shapes, exit codes) in Markdown. Ship a Claude Code
   skill (`skills/microsoft-todo/SKILL.md`) that points at it.
8. **Resilience.** Honour Graph `429`/`503` `Retry-After` with a capped backoff,
   and follow `@odata.nextLink` paging transparently.

## Commands (v1)

```
todo login | logout | whoami
todo lists [--json]
todo ls [list] [--all|--done] [--important] [--due-before DATE] [--search TEXT] [--limit N] [--json]
todo show <ref> [--json]
todo add "title" [-l list] [--due DATE] [--important] [--note TEXT] [--if-missing] [--json]
todo add --stdin [-l list] [--json]
todo edit <ref> [--title ..] [--due DATE|none] [--important=bool] [--note ..] [--json]
todo done <ref>... [--json]
todo undo <ref>... [--json]
todo rm <ref>... [--json]
todo agent-help
todo completion bash|zsh|fish
```

DATE accepts `today`, `tomorrow`, weekday names (`mon`), `+3d`/`+2w`, and `YYYY-MM-DD`.
Dates are interpreted in the local timezone and sent as Graph `dateTimeTimeZone`.

### JSON task shape
```json
{
  "id": "AQMk...", "list_id": "AQMk...", "list": "Groceries",
  "title": "Buy milk", "status": "notStarted", "completed": false,
  "important": false, "due": "2026-12-20", "note": null,
  "created": "2026-12-19T09:30:00Z", "modified": "2026-12-19T09:30:00Z",
  "completed_at": null
}
```

## Layout

```
cmd/todo/main.go
internal/
  auth/     MSAL device code flow, file token cache, silent refresh
  graph/    HTTP client, retries/paging, types, list & task endpoints
  config/   config file + env
  resolve/  ref → ID resolution (ID, prefix, row number), list matching
  cache/    last-ls row map, list name cache
  dates/    due date parsing
  output/   table / plain / JSON renderers, error envelope, exit codes
  cli/      Cobra commands
skills/microsoft-todo/SKILL.md
```

## Phases

1. **Scaffold:** install Go, `git init`, `go mod init`, Cobra, Makefile (`build`, `test`, `lint`, `install`), `.gitignore`.
2. **Auth:** `login`, `logout`, `whoami`, silent refresh, exit code 3 path.
3. **Read:** `lists`, `ls`, `show`, output layer (`--json`, error envelope), ref resolution.
4. **Write:** `add` (incl. `--if-missing`, `--stdin`), `edit`, `done`, `undo`, `rm`.
5. **Agent polish:** `agent-help`, Claude Code skill, retry/backoff, completion.
6. **Later:** steps (checklist items), recurrence, reminders, delta sync/offline cache, TUI.

## Testing
- `httptest` fake Graph server: client, paging, 429 retry, error mapping.
- Golden tests for `--json` output, so the JSON shapes stay stable for agents.
- Table-driven tests for date parsing and ref resolution.
