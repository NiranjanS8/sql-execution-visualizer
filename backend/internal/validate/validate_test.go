package validate

import (
	"errors"
	"strings"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

func sampleCatalog(t *testing.T) *catalog.Catalog {
	t.Helper()

	registry := catalog.New()
	for _, table := range catalog.SampleTables() {
		if err := registry.Create(table); err != nil {
			t.Fatalf("register %s: %v", table.Name, err)
		}
	}
	return registry
}

func resolve(t *testing.T, sql string) (*Query, error) {
	t.Helper()

	stmt, err := sqlparse.Parse(sql)
	if err != nil {
		t.Fatalf("parse %q: %v", sql, err)
	}
	return Resolve(stmt, sampleCatalog(t))
}

func mustResolve(t *testing.T, sql string) *Query {
	t.Helper()

	query, err := resolve(t, sql)
	if err != nil {
		t.Fatalf("Resolve(%q): %v", sql, err)
	}
	return query
}

func resolveFailure(t *testing.T, sql string) *sqlparse.Error {
	t.Helper()

	_, err := resolve(t, sql)
	if err == nil {
		t.Fatalf("Resolve(%q) succeeded, want an error", sql)
	}

	var sqlErr *sqlparse.Error
	if !errors.As(err, &sqlErr) {
		t.Fatalf("Resolve(%q) error = %T, want *sqlparse.Error", sql, err)
	}
	return sqlErr
}

func outputNames(query *Query) []string {
	names := make([]string, len(query.Output))
	for i, column := range query.Output {
		names[i] = column.Name
	}
	return names
}

func TestResolveSimpleProjection(t *testing.T) {
	query := mustResolve(t, "SELECT name, salary FROM employees")

	if query.Sources[0].Table.Name != "employees" {
		t.Errorf("source = %q, want employees", query.Sources[0].Table.Name)
	}
	if got := outputNames(query); strings.Join(got, ",") != "name,salary" {
		t.Errorf("output names = %v, want name, salary", got)
	}

	first, ok := query.Output[0].Expr.(*sqlparse.ColumnRef)
	if !ok || first.Resolved == nil {
		t.Fatalf("first output is not a resolved column reference")
	}
	if first.Resolved.Index != 1 {
		t.Errorf("name index = %d, want 1", first.Resolved.Index)
	}
	if first.Resolved.Column.Type != catalog.TypeText {
		t.Errorf("name type = %v, want text", first.Resolved.Column.Type)
	}

	second := query.Output[1].Expr.(*sqlparse.ColumnRef)
	if second.Resolved.Index != 2 {
		t.Errorf("salary index = %d, want 2", second.Resolved.Index)
	}
	if query.Output[0].Type != catalog.TypeText || query.Output[1].Type != catalog.TypeInteger {
		t.Errorf("output types = %s, %s, want text, integer", query.Output[0].Type, query.Output[1].Type)
	}
}

func TestResolveStarExpandsInSchemaOrder(t *testing.T) {
	query := mustResolve(t, "SELECT * FROM employees")

	want := "id,name,salary,dept_id,active"
	if got := strings.Join(outputNames(query), ","); got != want {
		t.Errorf("output names = %s, want %s", got, want)
	}

	for index, column := range query.Output {
		ref, ok := column.Expr.(*sqlparse.ColumnRef)
		if !ok || ref.Resolved == nil {
			t.Fatalf("output %d is not a resolved column reference", index)
		}
		if ref.Resolved.Index != index {
			t.Errorf("output %d index = %d, want %d", index, ref.Resolved.Index, index)
		}
	}

	wantTypes := []catalog.Type{
		catalog.TypeInteger,
		catalog.TypeText,
		catalog.TypeInteger,
		catalog.TypeInteger,
		catalog.TypeBoolean,
	}
	for index, want := range wantTypes {
		if query.Output[index].Type != want {
			t.Errorf("output %d type = %s, want %s", index, query.Output[index].Type, want)
		}
	}
}

func TestResolveQualifiedStar(t *testing.T) {
	query := mustResolve(t, "SELECT e.* FROM employees e")

	if len(query.Output) != 5 {
		t.Fatalf("output = %d, want 5", len(query.Output))
	}
	ref := query.Output[0].Expr.(*sqlparse.ColumnRef)
	if ref.Table != "e" {
		t.Errorf("wildcard qualifier = %q, want e", ref.Table)
	}
}

func TestResolveAliasAndOrdering(t *testing.T) {
	query := mustResolve(t, `
		SELECT e.name AS employee
		FROM employees AS e
		WHERE e.active = TRUE
		ORDER BY e.salary DESC
	`)

	if query.Sources[0].Alias != "e" {
		t.Errorf("alias = %q, want e", query.Sources[0].Alias)
	}
	if query.Output[0].Name != "employee" {
		t.Errorf("output name = %q, want employee", query.Output[0].Name)
	}

	where := query.Where.(*sqlparse.Binary)
	ref := where.Left.(*sqlparse.ColumnRef)
	if ref.Resolved == nil || ref.Resolved.Index != 4 {
		t.Errorf("active index = %v, want 4", ref.Resolved)
	}

	if len(query.OrderBy) != 1 || !query.OrderBy[0].Desc {
		t.Fatalf("order by = %+v, want one descending term", query.OrderBy)
	}
	ordered := query.OrderBy[0].Expr.(*sqlparse.ColumnRef)
	if ordered.Resolved == nil || ordered.Resolved.Index != 2 {
		t.Errorf("salary index = %v, want 2", ordered.Resolved)
	}
}

func TestResolveImplicitAlias(t *testing.T) {
	query := mustResolve(t, "SELECT name employee FROM employees")

	if query.Output[0].Name != "employee" {
		t.Errorf("output name = %q, want employee", query.Output[0].Name)
	}
}

func TestResolveDefaultOutputNames(t *testing.T) {
	query := mustResolve(t, "SELECT name, salary + 1 FROM employees")

	want := "name,expr_2"
	if got := strings.Join(outputNames(query), ","); got != want {
		t.Errorf("output names = %s, want %s", got, want)
	}
}

func TestResolveCaseInsensitiveIdentifiers(t *testing.T) {
	query := mustResolve(t, "SELECT NAME FROM EMPLOYEES")

	if query.Output[0].Name != "name" {
		t.Errorf("output name = %q, want the canonical name", query.Output[0].Name)
	}
}

func TestResolveQualifiedByTableName(t *testing.T) {
	query := mustResolve(t, "SELECT employees.name FROM employees")

	if query.Output[0].Name != "name" {
		t.Errorf("output name = %q, want name", query.Output[0].Name)
	}
}

func TestResolveDuplicateOutputNamesAllowed(t *testing.T) {
	query := mustResolve(t, "SELECT id, id FROM employees")

	if len(query.Output) != 2 {
		t.Fatalf("output = %d, want 2", len(query.Output))
	}
	if query.Output[0].Name != "id" || query.Output[1].Name != "id" {
		t.Errorf("output names = %v, want two id columns", outputNames(query))
	}
}

func TestResolveUnknownTable(t *testing.T) {
	err := resolveFailure(t, "SELECT * FROM nope")

	if err.Code != sqlparse.CodeUnknownTable {
		t.Errorf("code = %q, want unknown_table", err.Code)
	}
	if !strings.Contains(err.Message, `Table "nope" does not exist`) {
		t.Errorf("message = %q, want it to name the table", err.Message)
	}
	if !strings.Contains(err.Message, "Available tables: departments, employees") {
		t.Errorf("message = %q, want the available tables", err.Message)
	}
	if err.Line != 1 || err.Column != 15 {
		t.Errorf("position = %d:%d, want 1:15", err.Line, err.Column)
	}
}

func TestResolveUnknownColumn(t *testing.T) {
	err := resolveFailure(t, "SELECT nope FROM employees")

	if err.Code != sqlparse.CodeUnknownColumn {
		t.Errorf("code = %q, want unknown_column", err.Code)
	}
	if !strings.Contains(err.Message, `Column "nope" does not exist in table "employees"`) {
		t.Errorf("message = %q, want it to name the column and table", err.Message)
	}
	if !strings.Contains(err.Message, "Available columns: id, name, salary, dept_id, active") {
		t.Errorf("message = %q, want the available columns", err.Message)
	}
	if err.Line != 1 || err.Column != 8 {
		t.Errorf("position = %d:%d, want 1:8", err.Line, err.Column)
	}
}

func TestResolveUnknownQualifiedColumn(t *testing.T) {
	err := resolveFailure(t, "SELECT e.nope FROM employees e")

	if err.Code != sqlparse.CodeUnknownColumn {
		t.Errorf("code = %q, want unknown_column", err.Code)
	}
	if !strings.Contains(err.Message, `Column "nope" does not exist in table "e"`) {
		t.Errorf("message = %q, want it to name the alias", err.Message)
	}
}

func TestResolveUnknownQualifier(t *testing.T) {
	err := resolveFailure(t, "SELECT x.name FROM employees e")

	if err.Code != sqlparse.CodeUnknownTable {
		t.Errorf("code = %q, want unknown_table", err.Code)
	}
	if !strings.Contains(err.Message, `Table or alias "x" is not in this query`) {
		t.Errorf("message = %q, want it to name the qualifier", err.Message)
	}
	if !strings.Contains(err.Message, "Available names: e") {
		t.Errorf("message = %q, want the available qualifiers", err.Message)
	}
}

func TestResolveAliasHidesTableName(t *testing.T) {
	err := resolveFailure(t, "SELECT employees.name FROM employees e")

	if err.Code != sqlparse.CodeUnknownTable {
		t.Errorf("code = %q, want unknown_table", err.Code)
	}
}

func TestResolveDetectsAmbiguousColumn(t *testing.T) {
	registry := sampleCatalog(t)
	employees, _ := registry.Lookup("employees")
	departments, _ := registry.Lookup("departments")

	sources := []Source{
		{Table: employees},
		{Table: departments},
	}
	ref := &sqlparse.ColumnRef{Name: "name", Pos: sqlparse.Position{Line: 1, Column: 8}}

	_, err := bindColumn(sources, ref)
	if err == nil {
		t.Fatal("expected an ambiguity error")
	}

	var sqlErr *sqlparse.Error
	if !errors.As(err, &sqlErr) {
		t.Fatalf("error = %T, want *sqlparse.Error", err)
	}
	if sqlErr.Code != sqlparse.CodeAmbiguousColumn {
		t.Errorf("code = %q, want ambiguous_column", sqlErr.Code)
	}
	if !strings.Contains(sqlErr.Message, "qualify it with one of: employees, departments") {
		t.Errorf("message = %q, want both qualifiers", sqlErr.Message)
	}
}

func TestResolveUniqueColumnAcrossSources(t *testing.T) {
	registry := sampleCatalog(t)
	employees, _ := registry.Lookup("employees")
	departments, _ := registry.Lookup("departments")

	sources := []Source{
		{Table: employees},
		{Table: departments},
	}
	ref := &sqlparse.ColumnRef{Name: "salary", Pos: sqlparse.Position{Line: 1, Column: 8}}

	resolved, err := bindColumn(sources, ref)
	if err != nil {
		t.Fatalf("bindColumn: %v", err)
	}
	if resolved.Source.Name != "employees" || resolved.Index != 2 {
		t.Errorf("resolved = %+v, want employees.salary at index 2", resolved)
	}
}

func TestResolveOrderByPositionRejected(t *testing.T) {
	err := resolveFailure(t, "SELECT name FROM employees ORDER BY 1")

	if err.Code != sqlparse.CodeUnsupportedSyntax {
		t.Errorf("code = %q, want unsupported_syntax", err.Code)
	}
	if !strings.Contains(err.Message, "ORDER BY by position") {
		t.Errorf("message = %q, want it to explain the limitation", err.Message)
	}
}

func TestResolveOrderByOutputAliasRejected(t *testing.T) {
	err := resolveFailure(t, "SELECT salary AS pay FROM employees ORDER BY pay")

	if err.Code != sqlparse.CodeUnsupportedSyntax {
		t.Errorf("code = %q, want unsupported_syntax", err.Code)
	}
	if !strings.Contains(err.Message, `output alias "pay"`) {
		t.Errorf("message = %q, want it to name the alias", err.Message)
	}
}

func TestResolveOrderByExpression(t *testing.T) {
	query := mustResolve(t, "SELECT name FROM employees ORDER BY salary + 1 DESC")

	if len(query.OrderBy) != 1 || !query.OrderBy[0].Desc {
		t.Fatalf("order by = %+v, want one descending term", query.OrderBy)
	}
	sum := query.OrderBy[0].Expr.(*sqlparse.Binary)
	ref := sum.Left.(*sqlparse.ColumnRef)
	if ref.Resolved == nil || ref.Resolved.Index != 2 {
		t.Errorf("salary index = %v, want 2", ref.Resolved)
	}
}

func TestResolveLimit(t *testing.T) {
	query := mustResolve(t, "SELECT * FROM employees LIMIT 0")

	if query.Limit == nil || *query.Limit != 0 {
		t.Errorf("limit = %v, want 0", query.Limit)
	}

	unlimited := mustResolve(t, "SELECT * FROM employees")
	if unlimited.Limit != nil {
		t.Errorf("limit = %v, want nil", unlimited.Limit)
	}
}

func TestResolveWhereResolvesEveryReference(t *testing.T) {
	query := mustResolve(t, `
		SELECT * FROM employees
		WHERE salary > 100 AND (active = FALSE OR dept_id IS NULL)
	`)

	refs := collectRefs(query.Where)
	if len(refs) != 3 {
		t.Fatalf("references = %d, want 3", len(refs))
	}
	for _, ref := range refs {
		if ref.Resolved == nil {
			t.Errorf("column %q was not resolved", ref.Name)
		}
	}
}

func TestResolveMissingWhereAndOrderBy(t *testing.T) {
	query := mustResolve(t, "SELECT name FROM employees")

	if query.Where != nil {
		t.Errorf("where = %v, want nil", query.Where)
	}
	if query.OrderBy != nil {
		t.Errorf("order by = %v, want nil", query.OrderBy)
	}
}

func TestResolveInfersOutputTypes(t *testing.T) {
	query := mustResolve(t, `SELECT name, salary, salary + 0.5, active, NULL, name = 'x' FROM employees`)

	want := []catalog.Type{
		catalog.TypeText,
		catalog.TypeInteger,
		catalog.TypeDecimal,
		catalog.TypeBoolean,
		catalog.TypeNull,
		catalog.TypeBoolean,
	}
	if len(query.Output) != len(want) {
		t.Fatalf("output = %d, want %d", len(query.Output), len(want))
	}
	for index, expected := range want {
		if query.Output[index].Type != expected {
			t.Errorf("output %d type = %s, want %s", index, query.Output[index].Type, expected)
		}
	}
}

func TestResolveRejectsTypeErrors(t *testing.T) {
	tests := []struct {
		name string
		sql  string
		want string
	}{
		{"text arithmetic", "SELECT name + 1 FROM employees", "requires numeric operands, found text on the left"},
		{"not integer", "SELECT NOT salary FROM employees", "NOT requires a boolean operand"},
		{"where integer", "SELECT * FROM employees WHERE salary", "WHERE requires a boolean predicate, found integer"},
		{"where text", "SELECT * FROM employees WHERE name", "WHERE requires a boolean predicate, found text"},
		{"order by text arithmetic", "SELECT name FROM employees ORDER BY name + 1", "requires numeric operands"},
		{"compare text with integer", "SELECT name = 1 FROM employees", "Cannot compare text with integer"},
		{"boolean ordering", "SELECT active < TRUE FROM employees", "no boolean ordering"},
		{"order by boolean", "SELECT name FROM employees ORDER BY active", "booleans have no ordering"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			err := typeFailure(t, test.sql)
			if err.Code != eval.CodeTypeError {
				t.Errorf("code = %q, want type_error", err.Code)
			}
			if !strings.Contains(err.Message, test.want) {
				t.Errorf("message = %q, want it to contain %q", err.Message, test.want)
			}
		})
	}
}

