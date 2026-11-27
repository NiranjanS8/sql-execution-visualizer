// Package planner turns a validated query into a logical plan and the operator
// chain that runs it.
//
// The plan is data: each node names its kind, its inputs, and the configuration
// the executor needs. It is deliberately independent of JSON, React Flow, and
// the HTTP layer. Phase 7 instruments the plan in internal/metrics; Phase 9 maps
// plan nodes to graph nodes.
//
// The planner never re-parses or re-resolves SQL. It consumes a
// *validate.Query, whose expressions are already bound and type-checked.
package planner

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

// Kind names a logical operator.
type Kind string

const (
	KindScan      Kind = "scan"
	KindJoin      Kind = "join"
	KindFilter    Kind = "filter"
	KindAggregate Kind = "aggregate"
	KindSort      Kind = "sort"
	KindProject   Kind = "project"
	KindLimit     Kind = "limit"
)

// Node is one logical operator. Schema is the shape of the rows the node emits,
// and Children lists its inputs in data-flow order.
type Node interface {
	Kind() Kind
	Children() []Node
	Schema() catalog.Schema
	Describe() string
}

// Scan reads every row of a table.
type Scan struct {
	Table *catalog.Table
}

func NewScan(table *catalog.Table) *Scan { return &Scan{Table: table} }

func (n *Scan) Kind() Kind             { return KindScan }
func (n *Scan) Children() []Node       { return nil }
func (n *Scan) Schema() catalog.Schema { return n.Table.Schema }
func (n *Scan) Describe() string       { return n.Table.Name }

// Join combines two inputs with an INNER or LEFT join. Predicate is the bound ON
// expression, and the output schema concatenates the left and right schemas.
type Join struct {
	Left      Node
	Right     Node
	JoinKind  sqlparse.JoinKind
	Predicate sqlparse.Expression

	schema catalog.Schema
}

func NewJoin(
	left, right Node,
	kind sqlparse.JoinKind,
	predicate sqlparse.Expression,
) (*Join, error) {
	if left == nil || right == nil {
		return nil, fmt.Errorf("planner: join requires two inputs")
	}
	if kind != sqlparse.JoinInner && kind != sqlparse.JoinLeft {
		return nil, fmt.Errorf("planner: unsupported join kind %q", kind)
	}
	if predicate == nil {
		return nil, fmt.Errorf("planner: join has no predicate")
	}

	schema, err := catalog.JoinSchema(left.Schema(), right.Schema(), kind == sqlparse.JoinLeft)
	if err != nil {
		return nil, fmt.Errorf("planner: join schema: %w", err)
	}

	return &Join{Left: left, Right: right, JoinKind: kind, Predicate: predicate, schema: schema}, nil
}

func (n *Join) Kind() Kind             { return KindJoin }
func (n *Join) Children() []Node       { return []Node{n.Left, n.Right} }
func (n *Join) Schema() catalog.Schema { return n.schema }

func (n *Join) Describe() string {
	return n.JoinKind.String() + " ON " + formatExpr(n.Predicate)
}

// Filter drops rows for which Predicate is not TRUE.
type Filter struct {
	Input     Node
	Predicate sqlparse.Expression
}

func NewFilter(input Node, predicate sqlparse.Expression) *Filter {
	return &Filter{Input: input, Predicate: predicate}
}

func (n *Filter) Kind() Kind             { return KindFilter }
func (n *Filter) Children() []Node       { return []Node{n.Input} }
func (n *Filter) Schema() catalog.Schema { return n.Input.Schema() }
func (n *Filter) Describe() string       { return formatExpr(n.Predicate) }

// GroupKey is one GROUP BY key. Expr is evaluated against the aggregate input.
type GroupKey struct {
	Name string
	Type catalog.Type
	Expr sqlparse.Expression
}

// AggregateTerm is one aggregate computed by an Aggregate node. Argument is nil
// only for COUNT(*).
type AggregateTerm struct {
	Name     string
	Kind     sqlparse.AggregateKind
	Type     catalog.Type
	Argument sqlparse.Expression
}

// Aggregate groups its input by the group keys and computes one value per
// aggregate term. The output row is the group key values followed by the
// aggregate values. With no group keys it is a global aggregate and emits exactly
// one row, even when the input is empty.
type Aggregate struct {
	Input     Node
	GroupKeys []GroupKey
	Terms     []AggregateTerm

	schema catalog.Schema
}

