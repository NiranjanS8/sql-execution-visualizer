package api

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

// smokeRequest performs one real HTTP request against the test server and
// decodes the JSON body. A failed status includes the response body so the
// failure is diagnosable from the test output alone.
func smokeRequest[T any](
	t *testing.T,
	client *http.Client,
	request *http.Request,
	wantStatus int,
) T {
	t.Helper()

	response, err := client.Do(request)
	if err != nil {
		t.Fatalf("%s %s: %v", request.Method, request.URL.Path, err)
	}
	defer func() { _ = response.Body.Close() }()

	data, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatalf("%s %s: read body: %v", request.Method, request.URL.Path, err)
	}
	if response.StatusCode != wantStatus {
		t.Fatalf("%s %s: status %d, want %d: %s",
			request.Method, request.URL.Path, response.StatusCode, wantStatus, data)
	}

	var body T
	if len(bytes.TrimSpace(data)) > 0 {
		if err := json.Unmarshal(data, &body); err != nil {
			t.Fatalf("%s %s: decode body %q: %v", request.Method, request.URL.Path, data, err)
		}
	}
	return body
}

func smokeJSONRequest(t *testing.T, url string, body any) *http.Request {
	t.Helper()

	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatalf("encode request: %v", err)
	}
	request, err := http.NewRequest(http.MethodPost, url, bytes.NewReader(encoded))
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	request.Header.Set("Content-Type", "application/json")
	return request
}

func smokeRequestFor(t *testing.T, method, url string) *http.Request {
	t.Helper()

	request, err := http.NewRequest(method, url, nil)
	if err != nil {
		t.Fatalf("build request: %v", err)
	}
	return request
}

func TestSmokeImportBrowseQueryAndTrace(t *testing.T) {
	server := httptest.NewServer(newQueryTestHandler(t, nil))
	defer server.Close()

	client := server.Client()
	base := server.URL + "/api/v1"

	health := smokeRequest[healthResponse](t, client,
		smokeRequestFor(t, http.MethodGet, base+"/health"), http.StatusOK)
	if health.Status != "ok" || health.Service != serviceName {
		t.Fatalf("health = %+v, want ok/%s", health, serviceName)
	}

	uploadBody, contentType := buildUploadBody(t,
		map[string]string{"datasetName": "Smoke Import"},
		"smoke.csv",
		[]byte("id,name,score\n1,Ada,10\n2,Grace,20\n3,Alan,30\n"),
	)
	importRequest, err := http.NewRequest(http.MethodPost, base+"/datasets", bytes.NewReader(uploadBody))
	if err != nil {
		t.Fatalf("build import request: %v", err)
	}
	importRequest.Header.Set("Content-Type", contentType)

	created := smokeRequest[datasetDetailDTO](t, client, importRequest, http.StatusCreated)
	if created.ID != "smoke-import" || created.TableCount != 1 || len(created.Tables) != 1 {
		t.Fatalf("created = %+v, want smoke-import with one table", created)
	}
	if created.Tables[0].ID != "smoke" || created.Tables[0].RowCount != 3 {
		t.Fatalf("created table = %+v, want smoke with 3 rows", created.Tables[0])
	}

	datasets := smokeRequest[datasetListDTO](t, client,
		smokeRequestFor(t, http.MethodGet, base+"/datasets"), http.StatusOK)
	if len(datasets.Datasets) != 2 {
		t.Fatalf("datasets = %d, want samples plus smoke-import", len(datasets.Datasets))
	}

	rows := smokeRequest[rowsPageDTO](t, client,
		smokeRequestFor(t, http.MethodGet, base+"/datasets/smoke-import/tables/smoke/rows?offset=0&limit=2"),
		http.StatusOK)
	if rows.TotalRows != 3 || len(rows.Rows) != 2 || !rows.HasMore {
		t.Fatalf("page = %+v, want 2 of 3 rows with more", rows)
	}
	if rows.Rows[0][1] != "Ada" || rows.Rows[0][2] != "10" {
		t.Errorf("first row = %+v, want Ada/10", rows.Rows[0])
	}

	result := smokeRequest[queryResponseDTO](t, client,
		smokeJSONRequest(t, base+"/queries", queryRequestDTO{
			DatasetID: "smoke-import",
			SQL:       "SELECT id, name, score FROM smoke ORDER BY score DESC LIMIT 10",
		}), http.StatusOK)
	if result.Status != "completed" || result.RowCount != 3 {
		t.Fatalf("query = status %q, rowCount %d; want completed and 3", result.Status, result.RowCount)
	}
	if result.Execution.RootID == "" || len(result.Execution.Nodes) == 0 || len(result.Execution.Edges) == 0 {
		t.Fatalf("execution trace is incomplete: %+v", result.Execution)
	}

	kinds := make(map[string]bool, len(result.Execution.Nodes))
	for _, node := range result.Execution.Nodes {
		kinds[node.Kind] = true
	}
	for _, want := range []string{"scan", "sort", "project", "limit"} {
		if !kinds[want] {
			t.Errorf("execution trace has no %s node: %+v", want, result.Execution.Nodes)
		}
	}
	if got := result.Rows[0][1]; got != "Alan" {
		t.Errorf("first sorted name = %#v, want Alan", got)
	}

	rejected := smokeRequest[errorEnvelope](t, client,
		smokeJSONRequest(t, base+"/queries", queryRequestDTO{
			DatasetID: "smoke-import",
			SQL:       "DELETE FROM smoke",
		}), http.StatusBadRequest)
	if rejected.Error.Code != "unsupported_syntax" {
		t.Errorf("DELETE code = %q, want unsupported_syntax", rejected.Error.Code)
	}

	unchanged := smokeRequest[rowsPageDTO](t, client,
		smokeRequestFor(t, http.MethodGet, base+"/datasets/smoke-import/tables/smoke/rows?offset=0&limit=50"),
		http.StatusOK)
	if unchanged.TotalRows != 3 || len(unchanged.Rows) != 3 {
		t.Fatalf("rows after rejected write = %d/%d, want 3/3", unchanged.TotalRows, len(unchanged.Rows))
	}
	if unchanged.Rows[0][1] != "Ada" {
		t.Errorf("rows changed after rejected DELETE: %+v", unchanged.Rows[0])
	}

	smokeRequest[struct{}](t, client,
		smokeRequestFor(t, http.MethodDelete, base+"/datasets/smoke-import"), http.StatusNoContent)

	missing := smokeRequest[errorEnvelope](t, client,
		smokeRequestFor(t, http.MethodGet, base+"/datasets/smoke-import"), http.StatusNotFound)
	if missing.Error.Code != "dataset_not_found" {
		t.Errorf("deleted dataset code = %q, want dataset_not_found", missing.Error.Code)
	}
}
