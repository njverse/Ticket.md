# Working on Ticket.md

Run `make test` and `make lint` before reporting a change complete. Use temporary directories for integration tests. Keep generated plans, research notes, and summaries out of commits. If a commit is authorized, stage explicit paths, inspect the staged diff, and use a Conventional Commit without a co-author trailer.

## Ticket management

- Use the ticket CLI for ticket operations. Prefer JSON for structured data.
- Use `ticket next --format json` to discover ready work. Read the full ticket before implementing it. Skip blocked work and leave unrelated tickets alone.
- Use `ticket workflow next ID --format json` to discover valid transitions before moving a ticket. Follow the configured workflow and obtain any developer approval required before completion.
- Record the implementation plan, important decisions, actual test commands and results, and a final summary with `ticket content`. Update acceptance criteria only after verifying them.
- Keep credentials and secrets out of tickets. Preserve enough context for the next developer or agent to resume the work.
