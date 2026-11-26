# 0011 — Joins: a FROM tree, absolute column offsets, and a nested-loop operator

**Status:** Accepted
**Date:** 2026-11-26
**Phase:** 10

## Context

Through Phase 9 the engine handled exactly one table per query. `Select.From` was a single table name, `validate.Query` resolved one `Source`, and every column reference was an index into that table's row. The planner emitted `Scan → Filter → Sort → Project → Limit`, and the recorder assumed every operator had at most one input.

Phase 10 adds multi-table queries. The implementation plan asks for qualified and unqualified name resolution across sources, explicit ambiguity errors, joined rows and schemas that keep duplicate column names addressable, inner and left outer joins with correct `NULL` extension, join predicates and aliases, join-specific metrics and graph nodes, and edge-case tests. It deliberately does not ask for join reordering, indexes, or more join kinds.

Three constraints from earlier phases shaped the design. `catalog.Schema` already allowed duplicate column names and assigned IDs `c1..cN` in declaration order, so a join output could preserve both sides' names. The resolver already had an `ambiguous_column` check waiting for a second source. And the trace contract already carried `children` as a list, so a node with two children did not need a new shape — only the metrics around it did.

## Decision

### The FROM clause is a tree, not a list

`sqlparse.Select.From` is a `FromNode`: either a `*TableRef` or a `*Join` with `Left`, `Right`, `Kind`, and `On`. `JoinKind` is `"inner"` or `"left"` and renders as `INNER JOIN` / `LEFT JOIN`.

The parser builds this left-associatively:

```text
a JOIN b ON p1 LEFT JOIN c ON p2
    ≡  (a JOIN b ON p1) LEFT JOIN c ON p2
```

A tree, rather than a flat list of tables plus predicates, means each `ON` belongs to exactly one join and is bound only against the sources inside that join's subtree. That is what makes `a JOIN b ON a.id = b.id JOIN c ON b.id = c.id` legal while rejecting an `ON` that reaches forward to a table joined later.

Only `[INNER] JOIN ... ON` and `LEFT [OUTER] JOIN ... ON` are accepted. `RIGHT`, `FULL`, `CROSS`, and `NATURAL` joins, comma joins, and a join without `ON` are rejected at parse time — `unsupported_syntax` for the kinds, `parse_error` for a missing `ON`. Rejecting them in the parser keeps the rule from [ADR 0004](0004-sql-parser.md): unsupported SQL fails before any name is resolved, never gets approximated.

### Resolution walks the tree and assigns absolute offsets

`validate.Query` now carries `From FromKind` (the resolved tree) and `Sources []Source`. Each `Source` records its table, qualifier, schema, and — new in Phase 10 — `Offset`, the absolute index of its first column in the combined row, plus `Pos` for error reporting.

Resolution is a single post-order walk. A table reference contributes its own schema starting at the current offset. A join concatenates the left and right results, left first, and pushes the right side's offset past the left width. Every `ResolvedColumn.Index` is therefore absolute into the row the operator actually emits, so `eval.Eval` keeps indexing rows directly with no per-join base pointer. The nested-loop operator builds exactly those concatenated rows.

An `ON` predicate is validated against the sources visible at its join node, and must be boolean, the same check `WHERE` already gets. `checkPredicate` is shared by both clauses so the two cannot drift.

Qualifiers must be unique across the whole `FROM` tree. Reusing a table name or alias is a new error, `duplicate_alias`, rather than a silent shadow. A bare column name resolves only when exactly one source has it; two sources with the same name produce `ambiguous_column`, which is what makes `SELECT id FROM a JOIN b ...` fail instead of guessing. A qualifier that matches no source is still `unknown_table`.

### Joined schemas preserve duplicates and widen nullability

`catalog.JoinSchema(left, right, rightNullable)` concatenates the two schemas through `NewResultSchema`, which allows duplicate names and renumbers IDs `c1..cN` across the combined width. A `LEFT JOIN` forces every right-hand column to `NullabilityNullable`, because an unmatched left row is extended with `NULL`. Inner joins keep the right side's declared nullability unchanged.

Duplicate names are a property of query results, not of tables. `catalog.Table` still rejects duplicate column names on import; only joined and projected results may contain them, and they stay addressable by position and by unique column ID.

### The join operator is nested-loop with a materialized right side

`execution.Join` takes two operators and a predicate. On the first `Next` it materializes the right input once; from then on it streams the left input and matches each left row against the buffered right rows in order.

