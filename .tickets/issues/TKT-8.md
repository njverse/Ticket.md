---
id: TKT-8
title: Move tickets through configured workflows
type: feature
status: review
priority: medium
created_at: "2026-12-03T03:46:56.367637Z"
updated_at: "2026-12-03T03:46:56.446036Z"
---

## Description

Provide workflow discovery and validate moves and ticket type changes.

## Acceptance Criteria

- [x] Allowed moves and configured reopening work.
- [x] Invalid transitions produce an exit code and a structured error.
- [x] A status-only metadata update is rejected in favor of the move command.

## Implementation Plan


## Development Notes


## Test Results

Workflow rule and CLI integration tests passed on macOS.

## Final Summary