func TestResolveAcceptsNullPredicate(t *testing.T) {
	query := mustResolve(t, "SELECT name FROM employees WHERE NULL")

	if query.Where == nil {
		t.Fatal("where = nil, want the NULL literal")
	}
}

func typeFailure(t *testing.T, sql string) *eval.Error {
	t.Helper()

	_, err := resolve(t, sql)
	if err == nil {
		t.Fatalf("Resolve(%q) succeeded, want an error", sql)
	}

	var evalErr *eval.Error
	if !errors.As(err, &evalErr) {
		t.Fatalf("Resolve(%q) error = %T, want *eval.Error", sql, err)
	}
	return evalErr
}

func collectRefs(expr sqlparse.Expression) []*sqlparse.ColumnRef {
	switch node := expr.(type) {
	case *sqlparse.ColumnRef:
		return []*sqlparse.ColumnRef{node}
	case *sqlparse.Unary:
		return collectRefs(node.Operand)
	case *sqlparse.Binary:
		return append(collectRefs(node.Left), collectRefs(node.Right)...)
	case *sqlparse.IsNull:
		return collectRefs(node.Operand)
	default:
		return nil
	}
}

func TestResolveJoinAssignsAbsoluteOffsets(t *testing.T) {
	query := mustResolve(t, `
		SELECT e.name, d.name
		FROM employees e
		JOIN departments d ON e.dept_id = d.id
	`)

	if len(query.Sources) != 2 {
		t.Fatalf("sources = %d, want 2", len(query.Sources))
	}
	if query.Sources[0].Offset != 0 {
		t.Errorf("left offset = %d, want 0", query.Sources[0].Offset)
	}
	if query.Sources[1].Offset != 5 {
		t.Errorf("right offset = %d, want 5", query.Sources[1].Offset)
	}
	if query.From.Kind != FromJoin {
		t.Fatalf("FROM kind = %q, want join", query.From.Kind)
	}

	left := query.Output[0].Expr.(*sqlparse.ColumnRef)
	right := query.Output[1].Expr.(*sqlparse.ColumnRef)
	if left.Resolved.Index != 1 {
		t.Errorf("e.name index = %d, want 1", left.Resolved.Index)
	}
	if right.Resolved.Index != 6 {
		t.Errorf("d.name index = %d, want 6", right.Resolved.Index)
	}
}

