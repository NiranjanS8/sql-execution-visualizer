# 0015 — Release hardening: limits, concurrency, fuzzing, and measured performance

**Status:** Accepted
**Date:** 2026-12-03
**Phase:** Phase 13

## Context

Phase 13 closes the engineering plan: review input boundaries and resource limits,
prove concurrent imports and queries are safe, fuzz the untrusted parsers, profile
representative workloads, add an end-to-end smoke path, and document the supported
SQL, limitations, architecture, and troubleshooting. The acceptance criteria are
behavioural, not cosmetic: limits must be enforced and tested, suites must pass, a
clean checkout must run from the docs, and known limitations must be stated
honestly.

The earlier phases already enforced the main limits. Phase 13 therefore started by
auditing the existing boundaries instead of adding parallel controls:

- imports are multipart bytes, capped at 5 MiB, 100,000 rows, and 100 columns;
- preview and import share one parser and one limit set;
- query request bodies are capped at 64 KiB and SQL at 10,000 characters;
- query execution has a 5-second deadline, a 1,000-row result budget, and a
  five-row sample budget per operator;
- pagination is capped at 200 rows per request;
- SQL execution is `SELECT`-only, and write statements are rejected before a
  plan is built.

## Decision

### Limits stay in their owning packages

Import limits remain `dataset.DefaultLimits()`; query limits remain
`config.Config` values passed into `query.NewRunner`. The API does not duplicate
the numbers in handler logic. Tests exercise each boundary through the package
that owns it and through the HTTP surface where the boundary is user-visible.

The audit added explicit tests for the remaining boundaries:

- a multipart request with path-like fields but no file part is rejected, proving
  the importer never reads a client-supplied path;
- uploaded filenames with directory prefixes are reduced to their base name;
- every write statement is rejected as `unsupported_syntax` or `parse_error`, and
  the table rows are compared before and after to prove read-only behaviour;
- the existing oversized-body, oversized-file, SQL-length, result-limit, timeout,
  cancellation, pagination, and row/column/byte import tests remain the contract.

### Concurrency is tested, not assumed

`dataset.Store`, `catalog.Catalog`, and `query.Runner` already documented
concurrency-safe access. Phase 13 adds tests that actually exercise it:

- simultaneous multipart imports and query runs through one HTTP handler;
- concurrent dataset create/get/list/delete cycles;
- concurrent query executions against one catalog, including unique run IDs and
  complete traces.

The tests are designed to run under `go test -race` when a C toolchain is
available. This Windows machine has `CGO_ENABLED=0` and no C compiler, so the race
detector could not be run locally; that limitation is recorded rather than
hidden.

### Fuzzing is bounded and seed-backed

Three fuzz targets cover the untrusted inputs:

- `FuzzParseCSV` in `internal/dataset`;
- `FuzzParse` in `internal/sqlparse`;
- `FuzzEvalPredicate` in `internal/eval`, which parses and validates a predicate
  and then evaluates it against a typed row.

Each target keeps its seed corpus in the test and runs those seeds during a normal
`go test`. Fuzz inputs are skipped above the limit production enforces, so fuzzing
does not test an unreachable unbounded path. A short local run executed hundreds
of thousands of inputs without a crash; the targets are not a substitute for a
long-running fuzz campaign or CI.

### The join probe is reused after measurement

Benchmarks showed the nested-loop join allocating about 210 MB and 531k objects
for a 10,000 × 50 input, because it built a combined row for every probe pair
before evaluating the predicate. The join now copies each pair into a reusable
probe row for evaluation and allocates a result row only on a match. The measured
result is about 6.33 MB and 40.9k allocations, with wall time falling from roughly
233–301 ms to 81–107 ms.

This is the only performance change made. Sorting and grouped aggregation
materialise their inputs by design; replacing them is a larger architectural
change that the measurements do not justify right now. The benchmark command,
machine, and ranges are recorded in [performance.md](../performance.md).

### The smoke test covers the release workflow

`backend/internal/api/smoke_test.go` starts a real `httptest` server and walks the
documented path: health → import → list → browse rows → run a query → inspect the
trace → reject a write → verify rows are unchanged → delete the dataset → confirm
`404`. It complements the browser visual QA, which remains manual because no
Playwright suite is committed.

### Release documentation is part of the deliverable

Phase 13 adds [troubleshooting.md](../troubleshooting.md) and
[performance.md](../performance.md), updates the architecture and roadmap, and
records the reproducible test, race, benchmark, and fuzz commands. The README
links them so a clean checkout does not depend on a local planning document.

## Consequences

- Limits are enforced in one place per concern and have direct tests.
- Concurrency safety has executable evidence, with the race-detector gap stated.
- Fuzz targets raise the cost of a parser regression without slowing the normal
  suite beyond running the seed corpus.
- The join is materially cheaper for the common selective-join shape without
  changing its nested-loop semantics or result order.
- The release still has no CI, no persisted data, no authentication, and no
  committed browser end-to-end suite. Those are documented limitations, not
  accidental omissions.
