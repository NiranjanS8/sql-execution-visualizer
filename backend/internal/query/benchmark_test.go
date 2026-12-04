package query

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/metrics"
)

// benchmarkTables builds the same deterministic catalog for every measured run.
// Setup is excluded from the reported time by b.ResetTimer.
func benchmarkTables(b *testing.B, employeeCount int) *catalog.Catalog {
	b.Helper()

	employeeSchema, err := catalog.NewSchema(
		catalog.ColumnDef{Name: "id", Type: catalog.TypeInteger},
		catalog.ColumnDef{Name: "name", Type: catalog.TypeText},
		catalog.ColumnDef{Name: "department_id", Type: catalog.TypeInteger},
		catalog.ColumnDef{Name: "salary", Type: catalog.TypeInteger},
		catalog.ColumnDef{Name: "active", Type: catalog.TypeBoolean},
	)
	if err != nil {
		b.Fatalf("employee schema: %v", err)
	}

	employees := make([]catalog.Row, employeeCount)
	for i := range employees {
		employees[i] = catalog.Row{
			catalog.Int(int64(i + 1)),
			catalog.Text(fmt.Sprintf("employee_%d", i+1)),
			catalog.Int(int64(i%50 + 1)),
			catalog.Int(int64(40_000 + (i*7_919)%120_000)),
			catalog.Bool(i%3 != 0),
		}
	}

	departmentSchema, err := catalog.NewSchema(
		catalog.ColumnDef{Name: "id", Type: catalog.TypeInteger},
		catalog.ColumnDef{Name: "department", Type: catalog.TypeText},
	)
	if err != nil {
		b.Fatalf("department schema: %v", err)
	}

	departments := make([]catalog.Row, 50)
	for i := range departments {
		departments[i] = catalog.Row{
			catalog.Int(int64(i + 1)),
			catalog.Text(fmt.Sprintf("department_%02d", i+1)),
		}
	}

	tables := catalog.New()
	if err := tables.Create(&catalog.Table{
		ID:     "employees",
		Name:   "employees",
		Schema: employeeSchema,
		Rows:   employees,
	}); err != nil {
		b.Fatalf("create employees: %v", err)
	}
	if err := tables.Create(&catalog.Table{
		ID:     "departments",
		Name:   "departments",
		Schema: departmentSchema,
		Rows:   departments,
	}); err != nil {
		b.Fatalf("create departments: %v", err)
	}

	return tables
}

func benchmarkRunner() *Runner {
	return NewRunner(Limits{
		MaxSQLLength: 10_000,
		Timeout:      30 * time.Second,
		MaxRows:      1_000,
		Samples:      metrics.DefaultOptions(),
	})
}

func BenchmarkPipeline(b *testing.B) {
	cases := []struct {
		name string
		sql  string
	}{
		{
			name: "filter_sort_project",
			sql:  "SELECT id, name, salary FROM employees WHERE salary > 80000 ORDER BY salary DESC, id LIMIT 100",
		},
		{
			name: "aggregate_grouped",
			sql:  "SELECT department_id, COUNT(*) AS total, SUM(salary) AS payroll, AVG(salary) AS average FROM employees GROUP BY department_id",
		},
		{
			name: "join_filter_sort",
			sql:  "SELECT e.name, d.department FROM employees e INNER JOIN departments d ON e.department_id = d.id WHERE e.salary > 100000 ORDER BY e.name LIMIT 100",
		},
	}

	for _, benchmark := range cases {
		b.Run(benchmark.name, func(b *testing.B) {
			tables := benchmarkTables(b, 10_000)
			runner := benchmarkRunner()

			b.ReportAllocs()
			b.ResetTimer()

			for i := 0; i < b.N; i++ {
				if _, err := runner.Execute(context.Background(), benchmark.sql, tables); err != nil {
					b.Fatalf("Execute: %v", err)
				}
			}
		})
	}
}

func BenchmarkLargeScanAggregate(b *testing.B) {
	tables := benchmarkTables(b, 100_000)
	runner := benchmarkRunner()

	b.ReportAllocs()
	b.ResetTimer()

	for i := 0; i < b.N; i++ {
		if _, err := runner.Execute(context.Background(), "SELECT COUNT(*) AS total FROM employees", tables); err != nil {
			b.Fatalf("Execute: %v", err)
		}
	}
}
