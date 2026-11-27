package planner

import (
	"fmt"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/validate"
)

// Build turns a validated query into a logical plan. The operator order is
// From → Filter → [Aggregate → Filter] → Sort → Project → Limit:
//
//   - The FROM tree becomes scans and joins.
//   - WHERE runs before grouping so the aggregate sees fewer rows.
//   - GROUP BY and the aggregates run next; HAVING filters their output.
//   - ORDER BY resolves against the grouped rows, so sorting runs before
//     projection.
//   - Projection builds the result schema.
//   - LIMIT applies to the projected result.
func Build(query *validate.Query) (*Plan, error) {
	if query == nil {
		return nil, fmt.Errorf("planner: query is nil")
	}
	if query.From == nil {
		return nil, fmt.Errorf("planner: query has no FROM tree")
	}

	node, err := buildFrom(query.From)
	if err != nil {
		return nil, err
	}

	if query.Where != nil {
		node = NewFilter(node, query.Where)
	}

	if query.Aggregation != nil {
		aggregate, err := buildAggregate(node, query.Aggregation)
		if err != nil {
			return nil, err
		}
		node = aggregate

		if query.Aggregation.Having != nil {
			node = NewFilter(node, query.Aggregation.Having)
		}
	}

	if len(query.OrderBy) > 0 {
		terms := make([]SortTerm, len(query.OrderBy))
		for i, item := range query.OrderBy {
			terms[i] = SortTerm{Expr: item.Expr, Desc: item.Desc}
		}
		node = NewSort(node, terms...)
	}

	columns := make([]Column, len(query.Output))
	for i, output := range query.Output {
		columns[i] = Column{Name: output.Name, Type: output.Type, Expr: output.Expr}
	}
	project, err := NewProject(node, columns...)
	if err != nil {
		return nil, err
	}
	node = project

	if query.Limit != nil {
		limit, err := NewLimit(node, *query.Limit)
		if err != nil {
			return nil, err
		}
		node = limit
	}

	plan := &Plan{Root: node}
	if err := plan.Validate(); err != nil {
		return nil, err
	}
	return plan, nil
}

func buildAggregate(input Node, aggregation *validate.Aggregation) (Node, error) {
	groupKeys := make([]GroupKey, len(aggregation.GroupBy))
	for i, key := range aggregation.GroupBy {
		groupKeys[i] = GroupKey{Name: key.Name, Type: key.Type, Expr: key.Expr}
	}

	terms := make([]AggregateTerm, len(aggregation.Aggregates))
	for i, spec := range aggregation.Aggregates {
		terms[i] = AggregateTerm{
			Name:     spec.Name,
			Kind:     spec.Kind,
			Type:     spec.Type,
			Argument: spec.Argument,
		}
	}

	return NewAggregate(input, groupKeys, terms)
}

func buildFrom(from *validate.From) (Node, error) {
	if from == nil {
		return nil, fmt.Errorf("planner: FROM node is nil")
	}

	switch from.Kind {
	case validate.FromTable:
		if from.Source.Table == nil {
			return nil, fmt.Errorf("planner: FROM table has no table")
		}
		return NewScan(from.Source.Table), nil

	case validate.FromJoin:
		left, err := buildFrom(from.Left)
		if err != nil {
			return nil, err
		}
		right, err := buildFrom(from.Right)
		if err != nil {
			return nil, err
		}
		return NewJoin(left, right, from.JoinKind, from.On)

	default:
		return nil, fmt.Errorf("planner: unknown FROM kind %q", from.Kind)
	}
}

// Validate checks the structural invariants a plan must satisfy before it is
// executed: every input exists, every schema is well formed, and each node's
// configuration matches its schema. It is a programming-error check, not a
// user-facing validator; user mistakes are rejected by internal/validate.
func (p *Plan) Validate() error {
	if p == nil || p.Root == nil {
		return fmt.Errorf("planner: plan has no root")
	}
	return validateNode(p.Root)
}