func TestResolveJoinQualifiesDuplicateNames(t *testing.T) {
	query := mustResolve(t, `
		SELECT e.id, d.id
		FROM employees e JOIN departments d ON e.dept_id = d.id
	`)

	left := query.Output[0].Expr.(*sqlparse.ColumnRef)
	right := query.Output[1].Expr.(*sqlparse.ColumnRef)
	if left.Resolved.Index != 0 || right.Resolved.Index != 5 {
		t.Errorf("indexes = %d, %d, want 0, 5", left.Resolved.Index, right.Resolved.Index)
	}
}

func TestResolveJoinUnqualifiedDuplicateNameIsAmbiguous(t *testing.T) {
	err := resolveFailure(t, `
		SELECT id FROM employees e JOIN departments d ON e.dept_id = d.id
	`)

	if err.Code != sqlparse.CodeAmbiguousColumn {
		t.Errorf("code = %q, want ambiguous_column", err.Code)
	}
	if !strings.Contains(err.Message, "e, d") {
		t.Errorf("message = %q, want both qualifiers", err.Message)
	}
}

func TestResolveJoinBindsOnAgainstJoinedSources(t *testing.T) {
	query := mustResolve(t, `
		SELECT e.name FROM employees e JOIN departments d ON e.dept_id = d.id
	`)

	on, ok := query.From.On.(*sqlparse.Binary)
	if !ok {
		t.Fatalf("ON = %T, want *Binary", query.From.On)
	}
	left := on.Left.(*sqlparse.ColumnRef)
	right := on.Right.(*sqlparse.ColumnRef)
	if left.Resolved.Index != 3 {
		t.Errorf("e.dept_id index = %d, want 3", left.Resolved.Index)
	}
	if right.Resolved.Index != 5 {
		t.Errorf("d.id index = %d, want 5", right.Resolved.Index)
	}
}

