package api

import (
	"bytes"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"sync"
	"testing"
)

// buildUploadBody prepares a multipart import request before goroutines start.
// Testing helpers must not be called from a goroutine that is not the test's own.
func buildUploadBody(
	t *testing.T,
	fields map[string]string,
	filename string,
	content []byte,
) ([]byte, string) {
	t.Helper()

	var body bytes.Buffer
	writer := multipart.NewWriter(&body)

	part, err := writer.CreateFormFile("file", filename)
	if err != nil {
		t.Fatalf("create file part: %v", err)
	}
	if _, err := part.Write(content); err != nil {
		t.Fatalf("write file part: %v", err)
	}
	for key, value := range fields {
		if err := writer.WriteField(key, value); err != nil {
			t.Fatalf("write field %q: %v", key, err)
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatalf("close multipart writer: %v", err)
	}

	return body.Bytes(), writer.FormDataContentType()
}

func TestConcurrentImportsAndQueries(t *testing.T) {
	handler := newQueryTestHandler(t, nil)

	const importCount = 8
	const queryCount = 16

	type uploadRequest struct {
		body        []byte
		contentType string
	}

	uploads := make([]uploadRequest, importCount)
	for i := range uploads {
		body, contentType := buildUploadBody(t,
			map[string]string{"datasetName": fmt.Sprintf("concurrent import %d", i)},
			"people.csv",
			[]byte("id,name,active\n1,Ada,true\n2,Grace,false\n"),
		)
		uploads[i] = uploadRequest{body: body, contentType: contentType}
	}

	queryBody, err := json.Marshal(queryRequestDTO{
		DatasetID: "samples",
		SQL:       "SELECT name FROM employees ORDER BY name LIMIT 4",
	})
	if err != nil {
		t.Fatalf("encode query: %v", err)
	}

	var wg sync.WaitGroup
	failures := make(chan error, importCount+queryCount)

	for i, upload := range uploads {
		wg.Add(1)
		go func(index int, request uploadRequest) {
			defer wg.Done()

			req := httptest.NewRequest(http.MethodPost, "/api/v1/datasets", bytes.NewReader(request.body))
			req.Header.Set("Content-Type", request.contentType)
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)

			if recorder.Code != http.StatusCreated {
				failures <- fmt.Errorf("import %d: status %d: %s", index, recorder.Code, recorder.Body.String())
				return
			}

			var detail datasetDetailDTO
			if err := json.Unmarshal(recorder.Body.Bytes(), &detail); err != nil {
				failures <- fmt.Errorf("import %d: decode response: %w", index, err)
				return
			}
			if detail.ID == "" || detail.TableCount != 1 || len(detail.Tables) != 1 {
				failures <- fmt.Errorf("import %d: unexpected dataset %+v", index, detail)
			}
		}(i, upload)
	}

	for i := 0; i < queryCount; i++ {
		wg.Add(1)
		go func(index int) {
			defer wg.Done()

			req := httptest.NewRequest(http.MethodPost, "/api/v1/queries", bytes.NewReader(queryBody))
			req.Header.Set("Content-Type", "application/json")
			recorder := httptest.NewRecorder()
			handler.ServeHTTP(recorder, req)

			if recorder.Code != http.StatusOK {
				failures <- fmt.Errorf("query %d: status %d: %s", index, recorder.Code, recorder.Body.String())
				return
			}

			var result queryResponseDTO
			if err := json.Unmarshal(recorder.Body.Bytes(), &result); err != nil {
				failures <- fmt.Errorf("query %d: decode response: %w", index, err)
				return
			}
			if result.Status != "completed" || result.RowCount != 4 {
				failures <- fmt.Errorf("query %d: status %q, rowCount %d; want completed and 4", index, result.Status, result.RowCount)
				return
			}
			if result.Execution.RootID == "" || len(result.Execution.Nodes) == 0 {
				failures <- fmt.Errorf("query %d: missing execution trace", index)
			}
		}(i)
	}

	wg.Wait()
	close(failures)

	for err := range failures {
		t.Error(err)
	}
	if t.Failed() {
		return
	}

	listed := decodeBody[datasetListDTO](t,
		doRequest(t, handler, http.MethodGet, "/api/v1/datasets", nil))
	if len(listed.Datasets) != importCount+1 {
		t.Fatalf("datasets = %d, want %d", len(listed.Datasets), importCount+1)
	}

	for _, entry := range listed.Datasets {
		if entry.ID == "samples" {
			continue
		}
		if len(entry.Tables) != 1 {
			t.Fatalf("dataset %q tables = %d, want 1", entry.ID, len(entry.Tables))
		}

		result := decodeBody[queryResponseDTO](t, doJSON(t, handler, queryRequestDTO{
			DatasetID: entry.ID,
			SQL:       fmt.Sprintf("SELECT COUNT(*) AS total FROM %s", entry.Tables[0].Name),
		}))
		if result.RowCount != 1 || result.Rows[0][0] != "2" {
			t.Errorf("dataset %q count = %+v, want one row containing \"2\"", entry.ID, result.Rows)
		}
	}
}
