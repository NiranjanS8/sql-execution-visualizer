package dataset

import (
	"fmt"
	"sync"
	"testing"

	"github.com/NiranjanS8/sql-execution-visualizer/backend/internal/catalog"
)

func TestStoreConcurrentCreateGetListDelete(t *testing.T) {
	store := NewStore()

	schema, err := catalog.NewSchema(catalog.ColumnDef{Name: "id", Type: catalog.TypeInteger})
	if err != nil {
		t.Fatalf("NewSchema: %v", err)
	}

	const workers = 8
	const iterations = 20

	var wg sync.WaitGroup
	failures := make(chan error, workers*iterations)

	for worker := 0; worker < workers; worker++ {
		wg.Add(1)
		go func(worker int) {
			defer wg.Done()

			for i := 0; i < iterations; i++ {
				name := fmt.Sprintf("worker_%d_%d", worker, i)
				table := &catalog.Table{
					ID:     catalog.TableID(name),
					Name:   name,
					Schema: schema,
					Rows:   []catalog.Row{{catalog.Int(int64(worker))}},
				}

				created, err := store.Create(name, Source{}, table)
				if err != nil {
					failures <- fmt.Errorf("create %q: %w", name, err)
					return
				}
				if _, ok := store.Get(created.ID); !ok {
					failures <- fmt.Errorf("get %q after create: not found", created.ID)
					return
				}
				if entries := store.List(); len(entries) == 0 {
					failures <- fmt.Errorf("list after creating %q: empty", created.ID)
					return
				}
				if i%2 == 0 {
					if err := store.Delete(created.ID); err != nil {
						failures <- fmt.Errorf("delete %q: %w", created.ID, err)
						return
					}
				}
			}
		}(worker)
	}

	wg.Wait()
	close(failures)

	for err := range failures {
		t.Error(err)
	}
	if t.Failed() {
		return
	}

	want := workers * iterations / 2
	if got := store.Len(); got != want {
		t.Errorf("Len() = %d, want %d", got, want)
	}
}
