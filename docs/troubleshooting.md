# Troubleshooting

QueryLens runs locally: a Go API on `127.0.0.1:8787` and a Vite frontend on
`http://localhost:5173`. Most problems are a missing process, a stale build, or an
input that crossed a deliberate limit.

## The API will not start

**Port already in use.** Another QueryLens instance or another process owns
`8787`.

```powershell
Get-NetTCPConnection -LocalPort 8787
```

Stop the process, or start the API on another port:

```powershell
$env:QUERYLENS_ADDR = "127.0.0.1:8788"
npm run dev:api
```

If you change the port, also point the frontend at it with
`VITE_API_BASE_URL=http://127.0.0.1:8788` and add the dev origin to
`QUERYLENS_ALLOWED_ORIGINS`.

**`go` is not recognized.** Go is not always on the default long-lived shell
`PATH`. Refresh it:

```powershell
$env:Path = [System.Environment]::GetEnvironmentVariable("Path","Machine") + ";" + [System.Environment]::GetEnvironmentVariable("Path","User") + ";" + $env:Path
```

**`make` is not installed.** Use the npm scripts; the Makefile is only a mirror.

## The browser shows the API offline

1. Check the health endpoint directly: <http://127.0.0.1:8787/api/v1/health>.
2. Confirm the frontend origin is allowed. The default allow-list is
   `http://localhost:5173`. If Vite chose another port, set
   `QUERYLENS_ALLOWED_ORIGINS` to that exact origin and restart the API.
3. Confirm the frontend build was given the right API URL. `VITE_API_BASE_URL`
   is baked in at build time, so restart `npm run dev:web` after changing it.

The API binds to loopback by default. It is single-user and unauthenticated; do
not expose it to an untrusted network.

## CSV import fails

| Message or code | Cause | Fix |
| --- | --- | --- |
| `file_too_large` | Upload is over 5 MiB | Split or trim the file |
| `the file has more than 100000 data rows` | Row limit | Import a smaller extract |
| `the file has N columns; the import limit is 100` | Column limit | Drop unused columns |
| `file is not valid UTF-8` | Encoding is not UTF-8 | Export as UTF-8 CSV |
| `file contains a NUL byte` | Binary file or embedded NUL | Export a text CSV |
| `unterminated quoted field` | Malformed quoting | Fix the quoted field or re-export |
| `expected N fields, found M` | Ragged row | Make every row match the header width |
| `file is empty` | No records | Select a non-empty file |

Imports read only the uploaded bytes. A `path`, `filePath`, or `filename` form
field is never used to open a server file; directory prefixes in an uploaded
filename are stripped to the base name. There is no endpoint that accepts a
filesystem path.

Preview is non-committing: it parses the file, reports inferred types and
warnings, and does not create a dataset. Commit performs the same parse again.

## A query is rejected

The codes and their meanings are in
[SQL support](sql-support.md#reading-errors). The common ones:

- `unsupported_syntax` — the statement or clause is outside the subset. This is
  deliberate; QueryLens never approximates unsupported SQL. Write statements such
  as `INSERT`, `UPDATE`, `DELETE`, and `DROP` are always refused.
- `parse_error` — the text is not valid SQL in the supported grammar.
- `unknown_table` / `unknown_column` — the name does not exist in the selected
  dataset; SQL identifiers are case-insensitive but must otherwise match.
- `ambiguous_column` — a bare column name exists on more than one side of a join.
  Qualify it with the table name or alias.
- `type_error` — for example, comparing text with an integer, using a non-boolean
  `WHERE`, or sorting booleans. There is no implicit coercion.
- `invalid_grouping` / `invalid_aggregate` — a selected column is neither grouped
  nor aggregated, an aggregate is nested, or an aggregate appears in `WHERE` or
  `ON`.
- `execution_error` — division by zero, integer overflow, or a decimal result that
  is not finite.
- `timeout` — the run exceeded `QUERYLENS_QUERY_TIMEOUT` (default 5s). Nested-loop
  joins are the usual cause on large inputs; narrow the query or add a filter.
- `result_limit_exceeded` — more than 1,000 rows were produced. Add `LIMIT` or
  narrow the query. Exactly 1,000 rows succeeds; the failed run returns no partial
  rows.
- `cancelled` — the browser aborted the request or the user pressed cancel.

`ORDER BY` cannot use output aliases or positions, and `SELECT *` cannot be used
with grouping. Both are refused explicitly.

## Query results look wrong

- NULL is not an empty string or zero. In the grid it renders as `NULL`; in CSV
  export it is an empty unquoted field, while an empty string is `""`.
- Numeric cells cross the wire as strings so 64-bit integers are not rounded by
  JavaScript. The column type is the interpretation key.
- Decimals are binary64, not exact. `0.1 + 0.2` is not exactly `0.3`. This is
  accepted debt ([ADR 0005](decisions/0005-expression-semantics.md)).
- Dates import as text because the value model has no date type.
- Sorting is stable and puts NULLs last. Boolean sort keys are rejected.

If a result contradicts the documented semantics, that is a correctness bug, not
a formatting quirk. The supported subset and its NULL rules are in
[sql-support.md](sql-support.md).

## Data disappeared

Datasets are in memory. Restarting the API removes every imported dataset and
restores only the built-in `samples` dataset. There is no database and no
persistence yet.

## Tests, fuzzing, and benchmarks

From the repository root:

```bash
npm test                 # backend and frontend suites
npm run lint             # go vet plus frontend ESLint
npm run test:race        # backend with the race detector (requires cgo and a C toolchain)
npm run bench:api        # query benchmarks with allocations
```

The race detector needs a working C compiler. On a machine without one,
`CGO_ENABLED=1 go test -race ./...` fails before running tests; the concurrency
tests still run under the normal suite and should be repeated with `-race` in an
environment that supports cgo.

Fuzz targets live beside their packages and run their seed corpus during a normal
`go test`. To fuzz one target:

```bash
cd backend
go test ./internal/sqlparse -run=^$ -fuzz FuzzParse -fuzztime 30s
go test ./internal/dataset -run=^$ -fuzz FuzzParseCSV -fuzztime 30s
go test ./internal/eval    -run=^$ -fuzz FuzzEvalPredicate -fuzztime 30s
```

Fuzz inputs are intentionally bounded to the same limits production enforces
(10,000 SQL characters, 64 KiB of CSV in the fuzz target). A failure is written to
`backend/internal/<package>/testdata/fuzz/` and should be committed with the fix.

Benchmarks and measured results are in [performance.md](performance.md).

## A clean checkout does not build

The documented path is:

```bash
npm run install:all
npm test
npm run lint
npm run build
npm run dev
```

`npm run install:all` installs the root and frontend packages. The backend has no
external dependencies, so `go mod download` is a no-op today. `npm run build`
writes `backend/bin/querylens(.exe)` and `frontend/dist/`; both are ignored build
output, not source.

## Logs

The API writes structured `slog` lines to stdout. Request logs contain method,
path, status, and duration only. Error logs may contain the query error code and
an internal cause, but never request bodies, result rows, imported CSV content, or
full datasets. Stack traces are not returned to the browser.

## Still open

- There is no CI, no committed browser end-to-end suite, and no automatic
  benchmark regression check.
- Real screen-reader, physical touch-device, and Firefox/Safari checks remain
  manual.
- Large plans and very long unbroken identifiers have had content-stress checks
  but not exhaustive visual review.
