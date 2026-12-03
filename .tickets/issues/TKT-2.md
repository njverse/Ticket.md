---
id: TKT-2
title: Verify native filesystem semantics on every target
type: feature
status: todo
priority: urgent
created_at: "2026-12-03T03:46:55.824713Z"
updated_at: "2026-12-03T03:46:55.881605Z"
---

## Description

Run the native filesystem tests on macOS, Linux, and Windows NTFS.

## Acceptance Criteria

- [x] macOS tests cover contention, process exit, no-clobber publication, and serialized updates.
- [ ] Linux native filesystem and CLI tests pass.
- [ ] Windows NTFS native filesystem and CLI tests pass.

## Implementation Plan


## Development Notes


## Test Results

Native macOS tests passed. Linux and Windows cross-builds succeeded. Native execution on those platforms remains pending.

## Final Summary

