# Architecture and reliability

`internal/cli` wraps Cobra and formats results. `internal/project` coordinates operations. `internal/config` validates definitions and evaluates workflow graphs, while `internal/ticket` handles identifiers and Markdown. `internal/store` confines filesystem operations to the project's storage and implements locking and publication. The CLI uses direct scans and maintains no search index.

## Storage contract

The persistent `.lock` file is the coordination point for CLI processes sharing the same physical project storage. macOS and Linux use `flock`. Windows uses `LockFileEx`. Readers acquire shared locks. Writers keep an exclusive lock through fresh reads, validation, and publication. The lock file is ignored by Git and stays in place. Holders release locks on close or process termination. The CLI waits up to five seconds.

New tickets are assembled, synced, and published by linking a complete temp file into place without overwriting any destination. Existing files are replaced through a same-directory rooted rename. Syncing the containing directory is attempted on Unix. Windows uses the native rooted operation through Go, and Windows NTFS must pass the native test suite before release. Unsupported filesystem operations produce errors. Use local filesystems with hard-link and rename support.

The sequence starts at `0`. The first allocation records the prefix and number in the form `TKT 1`. The lock covers checking the current number against the ticket inventory, reserving the next number, and publishing the file. A failed ticket publication leaves a gap. A missing, malformed, or stale sequence is a validation error. Never reset it to recover an interrupted create.

Completed initialization publishes the config last. A partial initialization requires inspection. Temp files left inside managed storage are reported as warnings. Safe managed paths are rooted under `.tickets/`; the CLI rejects links, reparse points, and special files encountered at managed paths. New files are created with owner-only access where mode permissions apply.

The guarantees cover cooperating CLI processes on the same local storage. Direct file edits can race with them. Editor commands compare the source bytes after editing a temporary copy and keep that copy on conflict. Filesystem and hardware behavior determine power-loss durability. Restored data and independent branches, clones, or worktrees can allocate conflicting IDs. Validation can only detect conflicting data still present. Include the sequence in a change that adds tickets when tracking them in Git.

## Development and verification

Use `make build`, `make test`, `make lint`, `make fmt`, and `make clean`. Native tests exercise workflow and format handling, subprocess ticket allocation and concurrent updates, locks, no-overwrite publication, editor conflicts, and JSON contracts. Run `go test -race ./...` where supported. Use Go fuzzing for YAML configuration, ticket parsing, and IDs. Linux and Windows cross-builds catch source compatibility issues. Run the test suite natively on all target systems to verify their filesystem semantics.

Binary packaging and Homebrew distribution come after native platform verification. Personal projects outside repositories, transition guards, migrations, and indexing can be evaluated as usage warrants.
