package planner

import (
	"strings"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

func TestBuildAggregatePlanShape(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want []Kind
	}{
		{
			"grouped aggregate with every clause",
			`SELECT dept_id, COUNT(*), SUM(salary)
			 FROM employees
			 WHERE active = TRUE
			 GROUP BY dept_id
			 HAVING COUNT(*) > 1
			 ORDER BY SUM(salary) DESC
			 LIMIT 2`,
			[]Kind{KindLimit, KindProject, KindSort, KindFilter, KindAggregate, KindFilter, KindScan},
		},
		{
			"global aggregate",
			"SELECT COUNT(*) FROM employees",
			[]Kind{KindProject, KindAggregate, KindScan},
		},
		{
			"group by without aggregate",
			"SELECT dept_id FROM employees GROUP BY dept_id",
			[]Kind{KindProject, KindAggregate, KindScan},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := buildPlan(t, test.sql)
			if got := planKinds(plan.Root); !equalKinds(got, test.want) {
				t.Errorf("plan kinds = %v, want %v\n%s", got, test.want, plan.Explain())
			}
		})
	}
}

func TestBuildAggregateExplain(t *testing.T) {
	plan := buildPlan(t,
		"SELECT dept_id, COUNT(*) AS total FROM employees GROUP BY dept_id HAVING COUNT(*) > 1 ORDER BY COUNT(*) DESC")

	want := strings.Join([]string{
		"project dept_id, count AS total",
		"  sort count DESC",
		"    filter (count > 1)",
		"      aggregate dept_id, COUNT(*)",
		"        scan employees",
	}, "\n")

	if got := plan.Explain(); got != want {
		t.Errorf("Explain() =\n%s\nwant\n%s", got, want)
	}
}

func TestBuildAggregateExecutesEndToEnd(t *testing.T) {
	tests := []struct {
		name      string
		sql       string
		wantNames []string
		wantRows  [][]catalog.Value
	}{
		{
			"grouped aggregates ordered by key",
			"SELECT dept_id, COUNT(*), SUM(salary) FROM employees GROUP BY dept_id ORDER BY dept_id",
			[]string{"dept_id", "count", "sum"},
			[][]catalog.Value{
				{catalog.Int(10), catalog.Int(4), catalog.Int(528_000)},
				{catalog.Int(20), catalog.Int(3), catalog.Int(269_000)},
				{catalog.Null(), catalog.Int(1), catalog.Int(109_000)},
			},
		},
		{
			"global aggregate over empty input",
			"SELECT COUNT(*), SUM(salary), AVG(salary), MIN(salary), MAX(salary) FROM employees WHERE salary > 1000000",
			[]string{"count", "sum", "avg", "min", "max"},
			[][]catalog.Value{
				{catalog.Int(0), catalog.Null(), catalog.Null(), catalog.Null(), catalog.Null()},
			},
		},
		{
			"having filters groups",
			"SELECT dept_id, COUNT(*) FROM employees GROUP BY dept_id HAVING COUNT(*) > 2 ORDER BY dept_id",
			[]string{"dept_id", "count"},
			[][]catalog.Value{
				{catalog.Int(10), catalog.Int(4)},
				{catalog.Int(20), catalog.Int(3)},
			},
		},
		{
			"order by an aggregate",
			"SELECT dept_id FROM employees GROUP BY dept_id ORDER BY COUNT(*) DESC, dept_id",
			[]string{"dept_id"},
			[][]catalog.Value{
				{catalog.Int(10)},
				{catalog.Int(20)},
				{catalog.Null()},
			},
		},
		{
			"aggregate aliases and expressions",
			"SELECT dept_id + 10 AS shifted, AVG(salary) AS average FROM employees GROUP BY dept_id ORDER BY dept_id",
			[]string{"shifted", "average"},
			[][]catalog.Value{
				{catalog.Int(20), catalog.Decimal(132_000)},
				{catalog.Int(30), catalog.Decimal(134_500)},
				{catalog.Null(), catalog.Decimal(109_000)},
			},
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			plan := buildPlan(t, test.sql)

			names := plan.Root.Schema().Names()
			if !equalStrings(names, test.wantNames) {
				t.Fatalf("schema names = %v, want %v", names, test.wantNames)
			}

			rows := runPlan(t, plan)
			if len(rows) != len(test.wantRows) {
				t.Fatalf("rows = %d, want %d\n%s", len(rows), len(test.wantRows), plan.Explain())
			}
			for i, want := range test.wantRows {
				for j := range want {
					if !rows[i][j].Equals(want[j]) {
						t.Errorf("row %d column %d = %s, want %s", i, j, rows[i][j], want[j])
					}
				}
			}
		})
	}
}

func TestNewAggregateBuildsSchema(t *testing.T) {
	scan := NewScan(sampleTable(t, "employees"))
	aggregate, err := NewAggregate(scan,
		[]GroupKey{{Name: "dept_id", Type: catalog.TypeInteger}},
		[]AggregateTerm{{Name: "count", Kind: sqlparse.AggregateCount, Type: catalog.TypeInteger}},
	)
	if err != nil {
		t.Fatalf("NewAggregate: %v", err)
	}

	if got := aggregate.Schema().Names(); !equalStrings(got, []string{"dept_id", "count"}) {
		t.Errorf("schema names = %v, want [dept_id count]", got)
	}
	if _, err := NewAggregate(nil, nil, nil); err == nil {
		t.Error("NewAggregate(nil) succeeded, want an error")
	}
}
