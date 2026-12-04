package api

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
)

func TestImportIgnoresClientSuppliedFilesystemPaths(t *testing.T) {
	handler := newTestHandler()

	secret := filepath.Join(t.TempDir(), "secret.csv")
	if err := os.WriteFile(secret, []byte("secret\n42\n"), 0o600); err != nil {
		t.Fatalf("write secret file: %v", err)
	}

	recorder := doMultipart(t, handler, "/api/v1/datasets", map[string]string{
		"path":     secret,
		"filePath": secret,
		"filename": secret,
	}, "", nil)

	if recorder.Code != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400: %s", recorder.Code, recorder.Body.String())
	}
	if got := decodeError(t, recorder).Error.Code; got != "invalid_request" {
		t.Errorf("code = %q, want invalid_request", got)
	}

	listed := decodeBody[datasetListDTO](t,
		doRequest(t, handler, http.MethodGet, "/api/v1/datasets", nil))
	if len(listed.Datasets) != 1 || listed.Datasets[0].ID != "samples" {
		t.Errorf("datasets = %+v, want only the seeded samples", listed.Datasets)
	}
}

func TestImportStripsDirectoryFromUploadedFilename(t *testing.T) {
	filenames := []string{
		"../../outside/people.csv",
		`..\..\outside\people.csv`,
	}

	for _, filename := range filenames {
		t.Run(filename, func(t *testing.T) {
			handler := newTestHandler()

			recorder := doMultipart(t, handler, "/api/v1/datasets", nil, filename,
				[]byte("id,name\n1,Ada\n"))
			if recorder.Code != http.StatusCreated {
				t.Fatalf("status = %d, want 201: %s", recorder.Code, recorder.Body.String())
			}

			created := decodeBody[datasetDetailDTO](t, recorder)
			if created.Source.Filename != "people.csv" {
				t.Errorf("source filename = %q, want people.csv", created.Source.Filename)
			}
			if created.TableCount != 1 || created.Tables[0].ID != "people" {
				t.Errorf("tables = %+v, want one table named people", created.Tables)
			}
		})
	}
}

func TestQueryRejectsWriteStatementsWithoutMutatingData(t *testing.T) {
	handler := newQueryTestHandler(t, nil)

	before := decodeBody[rowsPageDTO](t,
		doRequest(t, handler, http.MethodGet,
			"/api/v1/datasets/samples/tables/employees/rows?offset=0&limit=50", nil))

	statements := []string{
		"INSERT INTO employees VALUES (1)",
		"UPDATE employees SET name = 'x'",
		"DELETE FROM employees",
		"DROP TABLE employees",
		"ALTER TABLE employees ADD COLUMN x INTEGER",
		"CREATE TABLE x (id INTEGER)",
		"TRUNCATE TABLE employees",
	}

	for _, sql := range statements {
		t.Run(sql, func(t *testing.T) {
			recorder := doJSON(t, handler, queryRequestDTO{DatasetID: "samples", SQL: sql})
			if recorder.Code != http.StatusBadRequest {
				t.Fatalf("status = %d, want 400: %s", recorder.Code, recorder.Body.String())
			}
			if got := decodeError(t, recorder).Error.Code; got != "unsupported_syntax" && got != "parse_error" {
				t.Errorf("code = %q, want unsupported_syntax or parse_error", got)
			}
		})
	}

	after := decodeBody[rowsPageDTO](t,
		doRequest(t, handler, http.MethodGet,
			"/api/v1/datasets/samples/tables/employees/rows?offset=0&limit=50", nil))
	if after.TotalRows != before.TotalRows || len(after.Rows) != len(before.Rows) {
		t.Fatalf("row count changed from %d to %d", before.TotalRows, after.TotalRows)
	}
	for i := range before.Rows {
		for j := range before.Rows[i] {
			if before.Rows[i][j] != after.Rows[i][j] {
				t.Fatalf("cell %d,%d changed from %#v to %#v", i, j, before.Rows[i][j], after.Rows[i][j])
			}
		}
	}
}
