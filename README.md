# microsoft-todo-cli

`todo` is a command-line client for [Microsoft To Do](https://to-do.office.com),
built for both people and AI agents such as Claude.

```
$ todo ls
1  [ ] Pay rent !        today
2  [ ] Call plumber      Mon 22 Dec
3  [ ] Update LinkedIn

$ todo add "Buy milk" -l groceries --due tomorrow
Added: Buy milk (Groceries, due tomorrow)

$ todo done 1
Done: Pay rent
```

It works with **personal Microsoft accounts** (outlook.com, hotmail, live, and
Microsoft 365 Family/Personal, including custom-domain addresses).

> This is an independent project. It is not affiliated with, endorsed by or
> supported by Microsoft. Microsoft To Do is a trademark of Microsoft.

## Install

Runs on Linux, macOS and Windows.

**Download:** grab the archive for your system from the
[latest release](https://github.com/davidwallace80/microsoft-todo-cli/releases/latest),
unpack it, and put `todo` (`todo.exe` on Windows) somewhere on your `PATH`.
`checksums.txt` has the SHA-256 of each archive.

**With Go** (1.27 or later):

```
go install github.com/davidwallace80/microsoft-todo-cli/cmd/todo@latest
```

This puts `todo` in `~/go/bin` (or `$GOBIN`); make sure that's on your `PATH`.

From a clone:

```
git clone https://github.com/davidwallace80/microsoft-todo-cli
cd microsoft-todo-cli
make install
```

## Sign in

```
todo login
```

This prints a link and a code. Open the link, enter the code and sign in with
your Microsoft account. Microsoft then asks you to let the app read and write
your tasks. The CLI caches a token, refreshes it on its own, and you won't need
to sign in again unless you stop using it for about 90 days or revoke access.

`todo whoami` shows which account you're signed in as. `todo logout` forgets it.

You can revoke access any time at
[account.live.com/consent/Manage](https://account.live.com/consent/Manage).

## Usage

```
todo lists                                  # your lists
todo ls [list]                              # open tasks (default list if none given)
todo ls -A --due-by today                   # due today or overdue, across all lists
todo ls groceries --all                     # include completed tasks
todo ls --search dentist --important        # filter
todo ls -A --tag Home                       # tasks with a category, every list
todo show 2                                 # one task, with its note and steps

todo add "Renew passport" --due +2w --important --note "photos first"
todo add "Call mum" --remind "sun 10am"
todo add "Bins out" --repeat weekly --due tue
todo add "Pack for trip" --step passport --step charger
todo add "Call plumber" --tag Home --tag Urgent
todo edit 2 --due fri --remind "fri 9am"    # "none" clears --due, --remind, --repeat
todo done 2 5                               # several at once
todo undo 5
todo rm 3
todo mv 2 --to Work                         # move to another list
todo note 2 "Left a voicemail"              # add a line to the note
todo edit 2 --tag Waiting --untag Urgent    # change categories
todo clear groceries --yes                  # delete the completed tasks in a list

todo step add 2 "Book flights"              # steps (checklist items)
todo step check 2 1                         # tick step 1; also uncheck, rename, rm

todo lists add "Holiday"
todo lists rename holiday "Holiday 2027"
todo lists rm "holiday 2027" --yes          # deletes the list and its tasks
```

- **Tasks** are referred to by the row number from your last `todo ls`, or by
  their full ID (shown by `todo show` and in `--json` output).
- **Lists** can be given by name, a unique prefix of the name (`groc`), or ID.
- **Dates** can be `today`, `tomorrow`, a weekday (`fri`), `+3d`, `+2w` or `2026-12-25`.
- **Reminders** can be `9am`, `14:30`, `tomorrow 9am`, `fri 2:30pm`, `+2h` or `2026-12-25 09:00`.
- **Repeats** can be `daily`, `weekdays`, `weekly`, `fortnightly`, `monthly`, `yearly`,
  `every 3 days`, or days like `mon,thu`. Completing a repeating task makes the next one.

- **Tags** are To Do's categories (the same ones Outlook uses).
- **Moving** a task copies it (with its steps, note, dates, repeat and tags) to the
  new list and deletes the original, because Microsoft's API has no move. The task
  gets a new ID. Tasks with file attachments are refused unless you pass `--force`.

Output is coloured on a terminal; set `NO_COLOR=1` to turn that off.

### Tab completion

`todo completion zsh|bash|fish|powershell` prints a completion script. It completes
commands, flags, list names (`-l`, `--to`) and row numbers from your last `todo ls`,
showing each task's title. For zsh, add this to `~/.zshrc`:

```
source <(todo completion zsh)
```

### Not available

Microsoft's API doesn't offer **My Day**, **start dates**, assigning tasks to people,
or list groups, so `todo` can't either. `todo ls --due-by today` is the nearest thing
to My Day.

Set a default list with `todo config set default_list Groceries`.
`todo config get` shows all settings.

## For AI agents

Every command takes `--json`, never prompts, and fails with stable error codes
and exit codes. Run `todo agent-help` for a complete Markdown reference written
for agents. It is also the best thing to point an agent at.

Some things that make it safe to automate:

- `--json` output has stable field names. Errors are a single JSON line on stderr.
- Exit codes: 0 ok, 1 error, 2 usage, 3 not signed in, 4 not found, 5 ambiguous,
  6 Microsoft Graph unavailable.
- `todo add --if-missing` won't create a duplicate when an add is retried.
- Batches (`done 1 2 3`, `add --stdin`) are checked in full before anything changes.
- Agent calls (`ls --json`) never renumber the row numbers a person is using.

### Claude Code

`todo` has a [Claude Code skill](skills/microsoft-todo/SKILL.md) built in.
To install it for every project:

```
todo skill install              # ~/.claude/skills/microsoft-todo/SKILL.md
todo skill install --project    # or just this project: ./.claude/skills/
```

Run it again after upgrading `todo` to update the skill. It never overwrites a
SKILL.md you've written yourself unless you pass `--force`.
`todo skill uninstall` removes it, and `todo skill show` prints it.

Then ask Claude things like "what's due this week?" or "add the action items
from this meeting to my Work list".

## Using your own app registration

`todo` signs in through this project's Azure app registration by default.
Its client ID is in the source code; client IDs are public identifiers, not
secrets. If you'd rather use your own registration:

1. You need an Entra directory. A personal Microsoft account can get one by
   signing up for a free Azure account; app registrations themselves are free.
2. In the [Entra admin center](https://entra.microsoft.com), go to
   **App registrations → New registration**:
   - Supported account types: **Personal Microsoft accounts only**
   - Redirect URI: leave empty
3. **Authentication**: set **Allow public client flows** to **Yes**.
4. **API permissions**: add Microsoft Graph delegated permissions
   `Tasks.ReadWrite` and `User.Read`.
5. Copy the **Application (client) ID** and run
   `todo login --client-id <id>` (or set `TODO_CLIENT_ID`).

## Files

| File | Contents |
|---|---|
| `config.toml` | settings |
| `token.json` | sign-in token (mode 0600). **Keep private.** |
| `state.json` | row numbers from the last `ls`; safe to delete |

`config.toml` and `token.json` live in the config folder, `state.json` in the cache folder:

| | Config folder | Cache folder |
|---|---|---|
| Linux | `~/.config/microsoft-todo-cli` | `~/.cache/microsoft-todo-cli` |
| macOS | `~/Library/Application Support/microsoft-todo-cli` | `~/Library/Caches/microsoft-todo-cli` |
| Windows | `%AppData%\microsoft-todo-cli` | `%LocalAppData%\microsoft-todo-cli` |

`todo config path` prints the config file's location.

Due dates are set in your computer's time zone, read from `TZ` if set, otherwise
from the system (`/etc/localtime` on Linux and macOS, the registry on Windows).

Environment overrides: `TODO_CLIENT_ID`, `TODO_LIST`, `TODO_OUTPUT=json`,
`TODO_CONFIG_DIR`, `TODO_CACHE_DIR`.

## Development

```
make build    # bin/todo
make test
make lint
```

Tests run against an in-memory fake of the Graph API; no account is needed.
CI runs them on Linux, macOS and Windows for every push and pull request.

To release, push a version tag: `git tag v0.2.0 && git push origin v0.2.0`.
GitHub Actions then runs [GoReleaser](https://goreleaser.com) to build the
binaries and publish a GitHub release.
`todo api <path>` makes raw Graph requests, which is handy when exploring the API.
See [PLAN.md](PLAN.md) for the design.

## Licence

[MIT](LICENSE)
