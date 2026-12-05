# Active Project in Files Implementation Plan

> **For agentic workers:** Use the approved design and implement in the current session. Verify each behavior before completion.

**Goal:** Show one active project tree with a compact workspace project switcher and remember the active project per workspace.

**Architecture:** Keep `activeProjectId` as the state source. Add a small preference helper for per-workspace local persistence. Render only the active project in `FilesTab` and list the remaining projects below it.

**Tech Stack:** Svelte 5, TypeScript, Node test runner.

**Spec:** `docs/superpowers/specs/2026-11-23-active-project-files-design.md`

## Tasks

### 1. Persist the active project choice

- [x] Write failing tests for valid saved selection, missing project fallback, and per-workspace separation.
- [x] Implement preference helper and wire `selectProject`, `selectWorkspace`, and project removal to it.
- [x] Run focused tests.

### 2. Render one active tree and a project switcher

- [x] Update `FilesTab` so the tree model receives only the active project.
- [x] Show the active project name and list the other workspace projects in a bottom panel; selecting one calls `selectProject`.
- [x] Keep Open Folder in that panel, and select project roots when clicked.
- [x] Run `svelte-check` and frontend build.

### 3. Review

- [x] Inspect the diff for unrelated changes.
- [x] Run final focused test and frontend checks.
