package eval_test

import (
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/validate"
)

func FuzzEvalPredicate(f *testing.F) {
	seeds := []string{
		"count > 1",
		"name = 'Ada'",
		"active AND count > 0",
		"NOT active OR name != 'Grace'",
		"count / 0 = 0",
		"name IS NULL",
		"count + 1 > count",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, predicate string) {
		if len(predicate) > 400 {
			t.Skip()
		}

		tables := fuzzTables(t)
		stmt, err := sqlparse.Parse("SELECT count FROM metrics WHERE " + predicate)
		if err != nil {
			return
		}

		query, err := validate.Resolve(stmt, tables)
		if err != nil {
			return
		}
		if query.Where == nil {
			return
		}

		// Evaluation may return an error for a validly typed expression (division
		// by zero, overflow). The invariant under test is that it never panics.
		_, _ = eval.Eval(query.Where, catalog.Row{
			catalog.Int(7),
			catalog.Text("Ada"),
			catalog.Bool(true),
		})
	})
}

func fuzzTables(t *testing.T) *catalog.Catalog {
	t.Helper()

	schema, err := catalog.NewSchema(
		catalog.ColumnDef{Name: "count", Type: catalog.TypeInteger},
		catalog.ColumnDef{Name: "name", Type: catalog.TypeText},
		catalog.ColumnDef{Name: "active", Type: catalog.TypeBoolean},
	)
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}

	table := &catalog.Table{
		ID:     "metrics",
		Name:   "metrics",
		Schema: schema,
		Rows: []catalog.Row{{
			catalog.Int(7),
			catalog.Text("Ada"),
			catalog.Bool(true),
		}},
	}

	tables := catalog.New()
	if err := tables.Create(table); err != nil {
		t.Fatalf("Create: %v", err)
	}
	return tables
}
