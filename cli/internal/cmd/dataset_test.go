package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"strings"
	"testing"
)

// ==================== Command structure ====================

func TestDatasetCmd_Subcommands(t *testing.T) {
	cmd := newDatasetCmd()
	expected := map[string]bool{
		"list": false, "get": false, "create": false,
		"delete": false, "export": false, "upload": false,
	}
	for _, sub := range cmd.Commands() {
		if _, ok := expected[sub.Name()]; ok {
			expected[sub.Name()] = true
		}
	}
	for name, found := range expected {
		if !found {
			t.Errorf("dataset missing subcommand %q", name)
		}
	}
}

func TestDatasetCmd_UseField(t *testing.T) {
	cmd := newDatasetCmd()
	if cmd.Use != "datasets" {
		t.Errorf("expected Use=datasets, got %q", cmd.Use)
	}
}

func TestDatasetCmd_SubcommandCount(t *testing.T) {
	cmd := newDatasetCmd()
	if got := len(cmd.Commands()); got != 6 {
		t.Errorf("expected 6 subcommands, got %d", got)
	}
}

// ==================== dataset list flags ====================

func TestDatasetListCmd_Flags(t *testing.T) {
	cmd := newDatasetListCmd()
	tests := []struct {
		name   string
		defVal string
		short  string
	}{
		{"limit", "100", "n"},
		{"name-contains", "", ""},
		{"output", "", "o"},
	}
	for _, tc := range tests {
		f := cmd.Flags().Lookup(tc.name)
		if f == nil {
			t.Errorf("flag --%s not found", tc.name)
			continue
		}
		if f.DefValue != tc.defVal {
			t.Errorf("flag --%s: expected default %q, got %q", tc.name, tc.defVal, f.DefValue)
		}
		if tc.short != "" && f.Shorthand != tc.short {
			t.Errorf("flag --%s: expected shorthand %q, got %q", tc.name, tc.short, f.Shorthand)
		}
	}
}

func TestDatasetListCmd_UseField(t *testing.T) {
	cmd := newDatasetListCmd()
	if cmd.Use != "list" {
		t.Errorf("expected Use=list, got %q", cmd.Use)
	}
}

// datasetPagesServer serves GET /api/v2/datasets as two pages of two datasets
// and records each request's query.
func datasetPagesServer(t *testing.T, queries *[]map[string][]string) string {
	t.Helper()
	pages := map[string]map[string]any{
		"": {
			"items":       []map[string]any{{"id": "11111111-1111-1111-1111-111111111111", "name": "first"}, {"id": "22222222-2222-2222-2222-222222222222", "name": "second"}},
			"next_cursor": "page-2",
		},
		"page-2": {
			"items":       []map[string]any{{"id": "33333333-3333-3333-3333-333333333333", "name": "third"}, {"id": "44444444-4444-4444-4444-444444444444", "name": "fourth"}},
			"next_cursor": nil,
		},
	}
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v2/datasets" || r.Method != http.MethodGet {
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
			return
		}
		*queries = append(*queries, r.URL.Query())
		page, ok := pages[r.URL.Query().Get("cursor")]
		if !ok {
			t.Errorf("unexpected cursor %q", r.URL.Query().Get("cursor"))
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(page)
	})
	return ts.URL
}