func validateNode(node Node) error {
	if node == nil {
		return fmt.Errorf("planner: plan node is nil")
	}

	switch n := node.(type) {
	case *Scan:
		if n.Table == nil {
			return fmt.Errorf("planner: scan has no table")
		}
		if n.Table.Schema.Len() == 0 {
			return fmt.Errorf("planner: scan table %q has no columns", n.Table.Name)
		}
		return nil

	case *Join:
		if err := validateNode(n.Left); err != nil {
			return err
		}
		if err := validateNode(n.Right); err != nil {
			return err
		}
		if n.JoinKind != sqlparse.JoinInner && n.JoinKind != sqlparse.JoinLeft {
			return fmt.Errorf("planner: unsupported join kind %q", n.JoinKind)
		}
		if err := validatePredicate(n.Predicate, "join"); err != nil {
			return err
		}
		want := n.Left.Schema().Len() + n.Right.Schema().Len()
		if n.Schema().Len() != want {
			return fmt.Errorf("planner: join schema has %d columns, want %d", n.Schema().Len(), want)
		}
		return nil

	case *Filter:
		if err := validateNode(n.Input); err != nil {
			return err
		}
		return validatePredicate(n.Predicate, "filter")

	case *Aggregate:
		if err := validateNode(n.Input); err != nil {
			return err
		}
		for _, key := range n.GroupKeys {
			if key.Expr == nil {
				return fmt.Errorf("planner: aggregate group key has no expression")
			}
			if _, err := eval.Infer(key.Expr); err != nil {
				return fmt.Errorf("planner: aggregate group key: %w", err)
			}
		}
		for _, term := range n.Terms {
			switch term.Kind {
			case sqlparse.AggregateCount, sqlparse.AggregateSum, sqlparse.AggregateAvg,
				sqlparse.AggregateMin, sqlparse.AggregateMax:
			default:
				return fmt.Errorf("planner: unknown aggregate kind %q", term.Kind)
			}
			if term.Kind != sqlparse.AggregateCount && term.Argument == nil {
				return fmt.Errorf("planner: aggregate %s has no argument", term.Kind)
			}
			if term.Argument != nil {
				if _, err := eval.Infer(term.Argument); err != nil {
					return fmt.Errorf("planner: aggregate argument: %w", err)
				}
			}
		}
		want := len(n.GroupKeys) + len(n.Terms)
		if n.Schema().Len() != want {
			return fmt.Errorf("planner: aggregate schema has %d columns, want %d", n.Schema().Len(), want)
		}
		for i, key := range n.GroupKeys {
			planned := n.Schema().ColumnAt(i)
			if planned.Name != key.Name || planned.Type != key.Type {
				return fmt.Errorf("planner: aggregate key %d is %s %s, want %s %s",
					i, planned.Type, planned.Name, key.Type, key.Name)
			}
		}
		for i, term := range n.Terms {
			planned := n.Schema().ColumnAt(len(n.GroupKeys) + i)
			if planned.Name != term.Name || planned.Type != term.Type {
				return fmt.Errorf("planner: aggregate term %d is %s %s, want %s %s",
					i, planned.Type, planned.Name, term.Type, term.Name)
			}
		}
		return nil

	case *Sort:
		if err := validateNode(n.Input); err != nil {
			return err
		}
		if len(n.Terms) == 0 {
			return fmt.Errorf("planner: sort has no terms")
		}
		for _, term := range n.Terms {
			typ, err := eval.Infer(term.Expr)
			if err != nil {
				return fmt.Errorf("planner: sort term: %w", err)
			}
			if typ == catalog.TypeBoolean {
				return fmt.Errorf("planner: sort term is boolean; booleans have no ordering")
			}
		}
		return nil

	case *Project:
		if err := validateNode(n.Input); err != nil {
			return err
		}
		if len(n.Columns) == 0 {
			return fmt.Errorf("planner: projection has no columns")
		}
		if n.Schema().Len() != len(n.Columns) {
			return fmt.Errorf("planner: projection schema has %d columns, want %d", n.Schema().Len(), len(n.Columns))
		}
		for i, column := range n.Columns {
			planned := n.Schema().ColumnAt(i)
			if planned.Name != column.Name || planned.Type != column.Type {
				return fmt.Errorf("planner: projection column %d is %s %s, want %s %s",
					i, planned.Type, planned.Name, column.Type, column.Name)
			}
		}
		return nil

	case *Limit:
		if err := validateNode(n.Input); err != nil {
			return err
		}
		if n.Count < 0 {
			return fmt.Errorf("planner: LIMIT must not be negative, got %d", n.Count)
		}
		return nil

	default:
		return fmt.Errorf("planner: unknown plan node %T", node)
	}
}

func validatePredicate(predicate sqlparse.Expression, operator string) error {
	if predicate == nil {
		return fmt.Errorf("planner: %s has no predicate", operator)
	}
	typ, err := eval.Infer(predicate)
	if err != nil {
		return fmt.Errorf("planner: %s predicate: %w", operator, err)
	}
	if typ != catalog.TypeBoolean && typ != catalog.TypeNull {
		return fmt.Errorf("planner: %s predicate is %s, want boolean", operator, typ)
	}
	return nil
}
