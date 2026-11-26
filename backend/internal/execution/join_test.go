package execution

import (
	"context"
	"errors"
	"io"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

func sampleTable(t *testing.T, name string) *catalog.Table {
	t.Helper()

	for _, table := range catalog.SampleTables() {
		if table.Name == name {
			return table
		}
	}
	t.Fatalf("sample table %s is missing", name)
	return nil
}

func intSchema(t *testing.T) catalog.Schema {
	t.Helper()

	schema, err := catalog.NewSchema(catalog.ColumnDef{Name: "id", Type: catalog.TypeInteger})
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}
	return schema
}

func departmentJoinPredicate() sqlparse.Expression {
	return bin(
		sqlparse.OpEqual,
		column(3, "dept_id", catalog.TypeInteger),
		column(5, "id", catalog.TypeInteger),
	)
}

func mustJoin(
	t *testing.T,
	left, right Operator,
	kind sqlparse.JoinKind,
	predicate sqlparse.Expression,
) Operator {
	t.Helper()

	join, err := NewJoin(left, right, kind, predicate)
	if err != nil {
		t.Fatalf("NewJoin: %v", err)
	}
	return join
}

func TestInnerJoinEmitsMatchingPairs(t *testing.T) {
	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinInner,
		departmentJoinPredicate(),
	)

	if got := join.Schema().Names(); !equalStrings(got, []string{
		"id", "name", "salary", "dept_id", "active",
		"id", "name", "headcount", "budget",
	}) {
		t.Errorf("schema names = %v, want the concatenated table columns", got)
	}

	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if len(rows) != 7 {
		t.Fatalf("rows = %d, want 7 (Barbara Liskov has no department)", len(rows))
	}

	wantEmployees := []int64{1, 2, 3, 4, 5, 6, 7}
	for i, want := range wantEmployees {
		id, ok := rows[i][0].AsInt()
		if !ok || id != want {
			t.Fatalf("row %d employee id = %s, want %d", i, rows[i][0], want)
		}
		if rows[i][5].IsNull() {
			t.Errorf("row %d has no department", i)
		}
	}

	// Columns are laid out left first, right second.
	if name, _ := rows[0][6].AsText(); name != "Engineering" {
		t.Errorf("row 0 department = %s, want Engineering", rows[0][6])
	}
}

func TestLeftJoinExtendsUnmatchedRowsWithNulls(t *testing.T) {
	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinLeft,
		departmentJoinPredicate(),
	)

	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if len(rows) != 8 {
		t.Fatalf("rows = %d, want every left row", len(rows))
	}

	last := rows[7]
	if id, _ := last[0].AsInt(); id != 8 {
		t.Fatalf("last row employee id = %s, want 8", last[0])
	}
	for index := 5; index < 9; index++ {
		if !last[index].IsNull() {
			t.Errorf("last row column %d = %s, want NULL", index, last[index])
		}
	}
}

func TestLeftJoinWithNoMatchesStillEmitsLeftRows(t *testing.T) {
	// Employee ids are 1..8 and department ids are 10..40, so nothing matches.
	predicate := bin(
		sqlparse.OpEqual,
		column(0, "id", catalog.TypeInteger),
		column(5, "id", catalog.TypeInteger),
	)

	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinLeft,
		predicate,
	)

	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(rows) != 8 {
		t.Fatalf("rows = %d, want 8", len(rows))
	}
	for i, row := range rows {
		if !row[5].IsNull() {
			t.Errorf("row %d right side = %s, want NULL", i, row[5])
		}
	}
}

func TestInnerJoinWithNoMatchesEmitsNothing(t *testing.T) {
	predicate := bin(
		sqlparse.OpEqual,
		column(0, "id", catalog.TypeInteger),
		column(5, "id", catalog.TypeInteger),
	)

	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinInner,
		predicate,
	)

	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(rows) != 0 {
		t.Fatalf("rows = %d, want 0", len(rows))
	}
}

func TestJoinWithEmptyRightInput(t *testing.T) {
	empty := &rowOperator{schema: sampleTable(t, "departments").Schema}
	left := NewScan(sampleTable(t, "employees"))

	inner := mustJoin(t, left, empty, sqlparse.JoinInner, departmentJoinPredicate())
	rows, err := Collect(context.Background(), inner)
	if err != nil {
		t.Fatalf("Collect inner: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("inner rows = %d, want 0", len(rows))
	}

	left = NewScan(sampleTable(t, "employees"))
	outer := mustJoin(t, left, empty, sqlparse.JoinLeft, departmentJoinPredicate())
	rows, err = Collect(context.Background(), outer)
	if err != nil {
		t.Fatalf("Collect left: %v", err)
	}
	if len(rows) != 8 {
		t.Errorf("left rows = %d, want 8", len(rows))
	}
}

func TestJoinWithEmptyLeftInput(t *testing.T) {
	empty := &rowOperator{schema: sampleTable(t, "employees").Schema}

	join := mustJoin(t,
		empty,
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinLeft,
		departmentJoinPredicate(),
	)

	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("rows = %d, want 0", len(rows))
	}
}

func TestJoinPredicateNullIsNotAMatch(t *testing.T) {
	predicate := lit(catalog.Null())

	inner := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinInner,
		predicate,
	)
	rows, err := Collect(context.Background(), inner)
	if err != nil {
		t.Fatalf("Collect inner: %v", err)
	}
	if len(rows) != 0 {
		t.Errorf("inner rows = %d, want 0", len(rows))
	}

	outer := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinLeft,
		predicate,
	)
	rows, err = Collect(context.Background(), outer)
	if err != nil {
		t.Fatalf("Collect left: %v", err)
	}
	if len(rows) != 8 {
		t.Errorf("left rows = %d, want 8", len(rows))
	}
}