func TestResolveJoinRejectsUnknownOnColumn(t *testing.T) {
	err := resolveFailure(t, `
		SELECT * FROM employees e JOIN departments d ON e.dept_id = d.nope
	`)

	if err.Code != sqlparse.CodeUnknownColumn {
		t.Errorf("code = %q, want unknown_column", err.Code)
	}
}

func TestResolveJoinRejectsNonBooleanOn(t *testing.T) {
	err := typeFailure(t, `SELECT * FROM employees e JOIN departments d ON e.id`)

	if !strings.Contains(err.Message, "ON requires a boolean predicate") {
		t.Errorf("message = %q, want it to name the ON clause", err.Message)
	}
}

func TestResolveJoinRejectsDuplicateAlias(t *testing.T) {
	err := resolveFailure(t, `
		SELECT * FROM employees e JOIN departments e ON e.dept_id = e.id
	`)

	if err.Code != sqlparse.CodeDuplicateAlias {
		t.Errorf("code = %q, want duplicate_alias", err.Code)
	}
	if !strings.Contains(err.Message, `"e" is used more than once`) {
		t.Errorf("message = %q, want it to name the alias", err.Message)
	}
}

func TestResolveJoinRejectsDuplicateTableName(t *testing.T) {
	err := resolveFailure(t, `
		SELECT * FROM employees JOIN employees ON employees.id = employees.id
	`)

	if err.Code != sqlparse.CodeDuplicateAlias {
		t.Errorf("code = %q, want duplicate_alias", err.Code)
	}
}

