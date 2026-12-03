---
id: TKT-9
title: Publish editor changes with conflict detection
type: feature
status: review
priority: medium
created_at: "2026-12-03T03:46:56.460073Z"
updated_at: "2026-12-03T03:46:56.529736Z"
---

## Description

Edit a temporary body or configuration copy and validate before publishing.

## Acceptance Criteria

- [x] A ticket body edit and a configuration rename can be published.
- [x] An intervening external edit produces EDIT_CONFLICT and keeps the edited copy.

## Implementation Plan


## Development Notes


## Test Results

Editor subprocess and recovery tests passed on macOS.

## Final Summary

