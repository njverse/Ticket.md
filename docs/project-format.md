# Project format

The project layout is `.tickets/config.yaml`, `.tickets/sequence`, and `.tickets/issues/PROJECT-N.md`. See the [starter configuration](../internal/config/default.yaml) for an editable schema-version 1 example.

## Configuration

- `project` provides a name and 2–8 ASCII-letter prefix. Input prefixes normalize to uppercase.
- `defaults` selects a defined type and priority.
- `types` defines stable IDs, display names, and workflow references. `priorities` defines stable IDs, display names, and unique positive ranks.
- `statuses` defines stable IDs, display names, and one of `pending`, `active`, `completed`, or `cancelled`.
- `workflows` maps IDs to an `initial` status and a `transitions` mapping. Members are the initial status and all transition sources and targets. All members must be reachable. A terminal status can be a target only or declare an empty outgoing list.

Definition IDs use lowercase ASCII letters, digits, and underscores. IDs start with a letter. Change names freely. Plan identifier changes as deliberate migrations and run `ticket validate` afterwards. `config edit` validates the new configuration against current tickets and rejects remapping a type's workflow while the type is in use.

Changing a ticket's type retains its ID. It can retain its current status when the destination workflow includes it. Supply a destination status otherwise. Changes within a single workflow still follow its transition graph. Use `workflow next ID` to discover the outgoing edges in their configured order.

## Tickets

```markdown
---
id: TKT-42
title: Implement the configuration loader
type: feature
status: todo
priority: high
labels: [configuration]
depends_on: [TKT-12]
created_at: 2026-12-03T02:00:00Z
updated_at: 2026-12-03T02:00:00Z
---

## Description

Read and validate the project's configuration.

## Acceptance Criteria

- [ ] Nested commands discover the nearest project.
```

IDs, titles, types, statuses, priorities, and timestamps are required. Labels and dependency lists are optional. Timestamps are UTC RFC 3339 ending in `Z`. IDs are immutable. Filenames and stored IDs are canonical and case-sensitive. The CLI accepts the number alone or a case-insensitive full ID.

The body can contain any UTF-8 Markdown. New tickets include Description, Acceptance Criteria, Implementation Plan, Development Notes, Test Results, and Final Summary. Metadata updates preserve the body. The CLI preserves unknown YAML fields as values, with possible formatting changes. Keep single YAML documents with scalar mapping keys and avoid YAML aliases and merges. A section command finds the named level-two heading outside fenced code blocks and reports ambiguous duplicate headings.

A dependency resolves when its ticket's category is `completed`. A ticket is blocked when any direct dependency remains unresolved. Ready tickets are pending, have no unresolved dependencies, and can transition directly to an active status. `next` sorts ready candidates by priority rank descending, creation time ascending, and numeric sequence ascending. Reopening a dependency changes the result the next time the project is read.

Each managed file and stdin payload is limited to 8 MiB. Titles and labels are single-line text. Labels are exact strings for filtering and case-insensitive substrings for search.
