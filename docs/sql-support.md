# SQL support

QueryLens implements a deliberately small SQL subset. Anything outside it fails with an explicit error — the engine never parses a construct and silently ignores it.

This table is the contract. It is updated in the same change that implements a feature, never before.

## Status

Phase 11 implements parsing, name resolution, static type checking, expression evaluation, logical planning, the pull-based operators that run a query (scan, join, filter, aggregate, sort, project, and limit), per-run execution metrics, and a synchronous HTTP endpoint that returns the rows together with the trace. A supported statement is turned into a validated structure whose output columns carry inferred types, then into an inspectable plan that executes end to end while the recorder captures stable IDs, durations, row counts, statuses, and bounded samples. Instrumentation does not change the result rows. `POST /api/v1/queries` enforces SQL length, execution time, and result-row budgets; exceeding one fails loudly. Unsupported syntax is rejected at parse time, before any name is resolved.

## Supported now

| Feature | Syntax | Notes |
| --- | --- | --- |
| Projection | `SELECT a, b`, `SELECT *`, `SELECT t.*` | `*` expands in schema order |
| Aliases | `SELECT a AS x`, `SELECT a x`, `FROM t AS u` | Output aliases are optional; duplicate output names are allowed |
| Source | `FROM table [alias]` | One or more tables, connected by joins |
| Joins | `[INNER] JOIN t ON pred`, `LEFT [OUTER] JOIN t ON pred` | Left-associative; `ON` is required and must be boolean |
| Qualified names | `t.col` | One qualifier; must be the table name or its alias |
| Literals | `'text'`, `42`, `3.5`, `TRUE`, `FALSE`, `NULL` | Single quotes escape as `''` |
| Comparison | `=`, `!=`, `<>`, `<`, `<=`, `>`, `>=` | `NULL` compares to nothing; use `IS NULL` |
| Boolean | `AND`, `OR`, `NOT` | `NOT` binds tighter than `AND`, which binds tighter than `OR` |
| Arithmetic | `+`, `-`, `*`, `/`, unary `-` | `*` and `/` bind tighter than `+` and `-` |
| Filtering | `WHERE <predicate>` | Only rows where the predicate is `TRUE` are kept |
| Grouping | `GROUP BY expr, ...` | Groups rows by the key expressions; `NULL` keys group together |
| Aggregates | `COUNT(*)`, `COUNT(expr)`, `SUM`, `AVG`, `MIN`, `MAX` | Ignore `NULL` except `COUNT(*)`; see [Aggregation](#aggregation) |
| Group filtering | `HAVING <predicate>` | Filters groups; may reference aggregates and group keys |
| Ordering | `ORDER BY expr [ASC\|DESC], ...` | Stable; NULLs sort last in both directions; booleans are rejected |
| Limiting | `LIMIT n` | `n` is a non-negative integer; `LIMIT 0` returns no rows |
| Null tests | `IS NULL`, `IS NOT NULL` | The only correct way to test for null |
| Comments | `-- line`, `/* block */` | Ignored by the lexer |
| Identifiers | `name`, `"name"` | Double quotes allow reserved words and spaces; matching is case-insensitive |
| Statements | one `SELECT`, optional trailing `;` | Multiple statements are rejected |

### Output names

A result column is named, in order of preference:

1. the alias, when one is written;
2. the source column's canonical name, for a plain column reference;
3. the lower-case function name for an unaliased aggregate, such as `count` or `sum`;
4. `expr_N`, where `N` is the 1-based position in the projection.

Two columns may share a name. They stay distinguishable by position; the API returns columns in order. A join preserves both sides' names, so `id` can appear twice in one result.

### Qualifiers and ambiguity

A qualifier must be the table name or its alias, and an alias hides the table name. Each source in the `FROM` tree needs a unique qualifier; reusing one is `duplicate_alias`. A bare column name resolves only when exactly one source has it. When two sources share a column name, as joined tables often do, the reference must be qualified or it is `ambiguous_column`.

### Identifier rules

Identifiers follow the catalog rule: letters, digits, and underscores, starting with a letter or underscore. Bare identifiers are matched case-insensitively, so `Name`, `name`, and `NAME` all resolve to the same column. A reserved word used as an identifier must be double-quoted, for example `SELECT "order" FROM "from"`.

## Explicitly unsupported

These are rejected with `unsupported_syntax`, not approximated:

- Subqueries and correlated subqueries
- Common table expressions (`WITH`)
- Window functions
- `DISTINCT` (including `COUNT(DISTINCT ...)`)
- `UNION`, `INTERSECT`, `EXCEPT`
- `RIGHT`, `FULL`, `CROSS`, and `NATURAL` joins, comma joins, and joins without `ON`
- `IN`, `BETWEEN`, `LIKE`, `ILIKE`
- `CASE` expressions and `CAST`
- `OFFSET`, `FETCH`, `LIMIT n, m`, and `NULLS FIRST`/`NULLS LAST`
- `ORDER BY` by output position (`ORDER BY 1`) and by output alias
- `SELECT *` together with `GROUP BY` or an aggregate
- `*` as the argument of any aggregate except `COUNT`
- `INSERT`, `UPDATE`, `DELETE`, `CREATE`, `DROP`, `ALTER`, `EXPLAIN`, `PRAGMA`
- Vendor-specific extensions (`::` casts, backtick identifiers)
- Unary `+`
- Implicit type coercion beyond the documented rules

## Semantics

Decided in [ADR 0002](decisions/0002-value-and-schema-model.md), [ADR 0005](decisions/0005-expression-semantics.md), [ADR 0006](decisions/0006-execution-operators.md), [ADR 0011](decisions/0011-joins.md), and [ADR 0012](decisions/0012-aggregation.md), and covered by tests.

### Types and coercion

- Four logical types: `boolean`, `integer`, `decimal`, `text`. `NULL` is a value, never a column type.
- `NULL` is distinct from `''`, `0`, and `false`, and never coerces to them.
- There is no implicit coercion between text, boolean, and numeric types. `name + 1` is a `type_error`, not a guess.
- The one widening rule: integer and decimal may be combined. Arithmetic returns `integer` when both operands are integer, otherwise `decimal`. Comparison converts the integer to binary64.
- `decimal` is IEEE-754 binary64, **not** exact decimal arithmetic. `0.1 + 0.2` is not exactly `0.3`, and integers beyond 2^53 lose precision when mixed with decimal. This is accepted debt, documented rather than hidden.

### NULL and three-valued logic

- Arithmetic and comparison with `NULL` produce `NULL`.
- `NOT NULL` is `NULL`.
- `AND` and `OR` follow the SQL truth tables: `FALSE AND NULL` is `FALSE`; `TRUE OR NULL` is `TRUE`; `NULL AND TRUE` is `NULL`; `NULL OR FALSE` is `NULL`.
- `IS NULL` and `IS NOT NULL` always return `TRUE` or `FALSE`.
- `AND` and `OR` evaluate left to right and short-circuit when the left operand decides the result, so a right-hand error is not raised in that case.

### Arithmetic

- `+`, `-`, `*`, `/`, and unary `-` require numeric operands.
- Integer division truncates toward zero: `7 / 2 = 3`, `-7 / 2 = -3`.
- Division by zero is an `execution_error`, never `NULL` or Infinity.
- Integer overflow is an `execution_error`; it never wraps. This includes negating the minimum int64 and `MinInt64 / -1`.
- A decimal result that is infinite or NaN is an `execution_error`.

### Comparison and ordering

- `=` and `!=` work for all types, with the numeric widening rule above.
- `<`, `<=`, `>`, and `>=` work for integer, decimal, and text. Booleans have no ordering; use `=` or `!=`.
- Text comparison is byte-wise and case-sensitive: `'B' < 'a'` is true.
- `WHERE` must be boolean. A `NULL` predicate is allowed and matches no rows. Output columns carry their inferred type.

### Joins

- `INNER JOIN` emits one row for every pair whose `ON` predicate is `TRUE`.
- `LEFT [OUTER] JOIN` also emits one row for every left row with no match; the right side is extended with `NULL`.
- An `ON` predicate that is `FALSE` or `NULL` is not a match. It must be boolean, just like `WHERE`.
- Rows are concatenated left first, right second. Duplicate column names are preserved and remain addressable by position and by column ID.
- A `LEFT JOIN` makes every right-hand column nullable, because an unmatched left row is extended with `NULL`.
- Joins are left-associative: `a JOIN b ... JOIN c ...` joins `a` with `b` first, then joins the result with `c`. Each `ON` may reference only the sources in its own subtree, so a later table cannot be referenced earlier.
- The executor uses a nested-loop join: the right input is materialized once, then each left row is matched against it. Cost is proportional to `left rows × right rows`; there are no indexes and no join reordering.

### Aggregation

A query is in an aggregation context when it has a `GROUP BY` or `HAVING` clause, or when an aggregate appears in the `SELECT` list or `ORDER BY`.

- `COUNT(*)` counts rows. `COUNT(expr)` counts the rows where `expr` is not `NULL`. Both return `integer` and never return `NULL`.
- `SUM`, `AVG`, `MIN`, and `MAX` ignore `NULL` inputs. When a group has no non-`NULL` input they return `NULL`.
- `SUM(integer)` returns `integer` and fails with `execution_error` on 64-bit overflow. `SUM(decimal)` returns `decimal`.
- `AVG` accepts integer or decimal input and returns `decimal`.
- `MIN` and `MAX` accept integer, decimal, or text and preserve the argument type. Booleans have no ordering and are rejected with `invalid_aggregate`.
- `SUM` and `AVG` reject non-numeric arguments with `invalid_aggregate`.
- Group keys compare structurally: `NULL` equals `NULL` for grouping, and each distinct key combination forms one group. Groups are emitted in first-seen order.
- A global aggregate has no `GROUP BY` and emits exactly one row, even when the input is empty. `COUNT(*)` is then `0` and the other aggregates are `NULL`.
- A grouped aggregate emits no rows when the input is empty.
- In a grouping context, every non-aggregate column reference in `SELECT`, `HAVING`, and `ORDER BY` must appear in `GROUP BY`, or the query fails with `invalid_grouping`. Expressions over grouped columns are allowed, such as `SELECT dept_id + 1 ... GROUP BY dept_id`.
- Aggregates may not appear in `WHERE`, `ON`, or `GROUP BY`, and may not be nested. These are `invalid_aggregate`.
- Structurally identical aggregates are computed once and shared across `SELECT`, `HAVING`, and `ORDER BY`.
- Aggregation materializes its input. The cost is bounded by the scanned table size, not by the query.

### Ordering and limiting

- `ORDER BY` evaluates each term against the row the stage below it produces. Without grouping that is the source row, so it can only reference source columns, not output aliases or positions. With grouping it can reference group keys, aggregates, and expressions over them, but still not output aliases or positions.
- Sorting is stable: rows that compare equal keep their input order.
- `NULL` sorts after every non-NULL value in both `ASC` and `DESC`. `DESC` reverses the order of known values only, never the placement of NULLs.
- Boolean expressions are rejected in `ORDER BY` with `type_error`; booleans have no ordering.
- Sorting materializes its input. The cost is bounded by the scanned table size, not by the query.
- `LIMIT 0` returns no rows and never reads its input. A limit larger than the input returns every row. `LIMIT` is applied after projection.

Open questions:

| Question | Status |
| --- | --- |
| Whether an empty result is distinguishable from a zero-row result | Resolved in Phase 5 — a result is its schema plus zero or more rows; there is no separate empty state |
| Whether `decimal` becomes exact arithmetic | Deferred; binary64 is accepted debt (ADR 0005) |
| Whether joins are reordered or indexed | Deferred; left-deep nested loop is accepted for now (ADR 0011) |
| Whether aggregation streams or pre-aggregates | Deferred; the aggregate materializes its input and groups in memory (ADR 0012) |

## Reading errors

Errors carry a stable `code` and a 1-based line and column where the parser, validator, or evaluator can supply one:

```json
{
  "error": {
    "code": "unsupported_syntax",
    "message": "Window functions are not supported.",
    "location": { "line": 2, "column": 8 }
  }
}
```

| Code | Raised by | Meaning |
| --- | --- | --- |
| `parse_error` | `internal/sqlparse` | The text is not valid SQL in the supported grammar. |
| `unsupported_syntax` | `internal/sqlparse`, `internal/validate` | Valid SQL, but outside the subset. |
| `unknown_table` | `internal/validate` | The `FROM` table, or a qualifier, does not resolve. |
| `unknown_column` | `internal/validate` | A column reference does not resolve. |
| `ambiguous_column` | `internal/validate` | A column reference matches more than one source. |
| `duplicate_alias` | `internal/validate` | Two sources in the `FROM` tree share a table name or alias. |
| `invalid_aggregate` | `internal/validate` | An aggregate is used in `WHERE`, `ON`, or `GROUP BY`, is nested, or has an argument type it cannot accept. |
| `invalid_grouping` | `internal/validate` | A `SELECT`, `HAVING`, or `ORDER BY` expression references a column that is neither grouped nor aggregated. |
| `type_error` | `internal/eval`, `internal/validate`, `internal/execution` | An operator cannot accept its operand types, `WHERE`, `ON`, or `HAVING` is not boolean, or `ORDER BY` is boolean. |
| `execution_error` | `internal/eval` | Evaluation failed: division by zero, numeric overflow, or an unbound column. |
| `timeout` | `internal/query` | Execution exceeded the configured deadline. Operators return `context.Canceled`/`context.DeadlineExceeded` unchanged so the query layer can classify it. |
| `cancelled` | `internal/query` | The client cancelled the request. |
| `result_limit_exceeded` | `internal/query` | The query produced more rows than the configured result limit. |

A single-table query cannot produce `ambiguous_column` or `duplicate_alias`; both checks exist for joined queries, where two sources can share a column name or a qualifier.
