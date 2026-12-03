---
id: TKT-7
title: List, show, and update tickets
type: feature
status: review
priority: medium
created_at: "2026-12-03T03:46:56.272878Z"
updated_at: "2026-12-03T03:46:56.35289Z"
---

## Description

Expose ticket reads and updates through human and machine output.

## Acceptance Criteria

- [x] Lowercase and numeric IDs resolve to canonical IDs.
- [x] Metadata updates preserve independent edits from concurrent processes.
- [x] JSON list summaries omit the Markdown body; detail results include it.

## Implementation Plan


## Development Notes


## Test Results

ID, output, and concurrent update tests passed on macOS.

## Final Summary

