package main

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func demoForTest(t *testing.T) *review {
	t.Helper()
	r, err := demoReview()
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestCaptureAndAnnotateDemo(t *testing.T) {
	r := demoForTest(t)
	if len(r.Files) != 5 || len(r.changedLines()) != 27 {
		t.Fatal("incomplete demo inventory")
	}
	var context, deletions, shared int
	for _, f := range r.Files {
		if f.Context && len(f.Symbols) > 0 {
			context++
		}
		for _, block := range f.Hunks {
			if block.Block == nil || len(block.Block.Requirements) == 0 {
				t.Fatalf("demo block %q lacks an assignment", block.ID)
			}
			if len(block.Block.Requirements) > 1 {
				shared++
			}
			for _, row := range block.Lines {
				if row.Kind == "-" {
					deletions++
				}
			}
		}
	}
	if context != 1 || deletions == 0 || shared != 1 {
		t.Fatalf("incomplete demo: %d context files, %d deletions, %d shared blocks", context, deletions, shared)
	}
}

func TestAnnotationTemplate(t *testing.T) {
	dir := t.TempDir()
	h := &hunk{ID: "block", Lines: []*line{{ID: "line", Kind: "+", Text: "new()"}}}
	r := &review{Snapshot: "snapshot", Files: []*file{{Hunks: []*hunk{h}}}, Features: []feature{}, Edges: []edge{}}
	snapshot := filepath.Join(dir, "snapshot.json")
	template := filepath.Join(dir, "annotations.json")
	out := filepath.Join(dir, "review.html")
	if err := writeJSON(snapshot, r); err != nil {
		t.Fatal(err)
	}
	if err := run([]string{"template", "--snapshot", snapshot, "--out", template}); err != nil {
		t.Fatal(err)
	}
	var a annotations
	if err := loadJSON(template, &a, true); err != nil {
		t.Fatal(err)
	}
	if _, ok := a.Blocks[h.ID]; a.Snapshot != r.Snapshot || !ok || len(a.Blocks) != 1 {
		t.Fatalf("template does not match snapshot: %#v", a)
	}
	args := []string{"render", "--snapshot", snapshot, "--annotations", template, "--out", out}
	if err := run(args); err != nil {
		t.Fatal(err)
	}

	a.Features = []feature{{ID: "launch", Name: "Launch"}}
	a.Blocks[h.ID] = blockAnnotation{
		Title: "Start the program", Requirements: []string{"launch"},
		Rationale: map[string]rationale{"launch": {Intent: "Start at the new entry point.", Evidence: "The block adds new()."}},
	}
	if err := writeJSON(template, a); err != nil {
		t.Fatal(err)
	}
	if err := run(args); err != nil {
		t.Fatal(err)
	}
	rendered, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Contains(rendered, []byte("Start at the new entry point.")) {
		t.Fatal("rendered review is missing the block explanation")
	}
}

func TestAnnotationValidation(t *testing.T) {
	for _, scenario := range []struct {
		name, snapshot, id string
		block              blockAnnotation
	}{
		{"snapshot mismatch", "wrong", "block", blockAnnotation{}},
		{"unknown block", "expected", "wrong", blockAnnotation{}},
		{"unknown requirement", "expected", "block", blockAnnotation{Title: "Start program", Requirements: []string{"missing"}}},
		{"rationale outside block", "expected", "block", blockAnnotation{Rationale: map[string]rationale{"run": {Intent: "Run it", Evidence: "The caller"}}}},
		{"missing rationale", "expected", "block", blockAnnotation{Title: "Start program", Requirements: []string{"run"}}},
		{"incomplete rationale", "expected", "block", blockAnnotation{Title: "Start program", Requirements: []string{"run"}, Rationale: map[string]rationale{"run": {Intent: "Run it"}}}},
	} {
		t.Run(scenario.name, func(t *testing.T) {
			r := &review{Snapshot: "expected", Files: []*file{{Hunks: []*hunk{{ID: "block"}}}}}
			a := &annotations{Snapshot: scenario.snapshot,
				Features: []feature{{ID: "run", Name: "Run"}},
				Blocks:   map[string]blockAnnotation{scenario.id: scenario.block}}
			if err := annotate(r, a, nil); err == nil {
				t.Fatal("accepted invalid annotations")
			}
		})
	}
}

func TestLegacyAnnotation(t *testing.T) {
	row := &line{ID: "line", Features: []string{"unassigned"}}
	block := &hunk{ID: "block", Lines: []*line{row}}
	r := &review{Snapshot: "expected", Files: []*file{{Hunks: []*hunk{block}}}}
	a := &annotations{Snapshot: r.Snapshot, Features: []feature{{ID: "run", Name: "Run"}},
		Assignments:  map[string][]string{"line": {"run"}},
		Explanations: map[string]map[string]string{"block": {"run": "Legacy rationale."}}}
	if err := annotate(r, a, nil); err != nil {
		t.Fatal(err)
	}
	if len(row.Features) != 1 || row.Features[0] != "run" || block.Explanations["run"] != "Legacy rationale." {
		t.Fatal("existing line mappings or explanations were lost")
	}
}

func TestRenderDemoAndEscapeSource(t *testing.T) {
	result := filepath.Join(t.TempDir(), "demo.html")
	if err := run([]string{"render", "--demo", "--out", result}); err != nil {
		t.Fatal(err)
	}
	rendered, err := os.ReadFile(result)
	if err != nil {
		t.Fatal(err)
	}
	asset, err := os.ReadFile("examples/demo/demo.html")
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(asset, rendered) {
		t.Fatal("checked-in demo is stale; regenerate it with review-graph render")
	}
	escaped, err := json.Marshal("</script>&")
	if err != nil || bytes.ContainsAny(escaped, "<>&") {
		t.Fatalf("HTML-unsafe embedded JSON: %s (%v)", escaped, err)
	}
}

func TestStaticServer(t *testing.T) {
	const host = "127.0.0.1:12345"
	const prefix = "/example-session/"
	page := viewerPage([]byte(`{"snapshot":"demo"}`))
	handler := staticReview(host, prefix, page)
	request := func(method, path, requestHost string, want int) *httptest.ResponseRecorder {
		t.Helper()
		req := httptest.NewRequest(method, "http://"+requestHost+path, nil)
		res := httptest.NewRecorder()
		handler.ServeHTTP(res, req)
		if res.Code != want {
			t.Fatalf("%s %s: status %d, want %d", method, path, res.Code, want)
		}
		return res
	}
	res := request(http.MethodGet, prefix, host, http.StatusOK)
	if !bytes.Equal(res.Body.Bytes(), page) || !strings.HasPrefix(res.Header().Get("Content-Type"), "text/html") {
		t.Fatal("server did not return the static viewer")
	}
	if res := request(http.MethodHead, prefix, host, http.StatusOK); res.Body.Len() > 0 {
		t.Fatal("HEAD should not return a body")
	}
	request(http.MethodGet, "/", host, http.StatusNotFound)
	request(http.MethodGet, prefix, "example.invalid", http.StatusNotFound)
	request(http.MethodGet, prefix+"state", host, http.StatusNotFound)
	request(http.MethodPost, prefix, host, http.StatusMethodNotAllowed)
}
