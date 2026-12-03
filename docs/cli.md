# CLI reference

All project commands accept `--project DIR`. It selects an exact existing directory. Otherwise, discovery walks up from the current directory. An incomplete or unsafe `.tickets/` stops discovery. `init` always targets the selected directory or the current directory.

## Commands

| Command | Behavior |
| --- | --- |
| `init [--name NAME] [--prefix PREFIX]` | Initialize local storage. Defaults to the directory name and `TKT`. |
| `validate` | Check configuration, ticket files, dependencies, and sequence state. |
| `version` | Print the executable build version. |
| `create TITLE [--type ID] [--priority ID] [--label LABEL]… [--description-stdin]` | Create a ticket in its type's configured initial status. |
| `show ID` | Show a ticket with its Markdown body. |
| `edit ID` | Open a temporary copy of the body. The CLI validates and publishes the edit. |
| `update ID [--title TITLE] [--type ID] [--status ID] [--priority ID] [--add-label LABEL]… [--remove-label LABEL]…` | Apply metadata changes together. Use `--status` only when changing type. |
| `move ID STATUS` | Apply a configured transition. |
| `list [FILTERS]` | List by numeric ticket sequence. |
| `search QUERY [FILTERS]` | Case-insensitive substring search across titles, labels, and body text. |
| `next` | Find the highest-ranked ready ticket. |
| `content set ID SECTION --stdin` | Replace one section. Use `--clear` to empty it explicitly. |
| `content append ID SECTION --stdin` | Append multiline text to one section. |
| `dependency add ID DEPENDENCY`, `dependency remove ID DEPENDENCY`, `dependency list ID` | Manage direct dependencies and see which have resolved. |
| `config show [types\|statuses\|priorities]`, `config edit`, `config validate` | Inspect or update the YAML configuration and check ticket compatibility. |
| `workflow list`, `workflow show WORKFLOW`, `workflow next ID` | Inspect graphs and discover valid transitions. |
| `agent instructions` | Print an instructions block for merging into `AGENTS.md`. |
| `completion SHELL` | Generate completion for Bash, Zsh, Fish, or PowerShell. |

List and search support `--type`, `--status`, `--category`, `--priority`, `--label`, `--ready`, and `--blocked`. Filters combine with AND. `--ready` and `--blocked` are mutually exclusive. Section names are `description`, `acceptance-criteria`, `implementation-plan`, `development-notes`, `test-results`, and `final-summary`.

Both edit commands accept `--editor PATH` and repeated `--editor-arg ARG` flags. The executable defaults to `VISUAL`, then `EDITOR`, then `vi` on Unix or `notepad.exe` on Windows. The command passes these arguments directly and appends the temporary file path. For an editor that opens a background window, pass its wait flag to keep the editor process alive until you save and close the file. On an edit conflict or rejected revision, the error gives the path to the temporary copy.

## Output

Use `--format json` for scripts or coding agents. Public results are emitted on stdout as one JSON value. Diagnostics go to stderr. `--format markdown` prints the ticket file for detail results and Markdown tables for lists. Help, completion, and agent instructions use their native formats.

| Operation | JSON result |
| --- | --- |
| `init` | `project_path`, `name`, `prefix` |
| `version` | `version` |
| Ticket detail and mutations | `id`, `title`, `type`, `status`, `priority`, `labels`, `depends_on`, `created_at`, `updated_at`, `workflow`, `category`, `blocked`, `ready`, `body` |
| `list` and `search` | Array of ticket details without `body`. An empty result is `[]`. |
| `next` | One ticket detail or `null` |
| `workflow next` | `ticket_id`, `workflow`, `current_status`, `allowed_transitions` |
| `workflow show` and `workflow list` | Graph object, or array of graph objects, with `id`, `initial`, and `transitions` |
| `dependency list` | `ticket_id` and `dependencies`. An edge contains `id`, `status`, `category`, and `resolved`. |
| `config show` and `config edit` | Configuration object. A requested definition group is an array. |
| Validation | `valid`, `errors`, `warnings`. Diagnostics contain `code`, `message`, and an applicable `path` or `ticket_id`. |

Operational errors emit `{"error":{"code":"…","message":"…","details":{}}}` on stderr. Branch on `code`, since messages can change. An invalid transition includes the current and requested statuses, workflow, and allowed transitions. Completed JSON validation checks emit the report on stdout even when they exit with status 4.

| Exit | Meaning |
| --- | --- |
| 0 | Success, including empty results or warning-only validation |
| 1 | I/O or editor error |
| 2 | Invalid command, argument, or ticket ID |
| 3 | Project or ticket missing |
| 4 | Invalid stored data or rejected operation |
| 5 | Project busy or edit/content conflict |