func TestResolveLeftJoinMarksRightColumnsNullable(t *testing.T) {
	query := mustResolve(t, `
		SELECT e.name, d.name
		FROM employees e LEFT JOIN departments d ON e.dept_id = d.id
	`)

	if query.From.Kind != FromJoin || query.From.JoinKind != sqlparse.JoinLeft {
		t.Fatalf("FROM = %+v, want a LEFT join", query.From)
	}
	if query.From.Schema.Len() != 9 {
		t.Fatalf("join schema width = %d, want 9", query.From.Schema.Len())
	}
	for position := 5; position < 9; position++ {
		if got := query.From.Schema.ColumnAt(position).Nullability; got != catalog.NullabilityNullable {
			t.Errorf("right column %d nullability = %q, want nullable", position, got)
		}
	}
}

func TestResolveStarOverJoinKeepsDuplicateNames(t *testing.T) {
	query := mustResolve(t, `
		SELECT * FROM employees e JOIN departments d ON e.dept_id = d.id
	`)

	want := "id,name,salary,dept_id,active,id,name,headcount,budget"
	if got := strings.Join(outputNames(query), ","); got != want {
		t.Errorf("output names = %s, want %s", got, want)
	}
}

func TestResolveQualifiedStarOverJoin(t *testing.T) {
	query := mustResolve(t, `
		SELECT e.*, d.name FROM employees e JOIN departments d ON e.dept_id = d.id
	`)

	if len(query.Output) != 6 {
		t.Fatalf("output = %d, want 6", len(query.Output))
	}
	if query.Output[5].Name != "name" {
		t.Errorf("last output = %q, want name", query.Output[5].Name)
	}
	ref := query.Output[5].Expr.(*sqlparse.ColumnRef)
	if ref.Resolved.Index != 6 {
		t.Errorf("d.name index = %d, want 6", ref.Resolved.Index)
	}
}

func TestResolveJoinCannotReferenceLaterTable(t *testing.T) {
	err := resolveFailure(t, `
		SELECT * FROM employees e
		JOIN departments d ON e.dept_id = d.id AND c.id = 1
		JOIN departments c ON d.id = c.id
	`)

	if err.Code != sqlparse.CodeUnknownTable {
		t.Errorf("code = %q, want unknown_table", err.Code)
	}
	if !strings.Contains(err.Message, `"c"`) {
		t.Errorf("message = %q, want it to name the unknown qualifier", err.Message)
	}
}
