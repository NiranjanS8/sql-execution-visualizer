package execution

import (
	"context"
	"errors"
	"fmt"
	"io"
	"math"
	"strconv"
	"strings"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

// GroupKey is one GROUP BY key. Expr is evaluated against each input row.
type GroupKey struct {
	Name string
	Type catalog.Type
	Expr sqlparse.Expression
}

// AggregateSpec is one aggregate computation. Argument is nil only for COUNT(*).
type AggregateSpec struct {
	Name     string
	Kind     sqlparse.AggregateKind
	Type     catalog.Type
	Argument sqlparse.Expression
}

// Aggregate groups its input by the group keys and computes one value per
// aggregate. The output row is the group key values followed by the aggregate
// values. A global aggregate has no group keys and emits exactly one row, even
// when its input is empty; a grouped aggregate emits no row for an empty input.
//
// Group keys compare structurally, so NULL equals NULL and each distinct key
// combination forms one group. Groups are emitted in first-seen order. COUNT(*)
// counts rows; COUNT(expr) counts non-NULL values; SUM, AVG, MIN, and MAX ignore
// NULL and return NULL when a group has no non-NULL value.
type Aggregate struct {
	input      Operator
	groupKeys  []GroupKey
	aggregates []AggregateSpec
	schema     catalog.Schema

	rows    []catalog.Row
	next    int
	loaded  bool
	loadErr error
}

// NewAggregate returns an operator over input. Both slices may be empty, but at
// least one of them is normally non-empty; an aggregate with neither is a global
// aggregate that emits one empty row.
func NewAggregate(input Operator, groupKeys []GroupKey, aggregates []AggregateSpec) (Operator, error) {
	if input == nil {
		return nil, fmt.Errorf("execution: aggregate has no input")
	}

	defs := make([]catalog.ColumnDef, 0, len(groupKeys)+len(aggregates))
	for _, key := range groupKeys {
		defs = append(defs, catalog.ColumnDef{Name: key.Name, Type: key.Type})
	}
	for _, spec := range aggregates {
		defs = append(defs, catalog.ColumnDef{Name: spec.Name, Type: spec.Type})
	}

	schema := catalog.Schema{}
	if len(defs) > 0 {
		built, err := catalog.NewResultSchema(defs...)
		if err != nil {
			return nil, fmt.Errorf("execution: aggregate schema: %w", err)
		}
		schema = built
	}

	return &Aggregate{
		input:      input,
		groupKeys:  groupKeys,
		aggregates: aggregates,
		schema:     schema,
	}, nil
}

func (a *Aggregate) Schema() catalog.Schema { return a.schema }

func (a *Aggregate) Next(ctx context.Context) (catalog.Row, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !a.loaded {
		a.loaded = true
		a.loadErr = a.materialize(ctx)
	}
	if a.loadErr != nil {
		return nil, a.loadErr
	}

	if a.next >= len(a.rows) {
		return nil, io.EOF
	}
	row := a.rows[a.next]
	a.next++
	return row, nil
}

func (a *Aggregate) materialize(ctx context.Context) error {
	groups := make(map[string]*groupState)
	order := make([]string, 0)

	if len(a.groupKeys) == 0 {
		state, err := newGroupState(nil, a.aggregates)
		if err != nil {
			return err
		}
		groups[""] = state
		order = append(order, "")
	}

	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		row, err := a.input.Next(ctx)
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return err
		}

		values, err := evaluateGroupKeys(a.groupKeys, row)
		if err != nil {
			return err
		}
		key := encodeGroupKey(values)

		state, ok := groups[key]
		if !ok {
			state, err = newGroupState(values, a.aggregates)
			if err != nil {
				return err
			}
			groups[key] = state
			order = append(order, key)
		}

		for i, spec := range a.aggregates {
			var value catalog.Value
			if spec.Argument != nil {
				value, err = eval.Eval(spec.Argument, row)
				if err != nil {
					return err
				}
			}
			if err := state.accumulators[i].add(value); err != nil {
				return err
			}
		}
	}

	a.rows = make([]catalog.Row, 0, len(order))
	for _, key := range order {
		state := groups[key]
		row := make(catalog.Row, len(a.groupKeys)+len(state.accumulators))
		copy(row, state.keys)
		for i, accumulator := range state.accumulators {
			value, err := accumulator.result()
			if err != nil {
				return err
			}
			row[len(a.groupKeys)+i] = value
		}
		a.rows = append(a.rows, row)
	}

	return nil
}

