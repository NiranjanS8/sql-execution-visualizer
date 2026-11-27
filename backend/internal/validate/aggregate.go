package validate

import (
	"fmt"
	"strings"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

// GroupKey is one validated GROUP BY key. Expr is bound against the FROM rows,
// and Type is the static type of the values it produces.
type GroupKey struct {
	Name string
	Type catalog.Type
	Expr sqlparse.Expression
}

// AggregateSpec is one validated aggregate computation. Argument is nil only for
// COUNT(*). Type is the static type of the aggregate result.
type AggregateSpec struct {
	Name     string
	Kind     sqlparse.AggregateKind
	Type     catalog.Type
	Argument sqlparse.Expression
}

// Aggregation is the validated grouping stage of a query. GroupBy is empty for a
// global aggregate, which emits exactly one row. Having is already rewritten to
// reference the aggregate output row.
type Aggregation struct {
	GroupBy    []GroupKey
	Aggregates []AggregateSpec
	Having     sqlparse.Expression
}

// needsAggregation reports whether the statement has a grouping context: an
// explicit GROUP BY or HAVING clause, or an aggregate anywhere in the SELECT list
// or ORDER BY.
func needsAggregation(stmt *sqlparse.Select) bool {
	if len(stmt.GroupBy) > 0 || stmt.Having != nil {
		return true
	}
	for _, item := range stmt.Items {
		if containsAggregate(item.Expr) {
			return true
		}
	}
	for _, item := range stmt.OrderBy {
		if containsAggregate(item.Expr) {
			return true
		}
	}
	return false
}

// resolveAggregation validates a query in an aggregation context. It binds the
// GROUP BY keys and every expression that can contain an aggregate, then
// rewrites SELECT, HAVING, and ORDER BY to reference the aggregate output row:
// group key values first, aggregate values second.
func resolveAggregation(stmt *sqlparse.Select, from *From, sources []Source) (*Query, error) {
	groupKeys := make([]GroupKey, len(stmt.GroupBy))
	for i, expr := range stmt.GroupBy {
		if err := bind(expr, sources); err != nil {
			return nil, err
		}
		typ, err := eval.Infer(expr)
		if err != nil {
			return nil, err
		}
		groupKeys[i] = GroupKey{Name: groupKeyName(expr, i), Type: typ, Expr: expr}
	}

	resolver := &aggregateResolver{groupKeys: groupKeys}

	output := make([]OutputColumn, 0, len(stmt.Items))
	for _, item := range stmt.Items {
		if star, ok := item.Expr.(*sqlparse.Star); ok {
			return nil, &sqlparse.Error{
				Code:    sqlparse.CodeUnsupportedSyntax,
				Message: "SELECT * is not supported with GROUP BY or aggregate functions; list the columns explicitly.",
				Line:    star.Pos.Line,
				Column:  star.Pos.Column,
			}
		}

		if err := bind(item.Expr, sources); err != nil {
			return nil, err
		}
		rewritten, err := resolver.rewrite(item.Expr)
		if err != nil {
			return nil, err
		}
		typ, err := eval.Infer(rewritten)
		if err != nil {
			return nil, err
		}

		name := item.Alias
		if name == "" {
			name = defaultExpressionName(item.Expr)
		}
		if name == "" {
			name = fmt.Sprintf("expr_%d", len(output)+1)
		}
		output = append(output, OutputColumn{Name: name, Type: typ, Expr: rewritten})
	}

	var having sqlparse.Expression
	if stmt.Having != nil {
		if err := bind(stmt.Having, sources); err != nil {
			return nil, err
		}
		rewritten, err := resolver.rewrite(stmt.Having)
		if err != nil {
			return nil, err
		}
		if err := checkPredicate(rewritten, "HAVING"); err != nil {
			return nil, err
		}
		having = rewritten
	}

	orderBy := make([]sqlparse.OrderItem, len(stmt.OrderBy))
	for i, item := range stmt.OrderBy {
		if literal, ok := item.Expr.(*sqlparse.Literal); ok && literal.Value.Type() == catalog.TypeInteger {
			return nil, &sqlparse.Error{
				Code:    sqlparse.CodeUnsupportedSyntax,
				Message: "ORDER BY by position is not supported; name the column instead.",
				Line:    item.Pos.Line,
				Column:  item.Pos.Column,
			}
		}

		if err := bind(item.Expr, sources); err != nil {
			if alias := outputAlias(item.Expr, output); alias != "" {
				return nil, &sqlparse.Error{
					Code:    sqlparse.CodeUnsupportedSyntax,
					Message: fmt.Sprintf("ORDER BY cannot reference the output alias %q yet; order by the source column instead.", alias),
					Line:    item.Pos.Line,
					Column:  item.Pos.Column,
				}
			}
			return nil, err
		}
		rewritten, err := resolver.rewrite(item.Expr)
		if err != nil {
			return nil, err
		}
		typ, err := eval.Infer(rewritten)
		if err != nil {
			return nil, err
		}
		if typ == catalog.TypeBoolean {
			return nil, &eval.Error{
				Code:    eval.CodeTypeError,
				Message: "ORDER BY cannot sort boolean expressions; booleans have no ordering.",
				Line:    item.Expr.Position().Line,
				Column:  item.Expr.Position().Column,
			}
		}
		orderBy[i] = sqlparse.OrderItem{Expr: rewritten, Desc: item.Desc, Pos: item.Pos}
	}

	return &Query{
		From:    from,
		Sources: sources,
		Output:  output,
		Where:   stmt.Where,
		OrderBy: orderBy,
		Limit:   stmt.Limit,
		Aggregation: &Aggregation{
			GroupBy:    groupKeys,
			Aggregates: resolver.aggregates,
			Having:     having,
		},
	}, nil
}

// aggregateResolver rewrites expressions in an aggregation context and collects
// the aggregates they use, deduplicating structurally equal calls.
type aggregateResolver struct {
	groupKeys  []GroupKey
	aggregates []AggregateSpec
}

func (r *aggregateResolver) rewrite(expr sqlparse.Expression) (sqlparse.Expression, error) {
	if index, ok := r.groupKeyIndex(expr); ok {
		key := r.groupKeys[index]
		return aggregateRef(key.Name, key.Type, index, expr.Position()), nil
	}

	switch node := expr.(type) {
	case *sqlparse.Aggregate:
		return r.aggregate(node)

	case *sqlparse.Literal:
		return node, nil

	case *sqlparse.ColumnRef:
		return nil, invalidGrouping(node)

	case *sqlparse.Unary:
		operand, err := r.rewrite(node.Operand)
		if err != nil {
			return nil, err
		}
		return &sqlparse.Unary{Op: node.Op, Operand: operand, Pos: node.Pos}, nil

	case *sqlparse.Binary:
		left, err := r.rewrite(node.Left)
		if err != nil {
			return nil, err
		}
		right, err := r.rewrite(node.Right)
		if err != nil {
			return nil, err
		}
		return &sqlparse.Binary{Op: node.Op, Left: left, Right: right, Pos: node.Pos}, nil

	case *sqlparse.IsNull:
		operand, err := r.rewrite(node.Operand)
		if err != nil {
			return nil, err
		}
		return &sqlparse.IsNull{Operand: operand, Negated: node.Negated, Pos: node.Pos}, nil

	case *sqlparse.Star:
		return nil, &sqlparse.Error{
			Code:    sqlparse.CodeUnsupportedSyntax,
			Message: "A wildcard is only allowed in the SELECT list.",
			Line:    node.Pos.Line,
			Column:  node.Pos.Column,
		}

	default:
		return nil, fmt.Errorf("validate: unsupported expression node %T", expr)
	}
}

func (r *aggregateResolver) aggregate(node *sqlparse.Aggregate) (sqlparse.Expression, error) {
	if node.Argument != nil {
		if inner := firstAggregate(node.Argument); inner != nil {
			return nil, nestedAggregate(inner)
		}
	}

	for index, spec := range r.aggregates {
		if spec.Kind == node.Kind && expressionEqual(spec.Argument, node.Argument) {
			return aggregateRef(spec.Name, spec.Type, len(r.groupKeys)+index, node.Pos), nil
		}
	}

	typ, err := aggregateType(node)
	if err != nil {
		return nil, err
	}

	spec := AggregateSpec{
		Name:     strings.ToLower(string(node.Kind)),
		Kind:     node.Kind,
		Type:     typ,
		Argument: node.Argument,
	}
	r.aggregates = append(r.aggregates, spec)
	return aggregateRef(spec.Name, spec.Type, len(r.groupKeys)+len(r.aggregates)-1, node.Pos), nil
}

func (r *aggregateResolver) groupKeyIndex(expr sqlparse.Expression) (int, bool) {
	for index, key := range r.groupKeys {
		if expressionEqual(key.Expr, expr) {
			return index, true
		}
	}
	return 0, false
}

func aggregateType(node *sqlparse.Aggregate) (catalog.Type, error) {
	if node.Kind == sqlparse.AggregateCount {
		return catalog.TypeInteger, nil
	}

	typ, err := eval.Infer(node.Argument)
	if err != nil {
		return catalog.TypeNull, err
	}

	switch node.Kind {
	case sqlparse.AggregateSum:
		switch typ {
		case catalog.TypeInteger:
			return catalog.TypeInteger, nil
		case catalog.TypeDecimal:
			return catalog.TypeDecimal, nil
		}
		return catalog.TypeNull, invalidAggregateType(node, "SUM requires an integer or decimal argument, found %s.", typ)

	case sqlparse.AggregateAvg:
		switch typ {
		case catalog.TypeInteger, catalog.TypeDecimal:
			return catalog.TypeDecimal, nil
		}
		return catalog.TypeNull, invalidAggregateType(node, "AVG requires an integer or decimal argument, found %s.", typ)

	case sqlparse.AggregateMin, sqlparse.AggregateMax:
		switch typ {
		case catalog.TypeInteger, catalog.TypeDecimal, catalog.TypeText:
			return typ, nil
		}
		return catalog.TypeNull, invalidAggregateType(node, "%s requires an integer, decimal, or text argument, found %s.", node.Kind, typ)

	default:
		return catalog.TypeNull, &sqlparse.Error{
			Code:    sqlparse.CodeInvalidAggregate,
			Message: fmt.Sprintf("Unknown aggregate function %q.", node.Kind),
			Line:    node.Pos.Line,
			Column:  node.Pos.Column,
		}
	}
}

func invalidAggregateType(node *sqlparse.Aggregate, format string, args ...any) *sqlparse.Error {
	pos := node.Pos
	if node.Argument != nil {
		pos = node.Argument.Position()
	}
	return &sqlparse.Error{
		Code:    sqlparse.CodeInvalidAggregate,
		Message: fmt.Sprintf(format, args...),
		Line:    pos.Line,
		Column:  pos.Column,
	}
}

func nestedAggregate(node *sqlparse.Aggregate) *sqlparse.Error {
	return &sqlparse.Error{
		Code:    sqlparse.CodeInvalidAggregate,
		Message: "Aggregate functions cannot be nested.",
		Line:    node.Pos.Line,
		Column:  node.Pos.Column,
	}
}

func invalidGrouping(ref *sqlparse.ColumnRef) *sqlparse.Error {
	return &sqlparse.Error{
		Code:    sqlparse.CodeInvalidGrouping,
		Message: fmt.Sprintf("Column %q must appear in GROUP BY or inside an aggregate function.", ref.Name),
		Line:    ref.Pos.Line,
		Column:  ref.Pos.Column,
	}
}

// rejectAggregates reports the first aggregate in a clause where aggregates are
// not allowed.
func rejectAggregates(expr sqlparse.Expression, clause string) error {
	aggregate := firstAggregate(expr)
	if aggregate == nil {
		return nil
	}
	return &sqlparse.Error{
		Code:    sqlparse.CodeInvalidAggregate,
		Message: fmt.Sprintf("Aggregate functions are not allowed in %s.", clause),
		Line:    aggregate.Pos.Line,
		Column:  aggregate.Pos.Column,
	}
}

func firstAggregate(expr sqlparse.Expression) *sqlparse.Aggregate {
	switch node := expr.(type) {
	case *sqlparse.Aggregate:
		return node
	case *sqlparse.Unary:
		return firstAggregate(node.Operand)
	case *sqlparse.Binary:
		if aggregate := firstAggregate(node.Left); aggregate != nil {
			return aggregate
		}
		return firstAggregate(node.Right)
	case *sqlparse.IsNull:
		return firstAggregate(node.Operand)
	default:
		return nil
	}
}

func containsAggregate(expr sqlparse.Expression) bool {
	return firstAggregate(expr) != nil
}

func aggregateRef(name string, typ catalog.Type, index int, pos sqlparse.Position) *sqlparse.ColumnRef {
	return &sqlparse.ColumnRef{
		Name: name,
		Pos:  pos,
		Resolved: &sqlparse.ResolvedColumn{
			Column: catalog.Column{Name: name, Type: typ},
			Index:  index,
		},
	}
}

func groupKeyName(expr sqlparse.Expression, index int) string {
	if ref, ok := expr.(*sqlparse.ColumnRef); ok && ref.Resolved != nil {
		return ref.Resolved.Column.Name
	}
	return fmt.Sprintf("group_%d", index+1)
}

func defaultExpressionName(expr sqlparse.Expression) string {
	switch node := expr.(type) {
	case *sqlparse.ColumnRef:
		if node.Resolved != nil {
			return node.Resolved.Column.Name
		}
		return node.Name
	case *sqlparse.Aggregate:
		return strings.ToLower(string(node.Kind))
	default:
		return ""
	}
}

// expressionEqual compares two bound expressions structurally, ignoring source
// positions. Column references compare by their resolved index.
func expressionEqual(left, right sqlparse.Expression) bool {
	if left == nil || right == nil {
		return left == nil && right == nil
	}

	switch l := left.(type) {
	case *sqlparse.Literal:
		r, ok := right.(*sqlparse.Literal)
		return ok && l.Value.Equals(r.Value)

	case *sqlparse.ColumnRef:
		r, ok := right.(*sqlparse.ColumnRef)
		if !ok {
			return false
		}
		if l.Resolved != nil && r.Resolved != nil {
			return l.Resolved.Index == r.Resolved.Index
		}
		return strings.EqualFold(l.Table, r.Table) && strings.EqualFold(l.Name, r.Name)

	case *sqlparse.Unary:
		r, ok := right.(*sqlparse.Unary)
		return ok && l.Op == r.Op && expressionEqual(l.Operand, r.Operand)

	case *sqlparse.Binary:
		r, ok := right.(*sqlparse.Binary)
		return ok && l.Op == r.Op &&
			expressionEqual(l.Left, r.Left) && expressionEqual(l.Right, r.Right)

	case *sqlparse.IsNull:
		r, ok := right.(*sqlparse.IsNull)
		return ok && l.Negated == r.Negated && expressionEqual(l.Operand, r.Operand)

	case *sqlparse.Star:
		r, ok := right.(*sqlparse.Star)
		return ok && strings.EqualFold(l.Table, r.Table)

	case *sqlparse.Aggregate:
		r, ok := right.(*sqlparse.Aggregate)
		return ok && l.Kind == r.Kind && expressionEqual(l.Argument, r.Argument)

	default:
		return false
	}
}
