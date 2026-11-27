package validate

import (
	"strings"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

func TestResolveGroupedAggregates(t *testing.T) {
	query := mustResolve(t, `
		SELECT dept_id, COUNT(*), SUM(salary), AVG(salary), MIN(name), MAX(salary)
		FROM employees
		GROUP BY dept_id
	`)

	if query.Aggregation == nil {
		t.Fatal("query has no aggregation")
	}
	if len(query.Aggregation.GroupBy) != 1 {
		t.Fatalf("group keys = %d, want 1", len(query.Aggregation.GroupBy))
	}
	key := query.Aggregation.GroupBy[0]
	if key.Name != "dept_id" || key.Type != catalog.TypeInteger {
		t.Errorf("group key = %s %s, want integer dept_id", key.Type, key.Name)
	}

	wantKinds := []sqlparse.AggregateKind{
		sqlparse.AggregateCount,
		sqlparse.AggregateSum,
		sqlparse.AggregateAvg,
		sqlparse.AggregateMin,
		sqlparse.AggregateMax,
	}
	if len(query.Aggregation.Aggregates) != len(wantKinds) {
		t.Fatalf("aggregates = %d, want %d", len(query.Aggregation.Aggregates), len(wantKinds))
	}
	for i, want := range wantKinds {
		if query.Aggregation.Aggregates[i].Kind != want {
			t.Errorf("aggregate %d kind = %q, want %q", i, query.Aggregation.Aggregates[i].Kind, want)
		}
	}

	wantNames := "dept_id,count,sum,avg,min,max"
	if got := strings.Join(outputNames(query), ","); got != wantNames {
		t.Errorf("output names = %s, want %s", got, wantNames)
	}

	wantTypes := []catalog.Type{
		catalog.TypeInteger,
		catalog.TypeInteger,
		catalog.TypeInteger,
		catalog.TypeDecimal,
		catalog.TypeText,
		catalog.TypeInteger,
	}
	for i, want := range wantTypes {
		if query.Output[i].Type != want {
			t.Errorf("output %d type = %s, want %s", i, query.Output[i].Type, want)
		}
		ref, ok := query.Output[i].Expr.(*sqlparse.ColumnRef)
		if !ok || ref.Resolved == nil {
			t.Fatalf("output %d is not a rewritten column reference", i)
		}
		if ref.Resolved.Index != i {
			t.Errorf("output %d index = %d, want %d", i, ref.Resolved.Index, i)
		}
	}
}

func TestResolveGlobalAggregate(t *testing.T) {
	query := mustResolve(t, "SELECT COUNT(*), SUM(salary) FROM employees")

	if query.Aggregation == nil {
		t.Fatal("query has no aggregation")
	}
	if len(query.Aggregation.GroupBy) != 0 {
		t.Errorf("group keys = %d, want a global aggregate", len(query.Aggregation.GroupBy))
	}
	if len(query.Aggregation.Aggregates) != 2 {
		t.Errorf("aggregates = %d, want 2", len(query.Aggregation.Aggregates))
	}
	if query.Output[0].Expr.(*sqlparse.ColumnRef).Resolved.Index != 0 {
		t.Error("first aggregate should reference row position 0")
	}
}

func TestResolveAggregateDeduplicates(t *testing.T) {
	query := mustResolve(t, `
		SELECT dept_id, COUNT(*)
		FROM employees
		GROUP BY dept_id
		HAVING COUNT(*) > 1
		ORDER BY COUNT(*)
	`)

	if len(query.Aggregation.Aggregates) != 1 {
		t.Fatalf("aggregates = %d, want COUNT(*) deduplicated to one", len(query.Aggregation.Aggregates))
	}

	having := query.Aggregation.Having.(*sqlparse.Binary)
	left := having.Left.(*sqlparse.ColumnRef)
	if left.Resolved.Index != 1 {
		t.Errorf("HAVING COUNT(*) index = %d, want 1", left.Resolved.Index)
	}
	order := query.OrderBy[0].Expr.(*sqlparse.ColumnRef)
	if order.Resolved.Index != 1 {
		t.Errorf("ORDER BY COUNT(*) index = %d, want 1", order.Resolved.Index)
	}
}

func TestResolveGroupKeyExpression(t *testing.T) {
	query := mustResolve(t, "SELECT salary + 1 FROM employees GROUP BY salary + 1")

	if len(query.Aggregation.GroupBy) != 1 {
		t.Fatalf("group keys = %d, want 1", len(query.Aggregation.GroupBy))
	}
	if _, ok := query.Aggregation.GroupBy[0].Expr.(*sqlparse.Binary); !ok {
		t.Errorf("group key = %T, want an expression", query.Aggregation.GroupBy[0].Expr)
	}
	ref, ok := query.Output[0].Expr.(*sqlparse.ColumnRef)
	if !ok || ref.Resolved.Index != 0 {
		t.Errorf("output = %#v, want a reference to the group key", query.Output[0].Expr)
	}
}

func TestResolveGroupedColumnExpression(t *testing.T) {
	query := mustResolve(t, "SELECT dept_id + 1 AS next_dept FROM employees GROUP BY dept_id")

	if query.Output[0].Name != "next_dept" {
		t.Errorf("output name = %q, want next_dept", query.Output[0].Name)
	}
	expr, ok := query.Output[0].Expr.(*sqlparse.Binary)
	if !ok {
		t.Fatalf("output = %T, want a binary expression", query.Output[0].Expr)
	}
	left, ok := expr.Left.(*sqlparse.ColumnRef)
	if !ok || left.Resolved.Index != 0 {
		t.Errorf("left side = %#v, want a reference to the group key", expr.Left)
	}
}

func TestResolveAggregateTypeErrors(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{"sum boolean", "SELECT SUM(active) FROM employees", "SUM requires an integer or decimal argument"},
		{"avg text", "SELECT AVG(name) FROM employees", "AVG requires an integer or decimal argument"},
		{"min boolean", "SELECT MIN(active) FROM employees", "MIN requires an integer, decimal, or text argument"},
		{"sum null", "SELECT SUM(NULL) FROM employees", "SUM requires an integer or decimal argument"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := resolveFailure(t, test.sql)
			if err.Code != sqlparse.CodeInvalidAggregate {
				t.Errorf("code = %q, want invalid_aggregate", err.Code)
			}
			if !strings.Contains(err.Message, test.want) {
				t.Errorf("message = %q, want it to contain %q", err.Message, test.want)
			}
		})
	}
}

