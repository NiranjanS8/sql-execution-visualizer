# Roadmap

Two plans run in parallel. The engineering plan builds the engine; the design plan builds the interface. A phase is complete only when its acceptance criteria pass and the documentation is updated.

## Current position

**Phase 0 — complete. UI Phases A, C–H — complete. UI Phase B is partial (shell and tokens; resizable panels deferred). Phases 1–13 — complete.** The release-hardening work is recorded in [ADR 0015](decisions/0015-release-hardening.md), with measured results in [performance.md](performance.md) and operational guidance in [troubleshooting.md](troubleshooting.md).

## Engineering phases

| Phase | Scope | Status |
| --- | --- | --- |
| 0 | Repository foundation, health endpoint, frontend shell | ✅ Complete |
| 1 | Typed values, rows, schemas, in-memory catalog, sample datasets | ✅ Complete |
| 2 | CSV import, dataset browser API and UI | ✅ Complete |
| 3 | SQL parser adapter and supported-syntax validation | ✅ Complete |
| 4 | Expression evaluation with three-valued NULL logic | ✅ Complete |
| 5 | Execution operators: scan, filter, project, limit, sort | ✅ Complete |
| 6 | Logical planner and end-to-end single-table queries | ✅ Complete |
| 7 | Execution recorder and plan metadata | ✅ Complete |
| 8 | Query API and result presentation | ✅ Complete |
| 9 | Interactive execution-plan visualization | ✅ Complete |
| 10 | Joins and multi-table queries | ✅ Complete |
| 11 | Aggregation and grouping | ✅ Complete |
| 12 | SQL editor and product polish | ✅ Complete |
| 13 | Reliability, security, performance, release | ✅ Complete |

## UI phases

| Phase | Scope | Status |
| --- | --- | --- |
| A | Design discovery: direction, tokens, wireframes, component inventory | ✅ Complete |
| B | Application shell and design system | Partial — shell and tokens exist, panels do not |
| C | Dataset explorer | ✅ Complete |
| D | SQL editor | ✅ Complete |
| E | Results grid | ✅ Complete |
| F | Execution graph and operator inspector | ✅ Complete |
| G | History, settings, polish | ✅ Complete |
| H | Visual QA and release readiness | ✅ Complete |

## Sequencing notes

- UI Phase A must precede component work, which is why it landed with Phase 0.
- UI Phase B's resizable panels are deferred until there are at least two panels worth resizing (UI Phase C/D). Building a three-pane splitter with placeholder content would produce dead controls.
- Phase 3 (parser) and UI Phase D (editor) met at the query API in Phase 8, where the editor became the first real client of `POST /queries`.
- UI Phase G replaced the planned “reset workspace layout” with “reset preferences” because no resizable, persisted layout exists yet. The settings dialog, editor preferences, focus management, and responsive fixes are recorded in [ADR 0014](decisions/0014-settings-and-visual-qa.md).
- UI Phase H evidence is in [visual-qa.md](design/visual-qa.md). It covers desktop, laptop, tablet, mobile, a 200% zoom proxy, keyboard navigation, reduced motion, empty datasets, long identifiers, and 1,000-row results. Real screen-reader, touch-device, and Firefox/Safari checks remain open.

## Phase 13 acceptance

- Resource limits are enforced server-side and tested: import bytes, rows, and columns; request body; SQL length; result rows; samples; pagination; timeout.
- Concurrent imports and queries are covered by tests, as are concurrent dataset-store operations and concurrent query runs. `go test -race` remains the intended stronger check where cgo is available; it could not run on the current Windows machine.
- CSV parsing, SQL parsing, and predicate evaluation have seed-backed fuzz targets.
- Representative queries and a 100,000-row scan are benchmarked, and the measured join hotspot was fixed. No other optimisation was made without evidence.
- A real-HTTP smoke test covers import → browse → query → trace → rejected write → delete; browser visual QA remains manual.
- Supported SQL, limitations, architecture, performance, troubleshooting, and reproducible build/run commands are documented.
- Backend and frontend suites, lint, formatting, and builds pass.
- Known limitations are stated: no CI, no persistence, no authentication, binary64 decimals, dates as text, no committed browser end-to-end suite.
