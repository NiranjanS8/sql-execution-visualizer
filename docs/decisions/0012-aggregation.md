# 0012 — Aggregation: grouping context, rewritten rows, and a materializing operator

**Status:** Accepted
**Date:** 2026-11-27
**Phase:** 11

## Context

Through Phase 10 the engine could read one or more tables, filter, join, sort, project, and limit rows. Every expression was evaluated against a single source row, so `SELECT name FROM employees` and `SELECT COUNT(*) FROM employees` had no common execution shape: the first produces one row per input row, the second produces one row total.

Phase 11 adds `GROUP BY`, `HAVING`, and `COUNT`, `SUM`, `AVG`, `MIN`, and `MAX`. The implementation plan asks for group key evaluation, aggregate state interfaces, defined NULL behavior, empty-input and global-aggregation rules, aggregation plan nodes and metrics, and tests for NULLs, empty groups, and mixed types. It deliberately does not ask for `DISTINCT` aggregates, ordered-set aggregates, grouping sets, or streaming aggregation.

The existing pipeline made the shape of the solution clear. `validate.Query` already rewrote nothing, but `eval.Eval` indexes rows through `ResolvedColumn.Index`; a validated query could therefore reference a synthetic row as long as its column references carried the right index and type. The planner already had one logical-to-physical mapping in `BuildOperator`, and the recorder already treated every node generically. Aggregation needed a new stage, not a new pipeline.

## Decision

### The AST and grammar grow only the supported surface

`sqlparse.Select` gains `GroupBy []Expression` and `Having Expression`. A new `*Aggregate` expression carries an `AggregateKind` (`count`, `sum`, `avg`, `min`, `max`), an optional `Argument`, and a source position. A nil `Argument` means `COUNT(*)`.

`GROUP BY` and `HAVING` are parsed between `WHERE` and `ORDER BY`. Aggregate function names are recognized only when they are unquoted identifiers followed by `(`. `COUNT(DISTINCT ...)` and `SUM(*)` are rejected as `unsupported_syntax`; an unknown function keeps the existing `Function "x" is not supported` error. `COUNT()` without an argument is a `parse_error`. A quoted identifier followed by `(` is still not a function call.

### Aggregation is decided once, then every expression is rewritten

A statement is in an aggregation context when it has a `GROUP BY` or `HAVING` clause, or when an aggregate appears in the `SELECT` list or `ORDER BY`. `internal/validate` handles that context in `resolveAggregation`:

1. Bind and type-check each `GROUP BY` expression against the `FROM` row.
2. Bind every `SELECT`, `HAVING`, and `ORDER BY` expression against the `FROM` row.
3. Rewrite each expression bottom-up into a reference to the aggregate operator's output row:
   - an aggregate subtree becomes a `ColumnRef` at `len(groupKeys) + aggregateIndex`;
   - a subtree structurally equal to a group key becomes a `ColumnRef` at its group index;
   - any remaining column reference is `invalid_grouping`.
4. Infer the type of the rewritten expression, exactly as projection did before.

The aggregate output row is therefore `[group key values…, aggregate values…]`. Projection, `HAVING`, and `ORDER BY` run above the aggregate and read that row with the same `eval.Eval` they already used. `eval.Infer` and `eval.Eval` never learn about `*sqlparse.Aggregate`.

Structural equality ignores source positions and compares bound column references by resolved index. That is what lets `GROUP BY dept_id` satisfy `SELECT dept_id` and `SELECT dept_id + 1`, while `GROUP BY dept_id + 1` does not satisfy `SELECT dept_id`: the exact subtree must match. Aggregates are deduplicated structurally across `SELECT`, `HAVING`, and `ORDER BY`, so `COUNT(*)` in all three places computes once and shares one output slot.

`SELECT *` is rejected in an aggregation context because there is no rule that would expand it into grouped or aggregated columns. Aggregates are rejected in `WHERE`, `ON`, and `GROUP BY`, and cannot nest; both are `invalid_aggregate`. Ungrouped references are `invalid_grouping`. Both codes map to HTTP 400.

### Types and NULL behavior are fixed per aggregate

| Aggregate | Accepted argument | Result type | Empty / all-NULL group |
| --- | --- | --- | --- |
| `COUNT(*)` | none | `integer` | `0` |
| `COUNT(expr)` | any | `integer` | `0` |
| `SUM(integer)` | integer | `integer` | `NULL` |
| `SUM(decimal)` | decimal | `decimal` | `NULL` |
| `AVG` | integer or decimal | `decimal` | `NULL` |
| `MIN` / `MAX` | integer, decimal, or text | argument type | `NULL` |

