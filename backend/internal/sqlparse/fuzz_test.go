package sqlparse

import (
	"errors"
	"testing"
)

func FuzzParse(f *testing.F) {
	seeds := []string{
		"SELECT * FROM employees",
		"SELECT name, salary FROM employees WHERE salary > 100000 ORDER BY salary DESC LIMIT 3",
		"SELECT department, COUNT(*), SUM(salary) FROM employees GROUP BY department HAVING COUNT(*) > 1",
		"SELECT e.name, d.department FROM employees AS e INNER JOIN departments AS d ON e.department_id = d.id",
		`SELECT "quoted name" FROM "quoted table" -- comment`,
		"SELECT (1 + 2) * -3",
		"SELECT CASE WHEN 1 = 1 THEN 1 ELSE 0 END FROM t",
		"DELETE FROM employees",
		"",
	}

	for _, seed := range seeds {
		f.Add(seed)
	}

	f.Fuzz(func(t *testing.T, src string) {
		// The API rejects SQL longer than 10,000 characters before parsing, so
		// fuzzing beyond that budget tests a path production never takes.
		if len(src) > 10_000 {
			t.Skip()
		}

		stmt, err := Parse(src)
		if err != nil {
			var parseErr *Error
			if !errors.As(err, &parseErr) {
				t.Fatalf("Parse returned %T, want *sqlparse.Error: %v", err, err)
			}
			return
		}
		if stmt == nil {
			t.Fatal("Parse returned a nil statement without an error")
		}
	})
}