func NewAggregate(input Node, groupKeys []GroupKey, terms []AggregateTerm) (*Aggregate, error) {
	if input == nil {
		return nil, fmt.Errorf("planner: aggregate has no input")
	}

	defs := make([]catalog.ColumnDef, 0, len(groupKeys)+len(terms))
	for _, key := range groupKeys {
		defs = append(defs, catalog.ColumnDef{Name: key.Name, Type: key.Type})
	}
	for _, term := range terms {
		defs = append(defs, catalog.ColumnDef{Name: term.Name, Type: term.Type})
	}

	schema := catalog.Schema{}
	if len(defs) > 0 {
		built, err := catalog.NewResultSchema(defs...)
		if err != nil {
			return nil, fmt.Errorf("planner: aggregate schema: %w", err)
		}
		schema = built
	}

	return &Aggregate{Input: input, GroupKeys: groupKeys, Terms: terms, schema: schema}, nil
}

func (n *Aggregate) Kind() Kind             { return KindAggregate }
func (n *Aggregate) Children() []Node       { return []Node{n.Input} }
func (n *Aggregate) Schema() catalog.Schema { return n.schema }

func (n *Aggregate) Describe() string {
	parts := make([]string, 0, len(n.GroupKeys)+len(n.Terms))
	for _, key := range n.GroupKeys {
		parts = append(parts, formatExpr(key.Expr))
	}
	for _, term := range n.Terms {
		parts = append(parts, formatAggregate(term.Kind, term.Argument))
	}
	return strings.Join(parts, ", ")
}

// SortTerm is one ORDER BY term.
type SortTerm struct {
	Expr sqlparse.Expression
	Desc bool
}

// Sort orders its input stably. The executor puts NULLs last in both directions.
type Sort struct {
	Input Node
	Terms []SortTerm
}

func NewSort(input Node, terms ...SortTerm) *Sort {
	return &Sort{Input: input, Terms: terms}
}

func (n *Sort) Kind() Kind             { return KindSort }
func (n *Sort) Children() []Node       { return []Node{n.Input} }
func (n *Sort) Schema() catalog.Schema { return n.Input.Schema() }

func (n *Sort) Describe() string {
	terms := make([]string, len(n.Terms))
	for i, term := range n.Terms {
		direction := "ASC"
		if term.Desc {
			direction = "DESC"
		}
		terms[i] = formatExpr(term.Expr) + " " + direction
	}
	return strings.Join(terms, ", ")
}

// Column is one output column of a projection. Type comes from validation, so
// the plan does not re-infer it.
type Column struct {
	Name string
	Type catalog.Type
	Expr sqlparse.Expression
}

// Project evaluates one expression per output column.
type Project struct {
	Input   Node
	Columns []Column

	schema catalog.Schema
}

func NewProject(input Node, columns ...Column) (*Project, error) {
	if len(columns) == 0 {
		return nil, fmt.Errorf("planner: projection must declare at least one column")
	}

	defs := make([]catalog.ColumnDef, len(columns))
	for i, column := range columns {
		defs[i] = catalog.ColumnDef{Name: column.Name, Type: column.Type}
	}
	schema, err := catalog.NewResultSchema(defs...)
	if err != nil {
		return nil, fmt.Errorf("planner: projection schema: %w", err)
	}

	return &Project{Input: input, Columns: columns, schema: schema}, nil
}

func (n *Project) Kind() Kind             { return KindProject }
func (n *Project) Children() []Node       { return []Node{n.Input} }
func (n *Project) Schema() catalog.Schema { return n.schema }

func (n *Project) Describe() string {
	columns := make([]string, len(n.Columns))
	for i, column := range n.Columns {
		columns[i] = describeColumn(column)
	}
	return strings.Join(columns, ", ")
}

// Limit emits at most Count rows.
type Limit struct {
	Input Node
	Count int
}

func NewLimit(input Node, count int) (*Limit, error) {
	if count < 0 {
		return nil, fmt.Errorf("planner: LIMIT must not be negative, got %d", count)
	}
	return &Limit{Input: input, Count: count}, nil
}

func (n *Limit) Kind() Kind             { return KindLimit }
func (n *Limit) Children() []Node       { return []Node{n.Input} }
func (n *Limit) Schema() catalog.Schema { return n.Input.Schema() }
func (n *Limit) Describe() string       { return strconv.Itoa(n.Count) }

// Plan is a logical operator tree. Root is the node whose rows are the result.
type Plan struct {
	Root Node
}

func describeColumn(column Column) string {
	if ref, ok := column.Expr.(*sqlparse.ColumnRef); ok && ref.Table == "" && ref.Name == column.Name {
		return column.Name
	}
	return formatExpr(column.Expr) + " AS " + column.Name
}
