---
id: TKT-5
title: Read and write Markdown tickets
type: feature
status: review
priority: high
created_at: "2026-12-03T03:46:56.093587Z"
updated_at: "2026-12-03T03:46:56.16877Z"
---

## Description

Persist canonical metadata and preserve Markdown and extension fields on updates.

## Acceptance Criteria

- [x] A CRLF ticket round-trips with untouched body and unknown YAML fields.
- [x] Duplicate ticket IDs and filename mismatches invalidate the project.

## Implementation Plan


## Development Notes


## Test Results

Ticket and validation tests passed on macOS.

## Final Summary

