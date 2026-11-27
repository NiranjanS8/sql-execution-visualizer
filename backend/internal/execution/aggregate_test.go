package execution

import (
	"context"
	"errors"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

func salaryColumn() *sqlparse.ColumnRef {
	return column(2, "salary", catalog.TypeInteger)
}

func deptColumn() *sqlparse.ColumnRef {
	return column(3, "dept_id", catalog.TypeInteger)
}

func nameColumn() *sqlparse.ColumnRef {
	return column(1, "name", catalog.TypeText)
}

func aggregateRows(t *testing.T, op Operator) []catalog.Row {
	t.Helper()

	rows, err := Collect(context.Background(), op)
	if err != nil {
		t.Fatalf("Collect: %v", err)
	}
	return rows
}

func mustAggregate(
	t *testing.T,
	input Operator,
	keys []GroupKey,
	specs []AggregateSpec,
) Operator {
	t.Helper()

	op, err := NewAggregate(input, keys, specs)
	if err != nil {
		t.Fatalf("NewAggregate: %v", err)
	}
	return op
}

func emptyInput(t *testing.T) Operator {
	t.Helper()

	limit, err := NewLimit(NewScan(employees(t)), 0)
	if err != nil {
		t.Fatalf("NewLimit: %v", err)
	}
	return limit
}

func TestAggregateGroupsAndComputes(t *testing.T) {
	keys := []GroupKey{{Name: "dept_id", Type: catalog.TypeInteger, Expr: deptColumn()}}
	specs := []AggregateSpec{
		{Name: "count", Kind: sqlparse.AggregateCount},
		{Name: "count", Kind: sqlparse.AggregateCount, Argument: salaryColumn()},
		{Name: "sum", Kind: sqlparse.AggregateSum, Type: catalog.TypeInteger, Argument: salaryColumn()},
		{Name: "avg", Kind: sqlparse.AggregateAvg, Type: catalog.TypeDecimal, Argument: salaryColumn()},
		{Name: "min", Kind: sqlparse.AggregateMin, Type: catalog.TypeInteger, Argument: salaryColumn()},
		{Name: "max", Kind: sqlparse.AggregateMax, Type: catalog.TypeInteger, Argument: salaryColumn()},
	}

	rows := aggregateRows(t, mustAggregate(t, NewScan(employees(t)), keys, specs))
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3 groups", len(rows))
	}

	wantKeys := []catalog.Value{catalog.Int(10), catalog.Int(20), catalog.Null()}
	wantCounts := []int64{4, 3, 1}
	wantSalaryCounts := []int64{4, 2, 1}
	wantSums := []int64{528_000, 269_000, 109_000}
	wantAvgs := []float64{132_000, 134_500, 109_000}
	wantMins := []int64{124_000, 118_000, 109_000}
	wantMaxs := []int64{145_000, 151_000, 109_000}

	for i, row := range rows {
		if !row[0].Equals(wantKeys[i]) {
			t.Errorf("row %d key = %s, want %s", i, row[0], wantKeys[i])
		}
		if value, _ := row[1].AsInt(); value != wantCounts[i] {
			t.Errorf("row %d count(*) = %d, want %d", i, value, wantCounts[i])
		}
		if value, _ := row[2].AsInt(); value != wantSalaryCounts[i] {
			t.Errorf("row %d count(salary) = %d, want %d", i, value, wantSalaryCounts[i])
		}
		if value, _ := row[3].AsInt(); value != wantSums[i] {
			t.Errorf("row %d sum = %d, want %d", i, value, wantSums[i])
		}
		if value, _ := row[4].AsDecimal(); value != wantAvgs[i] {
			t.Errorf("row %d avg = %v, want %v", i, value, wantAvgs[i])
		}
		if value, _ := row[5].AsInt(); value != wantMins[i] {
			t.Errorf("row %d min = %d, want %d", i, value, wantMins[i])
		}
		if value, _ := row[6].AsInt(); value != wantMaxs[i] {
			t.Errorf("row %d max = %d, want %d", i, value, wantMaxs[i])
		}
	}
}

func TestAggregateEmitsGroupsInFirstSeenOrder(t *testing.T) {
	schema, err := catalog.NewSchema(catalog.ColumnDef{Name: "dept", Type: catalog.TypeInteger})
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}
	input := &rowOperator{
		schema: schema,
		rows: []catalog.Row{
			{catalog.Null()},
			{catalog.Int(10)},
			{catalog.Null()},
			{catalog.Int(20)},
		},
	}

	keys := []GroupKey{{Name: "dept", Type: catalog.TypeInteger, Expr: column(0, "dept", catalog.TypeInteger)}}
	specs := []AggregateSpec{{Name: "count", Kind: sqlparse.AggregateCount}}

	rows := aggregateRows(t, mustAggregate(t, input, keys, specs))
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3 groups", len(rows))
	}
	if !rows[0][0].IsNull() || rows[0][1].String() != "2" {
		t.Errorf("first group = %s, want NULL with count 2", rows[0])
	}
	if value, _ := rows[1][0].AsInt(); value != 10 {
		t.Errorf("second group key = %s, want 10", rows[1][0])
	}
	if value, _ := rows[2][0].AsInt(); value != 20 {
		t.Errorf("third group key = %s, want 20", rows[2][0])
	}
}