- `INNER JOIN` emits one row per matching pair.
- `LEFT JOIN` emits matching pairs and, for a left row with no match, exactly one row with the right side filled with `NULL`.
- A predicate result of `FALSE` or `NULL` is not a match. Only `TRUE` matches.
- Combined rows are freshly allocated slices, left columns then right, so neither input's row is aliased or mutated.
- A materialization error is cached and returned on every subsequent call rather than re-pulling a broken input.

The right side is materialized rather than both sides because the left can then stream: a `LIMIT` above the join stops pulling early, and the join never holds the left input in memory. The cost is `left rows × right rows` predicate evaluations, with no index and no reordering.

`planner.BuildOperator` became variadic. It takes the node's inputs in data-flow order, and `Join` requires exactly two; the operator constructor rejects any other arity. This keeps the logical-to-physical mapping in one place, as decided in [ADR 0007](0007-logical-planner.md).

### Planner and trace represent two inputs explicitly

`planner.KindJoin` and `planner.Join` sit where a scan used to be. `Describe()` returns the join and its predicate, for example `INNER JOIN ON (e.id = d.id)`, which is what the graph card and inspector show. The field is named `JoinKind` because `Kind()` is already the node method.

The trace needed a way to describe more than one input stream. `metrics.Node` keeps `Input` as the first input's sample for unary consumers, and adds `Inputs []NodeInput`, one entry per child with `NodeID`, `Rows`, and `Sample`. `RowsIn` is now the sum across inputs. The recorder wraps each child in its own `inputTap`, so per-input row counts and samples are measured, not inferred.

The API mirrors that shape: each execution node gains an `inputs` array of `{ nodeId, rowsIn, columns, rows, truncated }` and keeps `input`. A scan has no inputs; a unary operator has one; a join has two, left first. Old consumers that only understand `input` still work.

### The frontend reads the inputs it is given

`ExecutionNode.inputs` is optional in the TypeScript type so traces without it still parse. `OperatorInspector` renders one sample block per input — "Input sample" for unary nodes, "Left input sample" and "Right input sample" for joins — and labels the schema sections `in`, `in 1`, `in 2`, and `out`. The graph itself needed no structural change: Dagre already laid out a node with two parents, and the edge reversal from [ADR 0010](0010-execution-plan-visualization.md) applies to both.

`operatorMeta` adds Join with the `GitMerge` icon, a `--ql-op-join` token, and the configuration label `condition`.

## Alternatives considered

| Alternative | Why rejected |
| --- | --- |
| Flat list of tables plus predicates | Cannot express which `ON` belongs to which join, so a forward reference would resolve instead of failing |
| Resolve each source with its own local index | Every consumer would need a per-source base pointer; absolute offsets keep `eval.Eval` unchanged |
| Let a bare name bind to the first source that has it | Silently wrong answers on the most common join shape (`id`, `name`); ambiguity must be an error |
| Rename duplicate columns (`id`, `id_2`) | Invents names the user did not write and makes results harder to map back to the query |
| Reject duplicate names in join output | Contradicts the existing schema contract and the plan's requirement that both stay addressable |
| Hash join | Needs equi-join detection and a hash key model; the subset also allows arbitrary predicates |
| Materialize both sides | Loses early termination for `LIMIT` and doubles memory |
| Right-deep or reordered plans | The plan must describe the SQL the user wrote; optimization is out of scope |
| A separate metrics type for binary nodes | Duplicates the trace shape; a per-input list also covers future N-input operators |
| Emit one NULL-extended row per right row for unmatched left rows | Wrong: `LEFT JOIN` extends once, not once per right row |

## Consequences

- Joined queries are quadratic in the worst case. A large join can hit the execution timeout; it fails loudly rather than truncating or dropping rows.
- The right input is held in memory for the life of the join. This is accepted debt alongside sort materialization.
- `RowsIn` changes meaning for binary nodes: it is now a sum. The UI never presents it as a single input's count, and per-input counts come from `inputs`.
- The trace contract grew a field but did not break. `input` remains the first input for unary consumers.
- `duplicate_alias` is a new stable error code, mapped to HTTP 400 like the other resolution errors.
- `LEFT JOIN` nullability is expressed in the validated schema, so the API reports right-hand columns as nullable even when the underlying table is not.
- No `RIGHT`/`FULL`/`CROSS`/`NATURAL` support, no comma joins, no `USING`, and no join reordering. Each is rejected explicitly.
- Join coverage lives in `execution/join_test.go` and the parser, validate, planner, metrics, and API suites, including empty sides, no matches, multiple matches, NULL predicates, duplicate names, cancellation, and cached materialization errors.