func TestResolveInvalidGrouping(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{"ungrouped column", "SELECT name, COUNT(*) FROM employees", `Column "name" must appear in GROUP BY`},
		{"ungrouped in having", "SELECT dept_id FROM employees GROUP BY dept_id HAVING name = 'x'", `Column "name" must appear in GROUP BY`},
		{"ungrouped in order by", "SELECT dept_id FROM employees GROUP BY dept_id ORDER BY name", `Column "name" must appear in GROUP BY`},
		{"different group expression", "SELECT salary FROM employees GROUP BY salary + 1", `Column "salary" must appear in GROUP BY`},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := resolveFailure(t, test.sql)
			if err.Code != sqlparse.CodeInvalidGrouping {
				t.Errorf("code = %q, want invalid_grouping", err.Code)
			}
			if !strings.Contains(err.Message, test.want) {
				t.Errorf("message = %q, want it to contain %q", err.Message, test.want)
			}
		})
	}
}

func TestResolveRejectsAggregateMisuse(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{"where", "SELECT dept_id FROM employees WHERE COUNT(*) > 1", "not allowed in WHERE"},
		{"on", "SELECT e.id FROM employees e JOIN departments d ON COUNT(*) > 1", "not allowed in ON"},
		{"group by", "SELECT COUNT(*) FROM employees GROUP BY COUNT(*)", "not allowed in GROUP BY"},
		{"nested", "SELECT SUM(COUNT(*)) FROM employees", "cannot be nested"},
		{"select star", "SELECT * FROM employees GROUP BY dept_id", "SELECT * is not supported"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := resolveFailure(t, test.sql)
			if err.Code != sqlparse.CodeInvalidAggregate && err.Code != sqlparse.CodeUnsupportedSyntax {
				t.Errorf("code = %q, want invalid_aggregate or unsupported_syntax", err.Code)
			}
			if !strings.Contains(err.Message, test.want) {
				t.Errorf("message = %q, want it to contain %q", err.Message, test.want)
			}
		})
	}
}

func TestResolveAggregateOutputAlias(t *testing.T) {
	query := mustResolve(t, "SELECT COUNT(*) AS total FROM employees")

	if query.Output[0].Name != "total" {
		t.Errorf("output name = %q, want total", query.Output[0].Name)
	}
}