func evaluateGroupKeys(keys []GroupKey, row catalog.Row) ([]catalog.Value, error) {
	values := make([]catalog.Value, len(keys))
	for i, key := range keys {
		value, err := eval.Eval(key.Expr, row)
		if err != nil {
			return nil, err
		}
		values[i] = value
	}
	return values, nil
}

// encodeGroupKey builds a map key that distinguishes NULL from every non-NULL
// value and cannot collide across multi-column keys: each part is tagged with its
// type and length-prefixed.
func encodeGroupKey(values []catalog.Value) string {
	var builder strings.Builder
	for _, value := range values {
		text := value.String()
		builder.WriteByte(groupKeyTag(value.Type()))
		builder.WriteString(strconv.Itoa(len(text)))
		builder.WriteByte(':')
		builder.WriteString(text)
	}
	return builder.String()
}

func groupKeyTag(typ catalog.Type) byte {
	switch typ {
	case catalog.TypeNull:
		return 'n'
	case catalog.TypeBoolean:
		return 'b'
	case catalog.TypeInteger:
		return 'i'
	case catalog.TypeDecimal:
		return 'd'
	case catalog.TypeText:
		return 't'
	default:
		return '?'
	}
}

type groupState struct {
	keys         []catalog.Value
	accumulators []accumulator
}

func newGroupState(keys []catalog.Value, specs []AggregateSpec) (*groupState, error) {
	accumulators := make([]accumulator, len(specs))
	for i, spec := range specs {
		built, err := accumulatorFor(spec)
		if err != nil {
			return nil, err
		}
		accumulators[i] = built
	}
	return &groupState{keys: keys, accumulators: accumulators}, nil
}

// accumulator folds one aggregate's input values. add is called once per row,
// with NULL for COUNT(*) because there is no argument.
type accumulator interface {
	add(value catalog.Value) error
	result() (catalog.Value, error)
}

func accumulatorFor(spec AggregateSpec) (accumulator, error) {
	switch spec.Kind {
	case sqlparse.AggregateCount:
		if spec.Argument == nil {
			return &countStarAccumulator{}, nil
		}
		return &countAccumulator{}, nil
	case sqlparse.AggregateSum:
		if spec.Type == catalog.TypeInteger {
			return &integerSumAccumulator{}, nil
		}
		return &decimalSumAccumulator{}, nil
	case sqlparse.AggregateAvg:
		return &avgAccumulator{}, nil
	case sqlparse.AggregateMin:
		return &extremeAccumulator{minimum: true}, nil
	case sqlparse.AggregateMax:
		return &extremeAccumulator{}, nil
	default:
		return nil, fmt.Errorf("execution: unknown aggregate kind %q", spec.Kind)
	}
}

type countStarAccumulator struct {
	count int64
}

func (a *countStarAccumulator) add(catalog.Value) error { a.count++; return nil }
func (a *countStarAccumulator) result() (catalog.Value, error) {
	return catalog.Int(a.count), nil
}

type countAccumulator struct {
	count int64
}

func (a *countAccumulator) add(value catalog.Value) error {
	if !value.IsNull() {
		a.count++
	}
	return nil
}

func (a *countAccumulator) result() (catalog.Value, error) {
	return catalog.Int(a.count), nil
}

