package query

import (
	"context"
	"fmt"
	"sync"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/metrics"
)

func TestConcurrentExecutionsAreIsolated(t *testing.T) {
	runner := NewRunner(DefaultLimits())
	tables := sampleTables()

	const workers = 24

	var wg sync.WaitGroup
	runIDs := make(chan string, workers)
	failures := make(chan error, workers)

	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func(threshold int64) {
			defer wg.Done()

			sql := fmt.Sprintf(
				"SELECT name FROM employees WHERE salary > %d ORDER BY name LIMIT 3",
				threshold,
			)
			result, err := runner.Execute(context.Background(), sql, tables)
			if err != nil {
				failures <- fmt.Errorf("threshold %d: %w", threshold, err)
				return
			}
			if result.Status != metrics.StatusCompleted {
				failures <- fmt.Errorf("threshold %d: status %q, want completed", threshold, result.Status)
				return
			}
			if len(result.Trace.Nodes) == 0 || result.Trace.RootID == "" {
				failures <- fmt.Errorf("threshold %d: missing execution trace", threshold)
				return
			}
			runIDs <- result.RunID
		}(int64(100_000 + i*1_000))
	}

	wg.Wait()
	close(runIDs)
	close(failures)

	for err := range failures {
		t.Error(err)
	}

	seen := make(map[string]struct{}, workers)
	for id := range runIDs {
		if id == "" {
			t.Error("empty run ID")
			continue
		}
		if _, duplicate := seen[id]; duplicate {
			t.Errorf("duplicate run ID %q", id)
		}
		seen[id] = struct{}{}
	}
	if len(seen) != workers {
		t.Errorf("unique run IDs = %d, want %d", len(seen), workers)
	}
}
