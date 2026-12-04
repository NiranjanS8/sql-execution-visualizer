# Performance

This page records measured backend performance, not targets. Numbers come from the
benchmarks in `backend/internal/query/benchmark_test.go` on a specific machine and
will vary elsewhere. No optimisation is claimed unless a benchmark or profile
demonstrates it.

## How the numbers were taken

```bash
cd backend
go test ./internal/query -run=^$ -bench . -benchmem -benchtime=3x -count=3
```

Machine: Windows 11, Intel Core i5-1035G1 @ 1.00 GHz, Go 1.27.4, `GOARCH=amd64`.
The workload is deterministic: 10,000 employee rows and 50 departments for the
pipeline cases, and 100,000 employee rows for the large scan.

| Benchmark | Workload | Time per run | Allocated | Allocations |
| --- | --- | --- | --- | --- |
| `filter_sort_project` | 10,000 rows → filter → stable sort → project → `LIMIT 100` | 14.2–27.9 ms | 2.66 MB | 24.1k |
| `aggregate_grouped` | 10,000 rows → 50 groups → `COUNT`/`SUM`/`AVG` | 4.1–9.3 ms | 1.11 MB | 30.7k |
| `join_filter_sort` | 10,000 × 50 nested-loop join → filter → sort → `LIMIT 100` | 80.7–107.2 ms | 6.33 MB | 40.9k |
| `large_scan_aggregate` | 100,000 rows → `COUNT(*)` | 14.9–23.4 ms | 3.22 MB | 100.2k |

The ranges are the minimum and maximum across three samples, not confidence
intervals. Short runs are sensitive to scheduler noise, antivirus scanning, and
thermal state; treat the shape of the cost, not the exact millisecond, as the
result.

## What was measured and changed

The first pass showed the join benchmark allocating about **210 MB and 531k
allocations** per run, versus 2.66 MB for the filter/sort pipeline. The nested
loop was building a fresh combined row for every left/right pair before
evaluating the join predicate, including the 49 pairs per left row that did not
match.

The join now evaluates the predicate against a reusable probe row and allocates a
result row only when a pair matches (`backend/internal/execution/join.go`). The
same three-sample benchmark after the change reports **6.33 MB and 40.9k
allocations**, with time falling from roughly 233–301 ms to 81–107 ms. Existing
join tests cover the inner and left-join results, NULL extension, duplicate
column names, cancellation, and predicate errors.

No other optimisation was made. Sorting and grouped aggregation materialise their
inputs by design (ADR 0006 and ADR 0012); changing that is a larger architectural
decision, not a release-hardening tweak. The 100,000-row scan stays in the tens of
milliseconds and its result is capped before it reaches the browser.

## Profiling a query

For a quick CPU or allocation profile of one benchmark:

```bash
cd backend
go test ./internal/query -run=^$ \
  -bench 'BenchmarkPipeline/join_filter_sort' \
  -benchtime=5x -cpuprofile cpu.out -memprofile mem.out
go tool pprof -top cpu.out
go tool pprof -top mem.out
```

Remove the generated `*.out` files afterwards; they are ignored by git.

## Caveats

- The API's five-second query timeout is the user-visible backstop. A query that
  needs more work than that fails with `timeout` rather than returning a partial
  result.
- The result-row limit is 1,000 by default, so a wide scan still has to read its
  input even when the output is small.
- Benchmarks run in-process, without HTTP or JSON encoding. The API adds transport
  and encoding cost; measure end-to-end latency in the browser if that becomes the
  bottleneck.
- There is no CI benchmark history, so regressions are found by running the
  command above, not automatically.
