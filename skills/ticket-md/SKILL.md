---
name: ticket-md
description: Use the Ticket.md CLI to create, inspect, update, and move project tickets, track dependencies, and record development context for people and coding agents.
---

# Ticket.md CLI

Use this skill when working with tickets in a project that has Ticket.md installed. Ticket.md stores project configuration and Markdown tickets under `.tickets/`. Each project has its own independent ticket sequence.

## Find the CLI and project

Install the latest published GitHub version with Go 1.25 or later:

```sh
go install github.com/njverse/Ticket.md/cmd/ticket@latest
export PATH="$(go env GOPATH)/bin:$PATH"
ticket version
```

Add `$(go env GOPATH)/bin` to your shell's PATH using its usual profile or environment settings.

Run project commands from the project directory so Ticket.md can find the nearest `.tickets/config.yaml`. Use `ticket --project /path/to/project COMMAND` to select a project explicitly.

A project without `.tickets/` has not been initialized. Initialize only when the user asks to set up ticket tracking or the task explicitly requires it. Choose the project's prefix from its configuration or the user's direction.

## Work from a ticket

1. Discover ready work with `ticket next --format json` or inspect the user's requested ticket.
2. Read its full description and acceptance criteria with `ticket show ID --format json`.
3. Check dependencies and discover allowed status changes with `ticket dependency list ID --format json` and `ticket workflow next ID --format json`.
4. Record a concise implementation plan in the `implementation-plan` section when useful.
5. Implement only the requested ticket's scope. Preserve unrelated ticket data.
6. Run the relevant project checks and record actual commands and results in `test-results`.
7. Update acceptance criteria only after verifying each item. Record meaningful decisions in `development-notes`.
8. Use `ticket move ID STATUS` only when that transition is allowed. Discover transitions dynamically. Follow project-specific approval instructions before moving work to a completed status.
9. Add a final summary after the work is complete.

Example section update:

```sh
printf '%s\n' 'Inspect the package, implement the change, and run its tests.' |
  ticket content set TKT-12 implementation-plan --stdin
```

Never claim tests passed unless they were run. Do not store credentials or secrets in tickets.

## Manage tickets

Use the CLI instead of editing ticket frontmatter directly.

```sh
ticket create "Improve configuration errors" --type bug --priority high
ticket list --ready --format json
ticket show 12 --format markdown
ticket update 12 --priority urgent --add-label configuration
ticket move 12 in_progress
ticket dependency add 12 8
ticket dependency list 12 --format json
ticket search "configuration"
ticket validate --format json
```

IDs can be supplied as a number or as a case-insensitive full ID. Structured results return canonical uppercase IDs. Dependencies block work until their tickets reach a completed status. Check the active project's config for its available type, status, priority, and workflow IDs.

Use `ticket config show`, `ticket workflow list`, and `ticket workflow show NAME` to inspect project settings. Do not assume status names or transitions are identical across projects.

## CLI references

- `ticket --help` and `ticket COMMAND --help` show current command options.
- The Ticket.md CLI contract is documented in the repository's `docs/cli.md`.
- Ticket and workflow storage formats are documented in `docs/project-format.md`.