func TestJoinEmitsOneRowPerMatchingPair(t *testing.T) {
	schema := intSchema(t)
	left := &rowOperator{
		schema: schema,
		rows:   []catalog.Row{{catalog.Int(1)}},
	}
	right := &rowOperator{
		schema: schema,
		rows:   []catalog.Row{{catalog.Int(1)}, {catalog.Int(1)}, {catalog.Int(2)}},
	}
	predicate := bin(
		sqlparse.OpEqual,
		column(0, "id", catalog.TypeInteger),
		column(1, "id", catalog.TypeInteger),
	)

	join := mustJoin(t, left, right, sqlparse.JoinInner, predicate)
	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	if len(rows) != 2 {
		t.Fatalf("rows = %d, want 2 matching pairs", len(rows))
	}
	for _, row := range rows {
		if len(row) != 2 {
			t.Errorf("row width = %d, want 2", len(row))
		}
	}
}

func TestJoinMaterializesTheRightInputOnce(t *testing.T) {
	right := &countingOperator{input: NewScan(sampleTable(t, "departments"))}

	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		right,
		sqlparse.JoinInner,
		departmentJoinPredicate(),
	)
	if _, err := Collect(context.Background(), join); err != nil {
		t.Fatalf("Collect: %v", err)
	}

	if right.pulled != 4 {
		t.Errorf("right input pulled %d times, want 4 (once per row)", right.pulled)
	}
}

func TestJoinKeepsDuplicateColumnNamesAddressable(t *testing.T) {
	employees := sampleTable(t, "employees")
	predicate := bin(
		sqlparse.OpEqual,
		column(3, "dept_id", catalog.TypeInteger),
		column(8, "dept_id", catalog.TypeInteger),
	)

	join := mustJoin(t, NewScan(employees), NewScan(employees), sqlparse.JoinInner, predicate)

	names := join.Schema().Names()
	if len(names) != 10 {
		t.Fatalf("schema width = %d, want 10", len(names))
	}
	seen := map[string]int{}
	for _, name := range names {
		seen[name]++
	}
	if seen["id"] != 2 || seen["name"] != 2 {
		t.Errorf("duplicate names not preserved: %v", seen)
	}

	rows, err := Collect(context.Background(), join)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	// Department 10 has four employees, department 20 has three, and the row
	// with a NULL department matches nothing: 4*4 + 3*3 = 25.
	if len(rows) != 25 {
		t.Errorf("rows = %d, want 25", len(rows))
	}
}

func TestJoinHonoursCancellation(t *testing.T) {
	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		NewScan(sampleTable(t, "departments")),
		sqlparse.JoinInner,
		departmentJoinPredicate(),
	)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()

	if _, err := join.Next(ctx); !errors.Is(err, context.Canceled) {
		t.Errorf("error = %v, want context.Canceled", err)
	}
}

func TestJoinCachesRightInputFailure(t *testing.T) {
	failure := errors.New("right input failed")
	right := &errorOperator{schema: sampleTable(t, "departments").Schema, err: failure}

	join := mustJoin(t,
		NewScan(sampleTable(t, "employees")),
		right,
		sqlparse.JoinInner,
		departmentJoinPredicate(),
	)

	ctx := context.Background()
	if _, err := join.Next(ctx); !errors.Is(err, failure) {
		t.Fatalf("first error = %v, want the input failure", err)
	}
	if _, err := join.Next(ctx); !errors.Is(err, failure) {
		t.Errorf("second error = %v, want the cached failure", err)
	}
	if right.pulls != 1 {
		t.Errorf("right input pulled %d times, want 1", right.pulls)
	}
}

func TestNewJoinRejectsInvalidConfiguration(t *testing.T) {
	scan := NewScan(sampleTable(t, "employees"))
	predicate := departmentJoinPredicate()

	if _, err := NewJoin(nil, scan, sqlparse.JoinInner, predicate); err == nil {
		t.Error("NewJoin without a left input succeeded")
	}
	if _, err := NewJoin(scan, nil, sqlparse.JoinInner, predicate); err == nil {
		t.Error("NewJoin without a right input succeeded")
	}
	if _, err := NewJoin(scan, scan, sqlparse.JoinKind("right"), predicate); err == nil {
		t.Error("NewJoin with an unsupported kind succeeded")
	}
	if _, err := NewJoin(scan, scan, sqlparse.JoinInner, nil); err == nil {
		t.Error("NewJoin without a predicate succeeded")
	}
}

type rowOperator struct {
	schema catalog.Schema
	rows   []catalog.Row
	next   int
}

func (o *rowOperator) Schema() catalog.Schema { return o.schema }

func (o *rowOperator) Next(ctx context.Context) (catalog.Row, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if o.next >= len(o.rows) {
		return nil, io.EOF
	}
	row := o.rows[o.next]
	o.next++
	return row, nil
}

type errorOperator struct {
	schema catalog.Schema
	err    error
	pulls  int
}

func (o *errorOperator) Schema() catalog.Schema { return o.schema }

func (o *errorOperator) Next(ctx context.Context) (catalog.Row, error) {
	o.pulls++
	return nil, o.err
}
