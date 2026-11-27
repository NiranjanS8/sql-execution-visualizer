// Package sqlparse turns SQL text into QueryLens-owned structures.
//
// The grammar is a deliberately small subset: one SELECT over a FROM tree of
// tables connected by INNER and LEFT joins, with a projection, optional WHERE,
// GROUP BY, and HAVING clauses, an optional ORDER BY, and an optional LIMIT.
// Anything else is rejected rather than approximated, and every rejection
// carries a code and, where possible, a source position.
//
// Nothing here knows about HTTP, execution, or the frontend. The validator in
// internal/validate consumes these structures and fills in column bindings.
package sqlparse

import (
	"strings"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
)

// Position is a 1-based source location.
type Position struct {
	Line   int
	Column int
}

// Statement is a parsed SQL statement. Only *Select is produced today.
type Statement interface {
	statementNode()
}

// Select is a SELECT statement. From is a table or a left-deep join tree.
type Select struct {
	Items   []SelectItem
	From    FromNode
	Where   Expression   // nil when the statement has no WHERE clause
	GroupBy []Expression // empty when the statement has no GROUP BY clause
	Having  Expression   // nil when the statement has no HAVING clause
	OrderBy []OrderItem
	Limit   *int // nil when the statement has no LIMIT clause
	Pos     Position
}

func (*Select) statementNode() {}

// FromNode is one source in the FROM clause: a table reference or a join.
type FromNode interface {
	fromNode()
	Position() Position
}

// TableRef names a table in FROM and its optional alias.
type TableRef struct {
	Name  string
	Alias string
	Pos   Position
}

func (*TableRef) fromNode()            {}
func (t *TableRef) Position() Position { return t.Pos }

// JoinKind is the supported join family.
type JoinKind string

const (
	JoinInner JoinKind = "inner"
	JoinLeft  JoinKind = "left"
)

func (k JoinKind) String() string {
	if k == JoinLeft {
		return "LEFT JOIN"
	}
	return "INNER JOIN"
}

// Join combines two FROM sources. On is the join predicate and must be present;
// the grammar never accepts a join without one.
type Join struct {
	Kind  JoinKind
	Left  FromNode
	Right FromNode
	On    Expression
	Pos   Position
}

func (*Join) fromNode()            {}
func (j *Join) Position() Position { return j.Pos }

// SelectItem is one entry in the projection.
type SelectItem struct {
	Expr  Expression
	Alias string // empty when the item has no alias
	Pos   Position
}

// OrderItem is one ORDER BY term.
type OrderItem struct {
	Expr Expression
	Desc bool
	Pos  Position
}

// Expression is any evaluable node. Star is only valid as a SelectItem.Expr.
type Expression interface {
	exprNode()
	Position() Position
}

// Star is an unqualified (*) or qualified (t.*) wildcard in the projection.
type Star struct {
	Table string // empty for *
	Pos   Position
}

func (*Star) exprNode()            {}
func (s *Star) Position() Position { return s.Pos }

// ColumnRef is a column reference, optionally qualified by a table name or
// alias. Resolved is filled in by internal/validate and is nil before then.
type ColumnRef struct {
	Table    string
	Name     string
	Pos      Position
	Resolved *ResolvedColumn
}

func (*ColumnRef) exprNode()            {}
func (c *ColumnRef) Position() Position { return c.Pos }

// ResolvedColumn is the catalog column a ColumnRef binds to. Index is the
// column's position in the row the expression is evaluated against; for a join
// that row is the concatenation of the joined sources.
type ResolvedColumn struct {
	Source *catalog.Table
	Column catalog.Column
	Index  int
}

// Literal is a typed constant. NULL is catalog.Null().
type Literal struct {
	Value catalog.Value
	Pos   Position
}

func (*Literal) exprNode()            {}
func (l *Literal) Position() Position { return l.Pos }

// UnaryOp is a prefix operator.
type UnaryOp int

const (
	OpNot UnaryOp = iota
	OpNegate
)

// Unary is a prefix NOT or numeric negation.
type Unary struct {
	Op      UnaryOp
	Operand Expression
	Pos     Position
}

func (*Unary) exprNode()            {}
func (u *Unary) Position() Position { return u.Pos }

// BinaryOp is an infix operator.
type BinaryOp int

const (
	OpOr BinaryOp = iota
	OpAnd
	OpEqual
	OpNotEqual
	OpLess
	OpLessEqual
	OpGreater
	OpGreaterEqual
	OpAdd
	OpSubtract
	OpMultiply
	OpDivide
)

// Binary is an infix expression. Pos is the start of the left operand.
type Binary struct {
	Op    BinaryOp
	Left  Expression
	Right Expression
	Pos   Position
}

func (*Binary) exprNode()            {}
func (b *Binary) Position() Position { return b.Pos }

// IsNull is a postfix IS NULL or IS NOT NULL test.
type IsNull struct {
	Operand Expression
	Negated bool
	Pos     Position
}

func (*IsNull) exprNode()            {}
func (n *IsNull) Position() Position { return n.Pos }

// AggregateKind identifies a supported aggregate function.
type AggregateKind string

const (
	AggregateCount AggregateKind = "count"
	AggregateSum   AggregateKind = "sum"
	AggregateAvg   AggregateKind = "avg"
	AggregateMin   AggregateKind = "min"
	AggregateMax   AggregateKind = "max"
)

func (k AggregateKind) String() string { return strings.ToUpper(string(k)) }

// Aggregate is a call to one of the supported aggregate functions. Argument is
// nil only for COUNT(*); every other aggregate requires an expression. An
// aggregate is not evaluable against a single row; internal/validate replaces it
// with a reference to the aggregate operator's output.
type Aggregate struct {
	Kind     AggregateKind
	Argument Expression
	Pos      Position
}

func (*Aggregate) exprNode()            {}
func (a *Aggregate) Position() Position { return a.Pos }
