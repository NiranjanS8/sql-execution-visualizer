package planner

import (
	"fmt"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/execution"
)

// BuildOperators turns a logical plan into the pull-based operator chain that
// runs it. The plan remains the inspectable description; BuildOperator owns the
// per-node logical-to-physical mapping.
func BuildOperators(plan *Plan) (execution.Operator, error) {
	if plan == nil || plan.Root == nil {
		return nil, fmt.Errorf("planner: plan has no root")
	}
	return buildOperatorTree(plan.Root)
}

func buildOperatorTree(node Node) (execution.Operator, error) {
	children := node.Children()
	inputs := make([]execution.Operator, len(children))

	for i, child := range children {
		built, err := buildOperatorTree(child)
		if err != nil {
			return nil, err
		}
		inputs[i] = built
	}

	return BuildOperator(node, inputs...)
}

// BuildOperator maps one logical node to its physical operator. inputs are the
// already-built child operators in data-flow order; Scan ignores them, a join
// requires two, and every other node requires one. Instrumentation calls this
// function per node so the logical-to-physical mapping lives in exactly one
// place.
func BuildOperator(node Node, inputs ...execution.Operator) (execution.Operator, error) {
	switch n := node.(type) {
	case *Scan:
		return execution.NewScan(n.Table), nil

	case *Join:
		left, right, err := twoInputs(node, inputs)
		if err != nil {
			return nil, err
		}
		return execution.NewJoin(left, right, n.JoinKind, n.Predicate)

	case *Filter:
		input, err := oneInput(node, inputs)
		if err != nil {
			return nil, err
		}
		return execution.NewFilter(input, n.Predicate), nil

	case *Aggregate:
		input, err := oneInput(node, inputs)
		if err != nil {
			return nil, err
		}
		groupKeys := make([]execution.GroupKey, len(n.GroupKeys))
		for i, key := range n.GroupKeys {
			groupKeys[i] = execution.GroupKey{Name: key.Name, Type: key.Type, Expr: key.Expr}
		}
		aggregates := make([]execution.AggregateSpec, len(n.Terms))
		for i, term := range n.Terms {
			aggregates[i] = execution.AggregateSpec{
				Name:     term.Name,
				Kind:     term.Kind,
				Type:     term.Type,
				Argument: term.Argument,
			}
		}
		return execution.NewAggregate(input, groupKeys, aggregates)

	case *Sort:
		input, err := oneInput(node, inputs)
		if err != nil {
			return nil, err
		}
		terms := make([]execution.SortTerm, len(n.Terms))
		for i, term := range n.Terms {
			terms[i] = execution.SortTerm{Expr: term.Expr, Desc: term.Desc}
		}
		return execution.NewSort(input, terms)

	case *Project:
		input, err := oneInput(node, inputs)
		if err != nil {
			return nil, err
		}
		projections := make([]execution.Projection, len(n.Columns))
		for i, column := range n.Columns {
			projections[i] = execution.Projection{
				Name: column.Name,
				Type: column.Type,
				Expr: column.Expr,
			}
		}
		return execution.NewProject(input, projections)

	case *Limit:
		input, err := oneInput(node, inputs)
		if err != nil {
			return nil, err
		}
		return execution.NewLimit(input, n.Count)

	default:
		return nil, fmt.Errorf("planner: unknown plan node %T", node)
	}
}

func oneInput(node Node, inputs []execution.Operator) (execution.Operator, error) {
	if len(inputs) != 1 || inputs[0] == nil {
		return nil, fmt.Errorf("planner: %s has no input", node.Kind())
	}
	return inputs[0], nil
}

func twoInputs(node Node, inputs []execution.Operator) (execution.Operator, execution.Operator, error) {
	if len(inputs) != 2 || inputs[0] == nil || inputs[1] == nil {
		return nil, nil, fmt.Errorf("planner: %s requires two inputs", node.Kind())
	}
	return inputs[0], inputs[1], nil
}