func TestAggregateIgnoresNullArguments(t *testing.T) {
	input := NewFilter(NewScan(employees(t)),
		bin(sqlparse.OpEqual, column(0, "id", catalog.TypeInteger), lit(catalog.Int(7))))

	specs := []AggregateSpec{
		{Name: "count", Kind: sqlparse.AggregateCount},
		{Name: "count", Kind: sqlparse.AggregateCount, Argument: salaryColumn()},
		{Name: "sum", Kind: sqlparse.AggregateSum, Type: catalog.TypeInteger, Argument: salaryColumn()},
		{Name: "avg", Kind: sqlparse.AggregateAvg, Type: catalog.TypeDecimal, Argument: salaryColumn()},
		{Name: "min", Kind: sqlparse.AggregateMin, Type: catalog.TypeInteger, Argument: salaryColumn()},
		{Name: "max", Kind: sqlparse.AggregateMax, Type: catalog.TypeInteger, Argument: salaryColumn()},
	}

	rows := aggregateRows(t, mustAggregate(t, input, nil, specs))
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one global row", len(rows))
	}

	row := rows[0]
	if value, _ := row[0].AsInt(); value != 1 {
		t.Errorf("count(*) = %s, want 1", row[0])
	}
	if value, _ := row[1].AsInt(); value != 0 {
		t.Errorf("count(salary) = %s, want 0", row[1])
	}
	for i := 2; i < len(row); i++ {
		if !row[i].IsNull() {
			t.Errorf("aggregate %d = %s, want NULL", i, row[i])
		}
	}
}

func TestGlobalAggregateEmitsOneRowForEmptyInput(t *testing.T) {
	input := emptyInput(t)

	specs := []AggregateSpec{
		{Name: "count", Kind: sqlparse.AggregateCount},
		{Name: "sum", Kind: sqlparse.AggregateSum, Type: catalog.TypeInteger, Argument: salaryColumn()},
	}

	rows := aggregateRows(t, mustAggregate(t, input, nil, specs))
	if len(rows) != 1 {
		t.Fatalf("rows = %d, want one global row", len(rows))
	}
	if value, _ := rows[0][0].AsInt(); value != 0 {
		t.Errorf("count(*) = %s, want 0", rows[0][0])
	}
	if !rows[0][1].IsNull() {
		t.Errorf("sum = %s, want NULL", rows[0][1])
	}
}

func TestGroupedAggregateEmitsNoRowsForEmptyInput(t *testing.T) {
	input := emptyInput(t)
	keys := []GroupKey{{Name: "dept_id", Type: catalog.TypeInteger, Expr: deptColumn()}}
	specs := []AggregateSpec{{Name: "count", Kind: sqlparse.AggregateCount}}

	rows := aggregateRows(t, mustAggregate(t, input, keys, specs))
	if len(rows) != 0 {
		t.Errorf("rows = %d, want no groups", len(rows))
	}
}

func TestAggregateMinAndMaxText(t *testing.T) {
	keys := []GroupKey{{Name: "dept_id", Type: catalog.TypeInteger, Expr: deptColumn()}}
	specs := []AggregateSpec{
		{Name: "min", Kind: sqlparse.AggregateMin, Type: catalog.TypeText, Argument: nameColumn()},
		{Name: "max", Kind: sqlparse.AggregateMax, Type: catalog.TypeText, Argument: nameColumn()},
	}

	rows := aggregateRows(t, mustAggregate(t, NewScan(employees(t)), keys, specs))
	if len(rows) != 3 {
		t.Fatalf("rows = %d, want 3 groups", len(rows))
	}

	if value, _ := rows[0][1].AsText(); value != "Ada Lovelace" {
		t.Errorf("first group min = %q, want Ada Lovelace", value)
	}
	if value, _ := rows[0][2].AsText(); value != "Margaret Hamilton" {
		t.Errorf("first group max = %q, want Margaret Hamilton", value)
	}
}

func TestAggregateSumOverflowFails(t *testing.T) {
	schema, err := catalog.NewSchema(catalog.ColumnDef{Name: "value", Type: catalog.TypeInteger})
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}
	input := &rowOperator{
		schema: schema,
		rows: []catalog.Row{
			{catalog.Int(1<<63 - 1)},
			{catalog.Int(1)},
		},
	}

	specs := []AggregateSpec{{
		Name:     "sum",
		Kind:     sqlparse.AggregateSum,
		Type:     catalog.TypeInteger,
		Argument: column(0, "value", catalog.TypeInteger),
	}}

	_, err = Collect(context.Background(), mustAggregate(t, input, nil, specs))
	if err == nil {
		t.Fatal("Collect succeeded, want an overflow error")
	}

	var evalErr *eval.Error
	if !errors.As(err, &evalErr) || evalErr.Code != eval.CodeExecutionError {
		t.Errorf("error = %v, want execution_error", err)
	}
}

func TestAggregatePropagatesInputError(t *testing.T) {
	sentinel := errors.New("input failed")
	input := &errorOperator{err: sentinel}

	specs := []AggregateSpec{{Name: "count", Kind: sqlparse.AggregateCount}}
	_, err := Collect(context.Background(), mustAggregate(t, input, nil, specs))
	if !errors.Is(err, sentinel) {
		t.Errorf("error = %v, want %v", err, sentinel)
	}
}

func TestNewAggregateRequiresInput(t *testing.T) {
	if _, err := NewAggregate(nil, nil, nil); err == nil {
		t.Error("NewAggregate(nil) succeeded")
	}
}
