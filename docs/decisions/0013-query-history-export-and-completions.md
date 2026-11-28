# 0013 — Session history, CSV export, and schema-aware completion

**Status:** Accepted
**Date:** 2026-11-28
**Phase:** 12

## Context

Through Phase 11 the query workbench could run SQL, show results, and inspect the execution plan. It already had a CodeMirror editor with syntax highlighting and `Mod-Enter`, generated examples, and clear failure states. Phase 12 asks for product polish: session query history, result export, schema-aware suggestions, clearer empty/error states, keyboard shortcuts, and a way to use the results and plan views together.

The backend already exposes everything these features need. Table metadata carries column names and types, and a query result carries the columns and rows that were actually returned. No new endpoint or execution behavior is required.

## Decision

### Query history is session-only and lifted above the workbench

`useQueryHistory` keeps a bounded list of the latest 50 terminal runs. Each entry records the dataset, table, SQL, status, row count, duration, error code and message, and a timestamp. Re-running the same SQL against the same table moves the existing entry to the front instead of duplicating it.

The history lives in `Workspace`, not in `QueryWorkbench`. The workbench is keyed by dataset and table, so it remounts when the selection changes; lifting the history one level keeps it available across table switches. Nothing is persisted to storage or sent to the backend. The history dialog can load an entry into the editor or rerun it immediately.

### CSV export has an explicit NULL convention

`resultToCsv` writes an RFC 4180-style document with a header row, CRLF line endings, and standard quoting for commas, quotes, CRLF, and leading or trailing whitespace.

`NULL` is written as an empty unquoted field. The empty string is written as `""`. That keeps the two values distinguishable in the exported text, which matters because QueryLens deliberately treats `NULL` and `''` as different values. Booleans are written as `true` and `false`; numeric cells keep their API string form so int64 values are not rounded.

The workbench exposes two actions: copy the CSV to the clipboard and download it as `querylens-<table>.csv`. Both operate on the current result rows only, never on intermediate operator samples.

### Schema completion reconfigures the editor language

The editor uses CodeMirror's SQL language support with a `SQLConfig.schema` built from the selected table's column names and `defaultTable` set to that table. This gives table and column completions without a second parser or a custom completion source.

Table metadata arrives after the editor mounts. A `Compartment` holds the SQL language extension, and a second effect reconfigures it when the table name or columns change. The editor instance, cursor, and undo history therefore survive the metadata fetch.

### Results and plan share a split view

The output area gains a third view, `Split`, beside `Results` and `Execution plan`. On wide screens it shows the two panes side by side; on narrow screens it stacks them. Both panes stay mounted in every view, so switching tabs or entering split mode does not discard result state or the React Flow layout.

### Errors get a short, stable hint

`QueryResults` maps stable error codes to one-line hints, such as `invalid_grouping` → "Every selected column must be grouped or aggregated." The backend message and source position remain the primary explanation; the hint only points at the usual fix.

### SQL formatting stays out of scope

A formatter that rewrites SQL would need its own grammar, comment handling, and round-trip tests. The editor already provides highlighting and indentation, so Phase 12 does not add a format command.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| Persist history in `localStorage` | The roadmap asks for session history; persistence needs retention and privacy decisions |
| Keep history inside `QueryWorkbench` | The workbench remounts per table, so history would disappear on every selection change |
| Export NULL as the text `NULL` | Collides with a real text value; an empty field plus quoted empty string is unambiguous in the CSV text |
| Export NULL as an empty field without quoting empty strings | Makes `NULL` and `''` indistinguishable to the reader |
| Build a custom completion source | CodeMirror's SQL support already understands table and column names |
| Recreate the editor when metadata loads | Loses cursor position and undo history for a network fetch |
| Show results and plan in one scrolling page | Both panes need their own scrolling and bounded samples; a split view keeps each independent |
| Add a SQL formatter | A correct formatter is a separate parser-sized feature, not polish |

## Consequences

- History is lost on refresh and is not shared between browser tabs. That is the intended session-only scope.
- History entries store the SQL text, not result rows or traces, so the dialog stays small.
- CSV export is bounded by the 1,000-row result cap and cannot export intermediate operator samples.
- The clipboard action depends on `navigator.clipboard`; when it is unavailable the button reports "Copy failed" and the download action still works.
- Schema completion covers the selected table's columns. It does not know aliases, joins, or the output names of expressions.
- The split view is a presentation change only; the backend trace and result rows are unchanged.
- Coverage lives in `csv.test.ts`, `useQueryHistory.test.ts`, `sqlSchema.test.ts`, `QueryHistoryDialog.test.tsx`, `QueryResults.test.tsx`, and the App integration test.
