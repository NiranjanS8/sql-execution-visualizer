# QueryLens

A local-first, visual SQL execution engine for learning, debugging, and understanding how SQL queries transform data.

Load a dataset, write a query, run it, and see two things at once: the rows that came back, and a graph of the operators that produced them — each with its real row counts, duration, and configuration.

> **Status: Phase 13 and UI Phases G–H — release hardening, settings, polish, and visual QA.** The backend imports CSV files into in-memory datasets, parses and type-checks the supported SQL subset, plans queries over one or more tables into an inspectable operator tree, runs them through pull-based scan, join, filter, aggregate, sort, project, and limit operators, records per-run operator IDs, durations, per-input row counts, statuses, and bounded samples, and returns the rows and trace from `POST /api/v1/queries` under SQL length, timeout, and result-row limits. Inner and left outer joins resolve qualified and unqualified names across sources, reject ambiguous references and duplicate qualifiers, preserve duplicate column names in the joined result, and extend unmatched left rows with `NULL`. `GROUP BY`, `HAVING`, and `COUNT`, `SUM`, `AVG`, `MIN`, and `MAX` group rows with defined NULL behavior, including global aggregation over empty input; ungrouped columns, nested aggregates, and aggregates in `WHERE` or `ON` are rejected during validation. Unsupported syntax and invalid operand types fail loudly before execution. The frontend is a dataset explorer plus a query workbench: a CodeMirror SQL editor with schema-aware table and column suggestions, run/cancel controls (`Mod-Enter`, `Esc`), session query history, CSV copy/download, a result grid that preserves the last successful result when a later run fails, and an execution-plan view that renders the backend trace as an interactive operator graph with a graph/list toggle, a split results/plan view, and an operator inspector that shows both join inputs. Settings (`?` or the top bar) centralizes the persisted theme and editor preferences, read-only server-limit defaults, a keyboard-shortcut reference, the API version, and reset-preferences; dialogs trap and restore focus. Phase 13 adds concurrency and fuzz coverage, measured query benchmarks, an end-to-end API smoke test, and release documentation. See [docs/roadmap.md](docs/roadmap.md), [docs/sql-support.md](docs/sql-support.md), [docs/performance.md](docs/performance.md), [docs/troubleshooting.md](docs/troubleshooting.md), and [docs/design/visual-qa.md](docs/design/visual-qa.md).

## Why

Most SQL tools show you an answer. QueryLens shows you the process: which operators ran, in what order, how many rows entered and left each one, and where the time went. The execution graph is the product; everything else stays quiet so the graph and the data stay legible.

## Prerequisites

| Tool | Version | Notes |
| --- | --- | --- |
| Go | 1.27+ | Backend (`backend/go.mod`) |
| Node.js | 20+ | Frontend tooling |
| npm | 10+ | Ships with Node |

`make` is optional. Every task is available as an npm script; the `Makefile` mirrors them for convenience.

## Quick start

```bash
npm run install:all   # install root + frontend dependencies
npm run dev           # start API on :8787 and web on :5173
```

Open http://localhost:5173. The status strip reports whether the API is reachable. The `samples` dataset is available immediately; use **Import CSV** in the explorer to load `samples/employees.csv` or your own file.

To run the two processes separately:

```bash
npm run dev:api       # http://127.0.0.1:8787
npm run dev:web       # http://localhost:5173
```

## Commands

| Command | What it does |
| --- | --- |
| `npm run dev` | Run API and web dev servers together |
| `npm run dev:api` | Run only the Go API |
| `npm run dev:web` | Run only the Vite dev server |
| `npm run build` | Build the API binary and the frontend bundle |
| `npm test` | Run backend and frontend tests |
| `npm run test:race` | Run backend tests with the race detector (requires cgo) |
| `npm run bench:api` | Run query benchmarks with allocation counts |
| `npm run lint` | `go vet` plus frontend ESLint |
| `npm run fmt` | `gofmt` plus Prettier |
| `npm run tidy` | `go mod tidy` |
| `make <target>` | Same tasks via the Makefile (`make help` to list) |

## Configuration

The API reads environment variables at startup.

| Variable | Default | Purpose |
| --- | --- | --- |
| `QUERYLENS_ADDR` | `127.0.0.1:8787` | Listen address. Bound to loopback by default. |
| `QUERYLENS_ALLOWED_ORIGINS` | `http://localhost:5173` | Comma-separated CORS origins. |
| `QUERYLENS_QUERY_MAX_SQL_LENGTH` | `10000` | Maximum SQL length in characters. |
| `QUERYLENS_QUERY_TIMEOUT` | `5s` | Wall-clock execution deadline for one query. |
| `QUERYLENS_QUERY_MAX_ROWS` | `1000` | Maximum result rows; exceeding it is an error. |
| `QUERYLENS_QUERY_SAMPLE_LIMIT` | `5` | Rows retained per operator in the execution trace. |

The frontend reads build-time Vite variables.

| Variable | Default | Purpose |
| --- | --- | --- |
| `VITE_API_BASE_URL` | `http://127.0.0.1:8787` | Base URL for API requests. |

## Repository layout

```text
.
├── backend/            Go API server
│   ├── cmd/querylens/  process entry point
│   └── internal/       api, config, catalog, dataset, sqlparse, validate, eval, planner, execution, metrics, query
├── frontend/           React + TypeScript + Vite application
│   └── src/
│       ├── app/        shell, providers, routes
│       ├── components/ ui, layout, feedback primitives
│       ├── features/   feature-oriented modules
│       ├── lib/        api client, formatting, keyboard
│       └── styles/     design tokens and globals
├── docs/               architecture, API, SQL support, design, decisions
└── samples/            sample CSV datasets
```

## Documentation

- [Architecture](docs/architecture.md) — boundaries, data flow, limits, and open risks
- [API](docs/api.md) — endpoints, error envelope, limits, security
- [SQL support](docs/sql-support.md) — what is supported, what is refused
- [Performance](docs/performance.md) — benchmark method, measured results, profiling
- [Troubleshooting](docs/troubleshooting.md) — startup, import, query, and test failures
- [Design system](docs/design/design-system.md) — tokens, typography, component inventory
- [Visual QA](docs/design/visual-qa.md) — viewport, keyboard, reduced-motion, and content-stress evidence
- [Design references](docs/design/references.md) — the patterns this UI borrows from
- [Decisions](docs/decisions/) — architecture decision records
- [Roadmap](docs/roadmap.md) — phase plan and current position

## Principles

1. Explain execution, not just syntax.
2. Correctness before breadth.
3. Deterministic results.
4. Observable operators.
5. Local-first.
6. Incremental architecture.
7. No pretend database — unsupported SQL fails loudly instead of being approximated.

## License

Not yet decided.