func TestDatasetListFollowsCursorUpToLimit(t *testing.T) {
	var queries []map[string][]string
	defer setupTestEnv(t, datasetPagesServer(t, &queries))()
	flagOutputFormat = "json"

	out := captureStdout(t, func() {
		cmd := newDatasetListCmd()
		cmd.SetArgs([]string{"--limit", "3", "--name-contains", "set"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("execute: %v", err)
		}
	})

	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	var names []string
	for _, ds := range got {
		names = append(names, ds["name"].(string))
	}
	if strings.Join(names, ",") != "first,second,third" {
		t.Errorf("listed %v, want the first three datasets", names)
	}
	if len(queries) != 2 {
		t.Fatalf("made %d requests, want 2", len(queries))
	}
	for i, q := range queries {
		if q["page_size"][0] != "3" || q["name_contains"][0] != "set" {
			t.Errorf("request %d query %v, want page_size=3 and name_contains=set", i, q)
		}
	}
	if q := queries[1]["cursor"]; len(q) != 1 || q[0] != "page-2" {
		t.Errorf("second request cursor %v, want the first page's next_cursor", q)
	}
}

func TestDatasetListPrintsAnEmptyArray(t *testing.T) {
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"items":[],"next_cursor":null}`))
	})
	defer setupTestEnv(t, ts.URL)()
	flagOutputFormat = "json"

	out := captureStdout(t, func() {
		cmd := newDatasetListCmd()
		cmd.SetArgs([]string{"--name-contains", "nothing-matches"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("execute: %v", err)
		}
	})
	if got := strings.TrimSpace(out); got != "[]" {
		t.Errorf("output = %q, want []", got)
	}
}

func TestResolveDatasetByNameReadsOnePage(t *testing.T) {
	var queries []map[string][]string
	defer setupTestEnv(t, datasetPagesServer(t, &queries))()

	ds, err := resolveDataset(context.Background(), MustGetClient(), "first")
	if err != nil {
		t.Fatal(err)
	}
	if ds.Name != "first" {
		t.Errorf("resolved %q, want first", ds.Name)
	}
	if len(queries) != 1 || queries[0]["name"][0] != "first" || queries[0]["page_size"][0] != "1" {
		t.Errorf("queries %v, want one request with name=first and page_size=1", queries)
	}
}

// datasetV1OnlyServer answers like a server without GET /api/v2/datasets: a
// 404 there and the v1 list, as one page of two datasets, at /api/v1/datasets.
// It records the path and query of each request.
func datasetV1OnlyServer(t *testing.T, requests *[]string) string {
	t.Helper()
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		*requests = append(*requests, r.URL.Path+"?"+r.URL.RawQuery)
		if r.URL.Path != "/api/v1/datasets" {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode([]map[string]any{
			{"id": "11111111-1111-1111-1111-111111111111", "name": "first"},
			{"id": "22222222-2222-2222-2222-222222222222", "name": "second"},
		})
	})
	return ts.URL
}

func TestDatasetListFallsBackToV1(t *testing.T) {
	var requests []string
	defer setupTestEnv(t, datasetV1OnlyServer(t, &requests))()
	flagOutputFormat = "json"

	out := captureStdout(t, func() {
		cmd := newDatasetListCmd()
		cmd.SetArgs([]string{"--limit", "2", "--name-contains", "set"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("execute: %v", err)
		}
	})

	var got []map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	if len(got) != 2 || got[0]["name"] != "first" || got[1]["name"] != "second" {
		t.Errorf("listed %v, want first and second", got)
	}
	if len(requests) != 2 || !strings.HasPrefix(requests[0], "/api/v2/datasets?") ||
		!strings.HasPrefix(requests[1], "/api/v1/datasets?") ||
		!strings.Contains(requests[1], "limit=2") || !strings.Contains(requests[1], "name_contains=set") {
		t.Errorf("requests %v, want v2 then v1 with limit=2 and name_contains=set", requests)
	}
}

func TestResolveDatasetByNameFallsBackToV1(t *testing.T) {
	var requests []string
	defer setupTestEnv(t, datasetV1OnlyServer(t, &requests))()

	ds, err := resolveDataset(context.Background(), MustGetClient(), "first")
	if err != nil {
		t.Fatal(err)
	}
	if ds.Name != "first" {
		t.Errorf("resolved %q, want first", ds.Name)
	}
	if len(requests) != 2 || !strings.Contains(requests[1], "name=first") || !strings.Contains(requests[1], "limit=1") {
		t.Errorf("requests %v, want the v1 lookup with name=first and limit=1", requests)
	}
}

func TestResolveDatasetReportsOtherErrors(t *testing.T) {
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/v1/datasets" {
			t.Errorf("fell back to v1 after a non-404 error")
		}
		http.Error(w, `{"detail":"boom"}`, http.StatusInternalServerError)
	})
	defer setupTestEnv(t, ts.URL)()

	if _, err := resolveDataset(context.Background(), MustGetClient(), "first"); err == nil {
		t.Fatal("want an error")
	}
}

// ==================== dataset get flags ====================

func TestDatasetGetCmd_Flags(t *testing.T) {
	cmd := newDatasetGetCmd()
	f := cmd.Flags().Lookup("output")
	if f == nil {
		t.Fatal("--output flag not found")
	}
	if f.Shorthand != "o" {
		t.Errorf("expected shorthand 'o', got %q", f.Shorthand)
	}
}

func TestDatasetGetCmd_ExactArgs(t *testing.T) {
	cmd := newDatasetGetCmd()
	if err := cmd.Args(cmd, []string{}); err == nil {
		t.Error("expected error for 0 args")
	}
	if err := cmd.Args(cmd, []string{"my-dataset"}); err != nil {
		t.Errorf("expected no error for 1 arg, got %v", err)
	}
	if err := cmd.Args(cmd, []string{"a", "b"}); err == nil {
		t.Error("expected error for 2 args")
	}
}

func TestDatasetGetCmd_UseField(t *testing.T) {
	cmd := newDatasetGetCmd()
	if cmd.Use != "get NAME_OR_ID" {
		t.Errorf("expected Use='get NAME_OR_ID', got %q", cmd.Use)
	}
}

// ==================== dataset create flags ====================

func TestDatasetCreateCmd_Flags(t *testing.T) {
	cmd := newDatasetCreateCmd()
	flags := map[string]string{
		"name":        "",
		"description": "",
	}
	for name, defVal := range flags {
		f := cmd.Flags().Lookup(name)
		if f == nil {
			t.Errorf("flag --%s not found", name)
			continue
		}
		if f.DefValue != defVal {
			t.Errorf("flag --%s: expected default %q, got %q", name, defVal, f.DefValue)
		}
	}
}

func TestDatasetCreateCmd_RequiredName(t *testing.T) {
	cmd := newDatasetCreateCmd()
	f := cmd.Flags().Lookup("name")
	if f == nil {
		t.Fatal("--name flag not found")
	}
	ann := f.Annotations
	if ann == nil {
		t.Fatal("--name has no annotations (not marked required)")
	}
	if _, ok := ann["cobra_annotation_bash_completion_one_required_flag"]; !ok {
		t.Error("--name not marked as required")
	}
}

func TestDatasetCreateCmd_UseField(t *testing.T) {
	cmd := newDatasetCreateCmd()
	if cmd.Use != "create" {
		t.Errorf("expected Use=create, got %q", cmd.Use)
	}
}

// ==================== dataset delete flags ====================

func TestDatasetDeleteCmd_Flags(t *testing.T) {
	cmd := newDatasetDeleteCmd()
	f := cmd.Flags().Lookup("yes")
	if f == nil {
		t.Fatal("--yes flag not found")
	}
	if f.DefValue != "false" {
		t.Errorf("expected default false, got %q", f.DefValue)
	}
}

func TestDatasetDeleteCmd_ExactArgs(t *testing.T) {
	cmd := newDatasetDeleteCmd()
	if err := cmd.Args(cmd, []string{}); err == nil {
		t.Error("expected error for 0 args")
	}
	if err := cmd.Args(cmd, []string{"my-dataset"}); err != nil {
		t.Errorf("expected no error for 1 arg, got %v", err)
	}
}

func TestDatasetDeleteCmd_UseField(t *testing.T) {
	cmd := newDatasetDeleteCmd()
	if cmd.Use != "delete NAME_OR_ID" {
		t.Errorf("expected Use='delete NAME_OR_ID', got %q", cmd.Use)
	}
}

// ==================== dataset export flags ====================

func TestDatasetExportCmd_Flags(t *testing.T) {
	cmd := newDatasetExportCmd()
	f := cmd.Flags().Lookup("limit")
	if f == nil {
		t.Fatal("--limit flag not found")
	}
	if f.DefValue != "100" {
		t.Errorf("expected default 100, got %q", f.DefValue)
	}
	if f.Shorthand != "n" {
		t.Errorf("expected shorthand 'n', got %q", f.Shorthand)
	}
}

func TestDatasetExportCmd_ExactArgs(t *testing.T) {
	cmd := newDatasetExportCmd()
	if err := cmd.Args(cmd, []string{}); err == nil {
		t.Error("expected error for 0 args")
	}
	if err := cmd.Args(cmd, []string{"ds"}); err == nil {
		t.Error("expected error for 1 arg")
	}
	if err := cmd.Args(cmd, []string{"ds", "out.json"}); err != nil {
		t.Errorf("expected no error for 2 args, got %v", err)
	}
}

func TestDatasetExportCmd_UseField(t *testing.T) {
	cmd := newDatasetExportCmd()
	if cmd.Use != "export NAME_OR_ID OUTPUT_FILE" {
		t.Errorf("expected Use='export NAME_OR_ID OUTPUT_FILE', got %q", cmd.Use)
	}
}

// ==================== dataset upload flags ====================

func TestDatasetUploadCmd_Flags(t *testing.T) {
	cmd := newDatasetUploadCmd()
	flags := map[string]string{
		"name":        "",
		"description": "",
	}
	for name, defVal := range flags {
		f := cmd.Flags().Lookup(name)
		if f == nil {
			t.Errorf("flag --%s not found", name)
			continue
		}
		if f.DefValue != defVal {
			t.Errorf("flag --%s: expected default %q, got %q", name, defVal, f.DefValue)
		}
	}
}

func TestDatasetUploadCmd_RequiredName(t *testing.T) {
	cmd := newDatasetUploadCmd()
	f := cmd.Flags().Lookup("name")
	ann := f.Annotations
	if ann == nil {
		t.Fatal("--name has no annotations (not marked required)")
	}
	if _, ok := ann["cobra_annotation_bash_completion_one_required_flag"]; !ok {
		t.Error("--name not marked as required")
	}
}

func TestDatasetUploadCmd_ExactArgs(t *testing.T) {
	cmd := newDatasetUploadCmd()
	if err := cmd.Args(cmd, []string{}); err == nil {
		t.Error("expected error for 0 args")
	}
	if err := cmd.Args(cmd, []string{"data.json"}); err != nil {
		t.Errorf("expected no error for 1 arg, got %v", err)
	}
}

func TestDatasetUploadCmd_UseField(t *testing.T) {
	cmd := newDatasetUploadCmd()
	if cmd.Use != "upload FILE_PATH" {
		t.Errorf("expected Use='upload FILE_PATH', got %q", cmd.Use)
	}
}

// With --if-not-exists, a 409 from the create returns the dataset that has
// the name, in the create output's shape.
func TestDatasetCreateIfNotExistsReturnsExisting(t *testing.T) {
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/datasets":
			w.Header().Set("retry-after-ms", "1")
			w.WriteHeader(http.StatusConflict)
			_, _ = w.Write([]byte(`{"detail":"Dataset with this name already exists."}`))
		case r.Method == http.MethodGet && r.URL.Path == "/api/v2/datasets":
			if got := r.URL.Query().Get("name"); got != "qa" {
				t.Errorf("name filter = %q, want qa", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"items": []map[string]any{
				{"id": "11111111-1111-1111-1111-111111111111", "name": "qa-old"},
				{"id": "22222222-2222-2222-2222-222222222222", "name": "qa", "description": "existing"},
			}})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})

	out := captureStdout(t, func() {
		if _, err := executeCommand(t, "--api-key", "k", "--api-url", ts.URL,
			"datasets", "create", "--name", "qa", "--if-not-exists"); err != nil {
			t.Fatalf("execute: %v", err)
		}
	})
	var got map[string]any
	if err := json.Unmarshal([]byte(out), &got); err != nil {
		t.Fatalf("decoding output: %v\n%s", err, out)
	}
	if got["status"] != "exists" || got["id"] != "22222222-2222-2222-2222-222222222222" || got["name"] != "qa" || got["description"] != "existing" {
		t.Errorf("output = %v, want the existing dataset qa with status exists", got)
	}
	if _, ok := got["created_at"]; !ok {
		t.Errorf("output = %v, want the create output's created_at field", got)
	}
}

// ==================== dataset upload ====================

func TestDatasetUploadKeepsMetadataAndNulls(t *testing.T) {
	var examples []map[string]any
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/datasets":
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "11111111-1111-1111-1111-111111111111", "name": "ds"})
		case r.Method == http.MethodPost && r.URL.Path == "/api/v1/examples":
			var body map[string]any
			dec := json.NewDecoder(r.Body)
			dec.UseNumber()
			if err := dec.Decode(&body); err != nil {
				t.Errorf("decoding example body: %v", err)
			}
			examples = append(examples, body)
			_ = json.NewEncoder(w).Encode(map[string]any{"id": "22222222-2222-2222-2222-222222222222"})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer setupTestEnv(t, ts.URL)()

	path := t.TempDir() + "/data.json"
	data := `[{"inputs":{"q":"a"},"outputs":{"answer":{"value":1,"note":null}},"metadata":{"source":"eval","tags":["x"],"source_id":9007199254740993}},
	          {"inputs":{"q":"b"},"outputs":{"answer":2}},
	          {"text":"flat","metadata":{"dataset_split":["train"]}}]`
	if err := os.WriteFile(path, []byte(data), 0o600); err != nil {
		t.Fatal(err)
	}

	captureStdout(t, func() {
		cmd := newDatasetUploadCmd()
		cmd.SetArgs([]string{path, "--name", "ds"})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("execute: %v", err)
		}
	})

	if len(examples) != 3 {
		t.Fatalf("created %d examples, want 3", len(examples))
	}
	first := examples[0]
	md, _ := first["metadata"].(map[string]any)
	if md["source"] != "eval" {
		t.Errorf("first example metadata = %v, want the file's metadata", first["metadata"])
	}
	if got := fmt.Sprint(md["source_id"]); got != "9007199254740993" {
		t.Errorf("metadata source_id = %s, want 9007199254740993 exactly", got)
	}
	answer, _ := first["outputs"].(map[string]any)["answer"].(map[string]any)
	if v, ok := answer["note"]; !ok || v != nil {
		t.Errorf("first example outputs.answer = %v, want note kept as null", answer)
	}
	if _, ok := examples[1]["metadata"]; ok {
		t.Errorf("second example sent metadata %v, want none", examples[1]["metadata"])
	}
	flat := examples[2]
	if _, ok := flat["metadata"]; ok {
		t.Errorf("flat row sent example metadata %v, want it kept inside inputs", flat["metadata"])
	}
	if inp, _ := flat["inputs"].(map[string]any); inp["metadata"] == nil {
		t.Errorf("flat row inputs = %v, want its metadata key kept", flat["inputs"])
	}
}

func TestDatasetExportKeepsMetadata(t *testing.T) {
	const dsID = "11111111-1111-1111-1111-111111111111"
	ts := newTestServer(t, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/datasets/"+dsID:
			_ = json.NewEncoder(w).Encode(map[string]any{"id": dsID, "name": "ds"})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/examples" && r.URL.Query().Get("offset") != "" && r.URL.Query().Get("offset") != "0":
			_ = json.NewEncoder(w).Encode([]map[string]any{})
		case r.Method == http.MethodGet && r.URL.Path == "/api/v1/examples":
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"id": "22222222-2222-2222-2222-222222222222", "inputs": map[string]any{"q": "a"}, "outputs": map[string]any{"answer": 1}, "metadata": map[string]any{"source": "eval", "source_id": json.Number("9007199254740993")}},
				{"id": "33333333-3333-3333-3333-333333333333", "inputs": map[string]any{"q": "b"}, "outputs": map[string]any{"answer": 2}},
			})
		default:
			t.Errorf("unexpected request %s %s", r.Method, r.URL.Path)
			http.NotFound(w, r)
		}
	})
	defer setupTestEnv(t, ts.URL)()

	path := t.TempDir() + "/out.json"
	captureStdout(t, func() {
		cmd := newDatasetExportCmd()
		cmd.SetArgs([]string{dsID, path})
		if err := cmd.Execute(); err != nil {
			t.Fatalf("execute: %v", err)
		}
	})

	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var rows []map[string]any
	if err := json.Unmarshal(raw, &rows); err != nil {
		t.Fatalf("decoding export: %v\n%s", err, raw)
	}
	if len(rows) != 2 {
		t.Fatalf("exported %d rows, want 2", len(rows))
	}
	if md, _ := rows[0]["metadata"].(map[string]any); md["source"] != "eval" {
		t.Errorf("first row metadata = %v, want the example's metadata", rows[0]["metadata"])
	}
	if !strings.Contains(string(raw), "9007199254740993") {
		t.Errorf("export lost integer precision:\n%s", raw)
	}
	if _, ok := rows[1]["metadata"]; ok {
		t.Errorf("second row has metadata %v, want none", rows[1]["metadata"])
	}
}