type integerSumAccumulator struct {
	sum  int64
	seen bool
}

func (a *integerSumAccumulator) add(value catalog.Value) error {
	if value.IsNull() {
		return nil
	}

	number, ok := value.AsInt()
	if !ok {
		return &eval.Error{
			Code:    eval.CodeTypeError,
			Message: fmt.Sprintf("SUM requires integer values, found %s.", value.Type()),
		}
	}

	total, overflow := addInt64(a.sum, number)
	if overflow {
		return &eval.Error{
			Code:    eval.CodeExecutionError,
			Message: "SUM over integer values overflowed a 64-bit integer.",
		}
	}

	a.sum = total
	a.seen = true
	return nil
}

func (a *integerSumAccumulator) result() (catalog.Value, error) {
	if !a.seen {
		return catalog.Null(), nil
	}
	return catalog.Int(a.sum), nil
}

type decimalSumAccumulator struct {
	sum  float64
	seen bool
}

func (a *decimalSumAccumulator) add(value catalog.Value) error {
	if value.IsNull() {
		return nil
	}

	number, ok := numericFloat(value)
	if !ok {
		return &eval.Error{
			Code:    eval.CodeTypeError,
			Message: fmt.Sprintf("SUM requires numeric values, found %s.", value.Type()),
		}
	}

	a.sum += number
	a.seen = true
	return nil
}

func (a *decimalSumAccumulator) result() (catalog.Value, error) {
	if !a.seen {
		return catalog.Null(), nil
	}
	if !isFinite(a.sum) {
		return catalog.Null(), &eval.Error{
			Code:    eval.CodeExecutionError,
			Message: "SUM over decimal values overflowed a 64-bit floating-point value.",
		}
	}
	return catalog.Decimal(a.sum), nil
}

type avgAccumulator struct {
	sum   float64
	count int64
}

func (a *avgAccumulator) add(value catalog.Value) error {
	if value.IsNull() {
		return nil
	}

	number, ok := numericFloat(value)
	if !ok {
		return &eval.Error{
			Code:    eval.CodeTypeError,
			Message: fmt.Sprintf("AVG requires numeric values, found %s.", value.Type()),
		}
	}

	a.sum += number
	a.count++
	return nil
}

func (a *avgAccumulator) result() (catalog.Value, error) {
	if a.count == 0 {
		return catalog.Null(), nil
	}
	mean := a.sum / float64(a.count)
	if !isFinite(mean) {
		return catalog.Null(), &eval.Error{
			Code:    eval.CodeExecutionError,
			Message: "AVG over decimal values overflowed a 64-bit floating-point value.",
		}
	}
	return catalog.Decimal(mean), nil
}

type extremeAccumulator struct {
	minimum bool
	value   catalog.Value
	seen    bool
}

func (a *extremeAccumulator) add(value catalog.Value) error {
	if value.IsNull() {
		return nil
	}

	if !a.seen {
		a.value = value
		a.seen = true
		return nil
	}

	order, err := eval.Compare(value, a.value)
	if err != nil {
		return err
	}
	if (a.minimum && order < 0) || (!a.minimum && order > 0) {
		a.value = value
	}
	return nil
}

func (a *extremeAccumulator) result() (catalog.Value, error) {
	if !a.seen {
		return catalog.Null(), nil
	}
	return a.value, nil
}

func numericFloat(value catalog.Value) (float64, bool) {
	if integer, ok := value.AsInt(); ok {
		return float64(integer), true
	}
	if decimal, ok := value.AsDecimal(); ok {
		return decimal, true
	}
	return 0, false
}

func addInt64(left, right int64) (int64, bool) {
	sum := left + right
	if (right > 0 && sum < left) || (right < 0 && sum > left) {
		return 0, true
	}
	return sum, false
}

func isFinite(value float64) bool {
	return !math.IsNaN(value) && !math.IsInf(value, 0)
}
