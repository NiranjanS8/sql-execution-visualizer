package execution

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/eval"
	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/sqlparse"
)

// Join combines two inputs with a nested-loop strategy: the right input is
// materialized once, then every left row is matched against it. An INNER JOIN
// emits only matched pairs. A LEFT JOIN also emits one NULL-extended row for
// each left row with no match.
//
// A predicate that is FALSE or NULL is not a match. Rows are concatenated left
// first, right second, matching the schema built by catalog.JoinSchema.
type Join struct {
	left      Operator
	right     Operator
	kind      sqlparse.JoinKind
	predicate sqlparse.Expression
	schema    catalog.Schema

	rightWidth int
	nullRight  catalog.Row
	probe      catalog.Row

	rightRows []catalog.Row
	loaded    bool
	loadErr   error

	leftRow    catalog.Row
	leftValid  bool
	rightIndex int
	matched    bool
}

// NewJoin returns an operator over two inputs. Both inputs and the predicate must
// be non-nil, and kind must be INNER or LEFT.
func NewJoin(
	left, right Operator,
	kind sqlparse.JoinKind,
	predicate sqlparse.Expression,
) (Operator, error) {
	if left == nil || right == nil {
		return nil, fmt.Errorf("execution: join requires two inputs")
	}
	if kind != sqlparse.JoinInner && kind != sqlparse.JoinLeft {
		return nil, fmt.Errorf("execution: unsupported join kind %q", kind)
	}
	if predicate == nil {
		return nil, fmt.Errorf("execution: join has no predicate")
	}

	schema, err := catalog.JoinSchema(left.Schema(), right.Schema(), kind == sqlparse.JoinLeft)
	if err != nil {
		return nil, fmt.Errorf("execution: join schema: %w", err)
	}

	rightWidth := right.Schema().Len()
	return &Join{
		left:       left,
		right:      right,
		kind:       kind,
		predicate:  predicate,
		schema:     schema,
		rightWidth: rightWidth,
		nullRight:  make(catalog.Row, rightWidth),
		probe:      make(catalog.Row, 0, left.Schema().Len()+rightWidth),
	}, nil
}

func (j *Join) Schema() catalog.Schema { return j.schema }

func (j *Join) Next(ctx context.Context) (catalog.Row, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}

	if !j.loaded {
		j.loaded = true
		j.loadErr = j.materialize(ctx)
	}
	if j.loadErr != nil {
		return nil, j.loadErr
	}

	for {
		if err := ctx.Err(); err != nil {
			return nil, err
		}

		if !j.leftValid {
			row, err := j.left.Next(ctx)
			if err != nil {
				return nil, err
			}
			j.leftRow = row
			j.leftValid = true
			j.rightIndex = 0
			j.matched = false
		}

		for j.rightIndex < len(j.rightRows) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}

			rightRow := j.rightRows[j.rightIndex]
			j.rightIndex++

			j.fillProbe(j.leftRow, rightRow)
			ok, err := j.matches(j.probe)
			if err != nil {
				return nil, err
			}
			if ok {
				j.matched = true
				return j.combine(j.leftRow, rightRow), nil
			}
		}

		leftRow := j.leftRow
		j.leftValid = false
		if j.kind == sqlparse.JoinLeft && !j.matched {
			return j.extend(leftRow), nil
		}
	}
}

func (j *Join) materialize(ctx context.Context) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		row, err := j.right.Next(ctx)
		if errors.Is(err, io.EOF) {
			return nil
		}
		if err != nil {
			return err
		}
		j.rightRows = append(j.rightRows, row)
	}
}

func (j *Join) matches(row catalog.Row) (bool, error) {
	value, err := eval.Eval(j.predicate, row)
	if err != nil {
		return false, err
	}
	if value.IsNull() {
		return false, nil
	}

	matched, ok := value.AsBool()
	if !ok {
		pos := j.predicate.Position()
		return false, &eval.Error{
			Code:    eval.CodeTypeError,
			Message: fmt.Sprintf("Join predicate must be boolean, found %s.", value.Type()),
			Line:    pos.Line,
			Column:  pos.Column,
		}
	}
	return matched, nil
}

// fillProbe copies the pair into a reusable row for predicate evaluation. The
// probe is never returned, so matched pairs still receive their own row.
func (j *Join) fillProbe(left, right catalog.Row) {
	j.probe = j.probe[:0]
	j.probe = append(j.probe, left...)
	j.probe = append(j.probe, right...)
}

func (j *Join) combine(left, right catalog.Row) catalog.Row {
	row := make(catalog.Row, len(left)+len(right))
	copy(row, left)
	copy(row[len(left):], right)
	return row
}

func (j *Join) extend(left catalog.Row) catalog.Row {
	row := make(catalog.Row, len(left)+j.rightWidth)
	copy(row, left)
	copy(row[len(left):], j.nullRight)
	return row
}