`COUNT` never returns `NULL`. `SUM`, `AVG`, `MIN`, and `MAX` ignore `NULL` inputs. Boolean arguments are rejected for `SUM`, `AVG`, `MIN`, and `MAX` with `invalid_aggregate`; text is accepted only by `MIN` and `MAX`. Integer `SUM` overflow is an `execution_error` rather than a wrap. Decimal `SUM` and `AVG` fail if the binary64 result is infinite or NaN.

### Global aggregation and group keys

With no `GROUP BY`, the aggregate is global and emits exactly one row, even over empty input. That row contains `0` for `COUNT` and `NULL` for the other aggregates. With a `GROUP BY`, empty input emits no rows, because there are no groups.

Group keys use structural equality: `NULL` groups with `NULL`, unlike SQL comparison. Groups are emitted in first-seen order, which keeps results deterministic without requiring an `ORDER BY`. The executor encodes a multi-column key as a length-prefixed, type-tagged string, so values containing separators cannot collide across columns.

### The planner and executor gain one stage

`planner.KindAggregate` and `planner.Aggregate` carry the group keys and aggregate terms. The non-aggregate order is unchanged; an aggregate query is:

```text
From → Filter(WHERE) → Aggregate → Filter(HAVING) → Sort → Project → Limit
```

`Aggregate.Describe()` renders the keys and calls, for example `dept_id, COUNT(*), SUM(salary)`, which is what the graph card and inspector show.

`execution.Aggregate` materializes its input on the first `Next`, exactly as sort does. It builds a map from encoded key to group state, where each state holds the key values and one accumulator per aggregate. `COUNT(*)` uses a row counter; `COUNT(expr)` counts non-NULL values; `SUM` has integer and decimal variants; `AVG` keeps a float sum and count; `MIN`/`MAX` keep the extreme value and use `eval.Compare`. A materialization error is cached and returned on subsequent calls, matching join.

The recorder needs no aggregate-specific code. It already records `RowsIn` from the input and `RowsOut` from the operator, so an aggregate over eight employee rows into three departments reports `8` in and `3` out.

### The frontend gains an operator family

`ExecutionNode.kind` adds `"aggregate"`. `operatorMeta` maps it to the `Sigma` icon, the existing `--ql-op-aggregate` token, and the configuration label `grouping`. The graph, list, and inspector needed no structural change: aggregation is a unary node, so the Phase 10 input rendering already covers it.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| Teach `eval.Infer`/`Eval` about aggregates | Aggregates are not row expressions; every caller would need a grouping context it does not have |
| Rewrite the AST in place, keeping aggregates in expressions | Execution would still need to recognize them; rewriting to row references keeps the operators generic |
| Require every `SELECT` expression to be an exact group key | Rejects useful SQL such as `dept_id + 1` over a grouped column |
| Allow any expression containing a grouped column | Requires expression-level dependency analysis; the exact-subtree rule is predictable and testable |
| Emit groups in hash order | Non-deterministic results without `ORDER BY`; first-seen order is cheap to preserve |
| Stream aggregates as rows arrive | `HAVING`, `ORDER BY`, and `LIMIT` still need the groups; materialization is the same cost model as sort |
| Separate output schemas for keys and aggregates | A single row layout keeps projection, `HAVING`, and `ORDER BY` on the existing evaluator |
| Count `NULL` for `COUNT(expr)` | Contradicts SQL and the acceptance criteria's NULL semantics |
| Return `0` from `SUM` over an empty group | Fabricates a value; SQL returns `NULL` when no input contributed |

## Consequences

- Aggregate queries materialize every input row and every group. Memory and time are bounded by the scanned table size, like sort and join.
- `invalid_aggregate` and `invalid_grouping` are new stable error codes, mapped to HTTP 400.
- `SELECT *` with grouping is rejected rather than expanded. Users must list the grouped and aggregated columns.
- Output names for unaliased aggregates are the lower-case function name (`count`, `sum`, …). Two unaliased `COUNT(*)` columns share a name and stay addressable by position and ID.
- `ORDER BY` can reference aggregates and group keys, but still not output aliases or positions.
- The aggregate node appears in the trace with its real input and output row counts, bounded samples, and exclusive duration; no metric is invented for it.
- Coverage lives in `execution/aggregate_test.go` and the parser, validate, planner, metrics, and API suites, including NULL arguments, all-NULL groups, empty input, global aggregation, duplicate keys, text extremes, integer overflow, and invalid grouping.
