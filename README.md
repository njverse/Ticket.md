# Ticket.md

`ticket` is a local-first command-line tool for managing development work and handing it off between developers and coding agents. Each project stores its tickets as Markdown under `.tickets/`. The executable works offline after it has been built.

## Install

Build with Go 1.25 or later from the project directory.

```sh
make build
```

The executable is `./bin/ticket`. Add the `bin` directory to your PATH, or invoke it by its full path. On Windows, run `go build -o ./bin/ticket.exe ./cmd/ticket` and add that directory to PATH. The examples below assume `ticket` is on PATH.

In Fish, install the executable into Go's binary directory and add it to PATH:

```fish
go install ./cmd/ticket
fish_add_path (go env GOPATH)/bin
ticket version
```

Local builds report `dev`. For a named release build, run `make build VERSION=v1.2.3` with the release's actual version. A versioned Go module installation also reports its module version. Use `ticket version --format json` for scripts.

## Start a project

In an existing development project, initialize ticket storage once.

```sh
cd /path/to/my-project
ticket init --name "My project" --prefix WEB
```

This creates `.tickets/config.yaml`, a sequence file, and an `issues` directory. You can track this directory in Git or exclude it. Each ticket is a separate Markdown file.

Commands find the nearest project from the current directory or its parents. To select a project explicitly, use `ticket --project /path/to/my-project list`. The project in this workspace already has ticket storage initialized.

## Create and find tickets

```sh
ticket create "Implement configuration loading" --type feature --priority high --label backend
ticket create "Fix an error message" --type bug
ticket list
ticket list --type feature --status todo
ticket search "configuration"
ticket show WEB-1
ticket update 1 --priority urgent --add-label config
```

Ticket IDs are allocated in sequence for each project. `WEB-1`, `web-1`, and `1` refer to the same ticket in the example project. `ticket list --ready` and `ticket list --blocked` filter by derived readiness and dependency state.

## Record work and move a ticket

Inspect the available transitions before moving a ticket. A newly created feature starts in `backlog` with the starter configuration.

```sh
ticket workflow next 1
ticket move 1 todo
ticket workflow next 1 --format json
ticket move 1 in_progress
```

Write a plan or test results from stdin. Use `append` to add to an existing section and `set` to replace its contents.

```sh
printf '%s\n' 'Read the config and validate each workflow.' |
  ticket content set 1 implementation-plan --stdin
printf '%s\n' 'go test ./... passed.' |
  ticket content append 1 test-results --stdin
ticket edit 1
ticket move 1 review
```

`ticket edit` opens a temporary copy of the Markdown body using `VISUAL`, `EDITOR`, or the platform default editor. Save and close the editor to apply the change. Available sections are `description`, `acceptance-criteria`, `implementation-plan`, `development-notes`, `test-results`, and `final-summary`.

## Dependencies and ready work

```sh
ticket dependency add 1 2
ticket dependency list 1
ticket list --blocked
ticket next --format json
ticket dependency remove 1 2
```

A dependency is resolved when its status category is `completed`. A ready ticket is pending, has no unresolved dependencies, and has an allowed transition to an active status. `ticket next` returns the highest-ranked ready ticket, or JSON `null` when there is none.

## Configure and validate

```sh
ticket config show
ticket config edit
ticket config validate
ticket workflow list
ticket workflow show development
ticket validate
```

Edit the configuration to define project-specific types, priorities, statuses, and workflows. Validation reports invalid configuration, ticket data, dependencies, and sequence state.

Use `--format json` for scripts and AI agents, or `--format markdown` for Markdown output. Run `ticket agent instructions` to print instructions that can be merged into an existing `AGENTS.md`. Run `ticket --help` or `ticket COMMAND --help` for command options.

## Project references

- [CLI commands and output contracts](docs/cli.md)
- [Configuration, workflows, and ticket files](docs/project-format.md)
- [Architecture, storage guarantees, and testing](docs/architecture.md)

The MVP targets macOS, Linux, and Windows NTFS. The GitHub and distribution setup is separate from building and using the local tool.
