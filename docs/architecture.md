# Architecture

QueryLens is a local-first application with a Go API and a React frontend. The backend owns all execution truth: it parses, validates, plans, and executes queries, and returns the resulting rows together with a graph of what happened. The frontend renders that graph and those metrics; it never invents them.

## Process boundaries

```text
┌─────────────────────────────────────────────┐
│ React application (Vite, :5173)             │
│ explorer · SQL editor · results · plan view │
└────────────────────┬────────────────────────┘
                     │ HTTP / JSON  (:8787)
┌────────────────────▼────────────────────────┐
│ API layer          internal/api             │
│ routing · CORS · errors · limits            │
├─────────────────────────────────────────────┤
│ Query service      internal/query           │
│ parse → validate → plan → execute → trace   │
├─────────────────────────────────────────────┤
│ Recorder           internal/metrics         │
│ IDs · durations · row counts · samples      │
├─────────────────────────────────────────────┤
│ Operators          internal/execution       │
│ scan · filter · project · join · aggregate  │
│ sort · limit                                │
├─────────────────────────────────────────────┤
│ Catalog            internal/catalog         │
│ tables · schemas · typed rows               │
└─────────────────────────────────────────────┘
```

Data flows one way. Each layer depends on the one below it; none of them depend on HTTP request or response types.

## Backend packages

| Package | Responsibility | Phase |
| --- | --- | --- |
| `internal/config` | Environment-driven process configuration | 0 |
| `internal/api` | Routing, middleware, request/response DTOs, error mapping | 0 |
| `internal/catalog` | Tables, schemas, typed rows, registry, joined result schemas | 1, 10 |
| `internal/dataset` | Dataset grouping, CSV parsing, type inference, import limits | 2 |
| `internal/sqlparse` | Lexer, recursive-descent parser, FROM tree and joins, grouping and aggregates, QueryLens AST, syntax errors | 3, 10–11 |
| `internal/validate` | FROM-tree name resolution, column offsets, ambiguity/alias checks, wildcard expansion, aggregation resolution, output naming/types, type checks | 3–4, 10–11 |
| `internal/eval` | Expression type inference, evaluation, three-valued NULL logic | 4 |
| `internal/planner` | Logical plan tree (including joins and aggregation), operator ordering, explain output, operator mapping | 6, 10–11 |
| `internal/execution` | Pull-based operators (scan, join, filter, aggregate, sort, project, limit) and cancellation | 5, 10–11, 13 |
| `internal/metrics` | Per-run operator IDs, durations, per-input row counts, bounded samples, statuses | 7, 10 |
| `internal/query` | Orchestrates the pipeline under query limits and assembles the result with its trace | Implemented (Phase 8) |

Only `internal/api` and `internal/query` know about HTTP. Execution operators know nothing about the browser, the graph DTOs, or JSON.

## Frontend boundaries

```text
frontend/src/
├── app/          shell, providers, routing
├── components/   ui primitives, layout, feedback
├── features/     health · datasets · query · workspace · execution-plan
│                 operator-inspector · query-history · settings
├── lib/          api client, formatting, keyboard
├── styles/       design tokens, globals
└── types/        API DTOs and view models
```

API DTOs (`types/`) are separate from view models. React Flow node objects are constructed in the execution-plan feature from backend graph data; they are not the transport format.

## Data model direction

Values are typed, not stringly. `NULL` is a distinct value, never an empty string or zero. Rows carry schema metadata so a column stays identifiable after a join introduces duplicate names.

Expressions are type-checked before they run, and `NULL` follows SQL three-valued logic rather than ordinary boolean behaviour. The rules are in [ADR 0005](decisions/0005-expression-semantics.md).

The execution model is pull-based iterators, because operator composition and instrumentation are simpler to reason about than a push model. Cancellation is passed through the execution context and checked inside long-running operators. Scan, filter, project, and limit stream; sort materializes its input so it can order it stably, the nested-loop join materializes its right input once so each left row can be matched against it, and aggregation materializes its input so every group is complete before it emits. The join evaluates each pair through a reusable probe row and allocates a result row only on a match. See [ADR 0006](decisions/0006-execution-operators.md), [ADR 0011](decisions/0011-joins.md), [ADR 0012](decisions/0012-aggregation.md), and [ADR 0015](decisions/0015-release-hardening.md).

## Current implementation status

Phases 0–13 are implemented. The API exposes health, dataset import (CSV), dataset and table metadata, paginated row previews, and synchronous query execution. Data lives in memory and is lost on restart. The frontend is a dataset explorer with schema inspection, a bounded row grid, and a query workbench: a CodeMirror SQL editor with schema-aware table and column suggestions, run/cancel controls, session query history, CSV copy/download, a result grid with stale-result handling, and an execution-plan view with an operator graph, an accessible operator list, a split results/plan view, and an operator inspector that shows each input stream of a join.

CSV import is deliberately conservative: it infers only `integer`, `decimal`, `boolean`, and `text`, treats empty fields and configured tokens as NULL, keeps identifier-like numerics (leading zeros) and int64 overflows as text, and reports adjusted headers before commit. The full contract is in [api.md](api.md) and [ADR 0003](decisions/0003-csv-import.md).

