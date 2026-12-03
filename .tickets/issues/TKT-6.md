---
id: TKT-6
title: Allocate sequential IDs safely
type: feature
status: review
priority: high
created_at: "2026-12-03T03:46:56.180923Z"
updated_at: "2026-12-03T03:46:56.258476Z"
---

## Description

Serialize allocation and persist the sequence before publishing each ticket.

## Acceptance Criteria

- [x] Concurrent CLI processes allocate unique canonical IDs.
- [x] A failed creation spends its allocation without permitting a prefix change.
- [x] An inconsistent sequence blocks creation.

## Implementation Plan


## Development Notes


## Test Results

Subprocess allocation and sequence failure tests passed on macOS.

## Final Summary