SQL text is parsed, validated, type-checked, planned, and executable. `internal/sqlparse` is a hand-written lexer and recursive-descent parser for the subset in [sql-support.md](sql-support.md); `internal/validate` binds tables and columns, expands wildcards, detects unknown, ambiguous, or duplicate-qualifier names, assigns absolute column offsets across a join, resolves grouping and aggregates, and rejects incompatible operand types; `internal/eval` infers output types and evaluates expressions with SQL three-valued NULL logic; `internal/planner` turns a validated query into an inspectable logical plan (`From → Filter → [Aggregate → Filter] → Sort → Project → Limit`, where `From` is a scan or a join tree) and maps it to operators; `internal/execution` runs that operator chain, including the nested-loop inner and left joins and the grouping aggregate; `internal/metrics` wraps the chain per run and records stable IDs, exclusive durations, per-input row counts and samples, bounded output samples, and per-operator statuses; `internal/query` enforces SQL length, timeout, and result-row budgets, classifies failures, and returns the rows with their trace. `POST /api/v1/queries` exposes that run over HTTP. See [ADR 0004](decisions/0004-sql-parser.md), [ADR 0005](decisions/0005-expression-semantics.md), [ADR 0006](decisions/0006-execution-operators.md), [ADR 0007](decisions/0007-logical-planner.md), [ADR 0008](decisions/0008-execution-recorder.md), [ADR 0009](decisions/0009-query-api.md), [ADR 0011](decisions/0011-joins.md), and [ADR 0012](decisions/0012-aggregation.md).

The execution-plan view is a pure renderer of that trace. `frontend/src/features/execution-plan/graph.ts` maps trace nodes to a Dagre top-down layout and reverses the backend's consumer→producer edges so data appears to flow from sources to the result. React Flow 13 draws the custom operator cards; selection is lifted to the query workbench so the graph, the list, and the inspector always agree. No node, edge, row count, duration, or sample is created in the browser. See [ADR 0010](decisions/0010-execution-plan-visualization.md).

Query history is session-only and lives above the table-keyed workbench, so switching tables does not discard it. CSV export writes the current result rows with an explicit NULL convention, and schema completion reconfigures CodeMirror's SQL language when table metadata arrives. See [ADR 0013](decisions/0013-query-history-export-and-completions.md).

Settings centralizes the persisted theme and editor preferences, read-only server-limit defaults, keyboard shortcuts, the API version, and reset-preferences. Theme and editor preferences live in `localStorage` (`querylens.theme`, `querylens.editor`) and never travel to the backend; the limits section is reference information, not a control surface. The shared dialog traps focus, restores it on close, and enters with reduced-motion-aware motion. The execution graph fits itself once, after its pane has a real size and its nodes are initialized, because the plan pane stays mounted while hidden. See [ADR 0014](decisions/0014-settings-and-visual-qa.md) and [visual-qa.md](design/visual-qa.md).

## Reliability and resource control

Every input boundary is bounded server-side. Imports accept UTF-8 CSV bytes only, capped at 5 MiB, 100,000 rows, and 100 columns. Query request bodies are capped at 64 KiB, SQL at 10,000 characters, execution at 5 seconds, results at 1,000 rows, and each operator trace sample at 5 rows. Row pages are capped at 200. The API rejects a write statement before planning; no handler opens a client-supplied path or reads import content from disk. The full contract is in [api.md](api.md#limits).

Imports, dataset metadata, and queries are safe to call concurrently. The dataset store and table catalog are guarded registries; tables are immutable after registration; each query owns its recorder; and run IDs use an atomic sequence. Concurrent import and query tests exercise one HTTP handler, and concurrent store and runner tests cover the lower layers. `go test -race` is the intended race check where a C toolchain is available; the current Windows machine has `CGO_ENABLED=0`, so that limitation is documented rather than hidden.

CSV parsing, SQL parsing, and predicate evaluation have fuzz targets with seed corpora that also run under a normal `go test`. Logging is structured and deliberately excludes request bodies, imported content, result rows, and full datasets. A real-HTTP smoke test walks import → browse → query → trace → rejected write → delete. Measured query performance and its one resulting optimisation are in [performance.md](performance.md); operational failures and their remedies are in [troubleshooting.md](troubleshooting.md). The release decisions are recorded in [ADR 0015](decisions/0015-release-hardening.md).

## Assumptions

1. Single user, local process. No authentication, no multi-tenancy, no network database connectors.
2. In-memory datasets. Data does not survive a restart; that is acceptable until the core workflow is correct.
3. Read-only SQL. No DDL or DML is ever executed.
4. Bounded everything: SQL length, result rows, intermediate samples, imported file size. Limits are configuration, not constants scattered through handlers.
5. The browser is untrusted input. Every request is validated server-side regardless of what the UI would allow.

## Risks

| Risk | Impact | Mitigation |
| --- | --- | --- |
| SQL parser choice locks in a dialect or has a thin AST | Supported-subset work becomes adapter work | The grammar and AST stay in `internal/sqlparse`; the rest of the codebase sees QueryLens types only |
| Scope creep toward "real database" | Core workflow never finishes | Non-goals are explicit; unsupported syntax returns a clear error |
| Instrumentation distorts results or bloats memory | Wrong answers, OOM on wide plans | Sample limits are enforced by the recorder; instrumentation is tested to be result-neutral |
| Nested-loop joins are quadratic on large tables | A joined query can exceed the timeout | The right input is materialized once; the timeout and result-row budget fail loudly rather than truncating (ADR 0011) |
| Three-panel layout becomes cramped on laptops | Product feels unusable below 1280px | Panels collapse; tablet and mobile fall back to drawers and a list view |
| Graph rendering becomes the product's complexity centre | React Flow DOM assumptions, layout bugs, or a heavy bundle slow everything else | Layout stays in pure functions with unit tests; the graph has a list equivalent; the trace contract is unchanged |
| Large plans overwhelm the canvas | Hundreds of operators make the graph unreadable | Minimap above 12 nodes, zoom clamps, fit view, and the operator list as an equivalent view |
| Windows-first development environment | Shell assumptions leak into scripts | npm scripts are the primary entry point; the Makefile is a mirror, not a requirement |
