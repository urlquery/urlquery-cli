package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"text/tabwriter"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// Comparing asks the API for A compared with B, and the summary lists only
// what differs.
func TestReportCompare(t *testing.T) {
	var path string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		w.Write([]byte(`{"success":true,"data":{"a":{"report_id":"a"},"b":{"report_id":"b"}}}`))
	}))
	t.Cleanup(server.Close)
	if _, err := api.New("key", api.BaseURL(server.URL)).CompareReports(t.Context(), "a", "b"); err != nil || !strings.HasSuffix(path, "/reports/a/compare/b") {
		t.Fatalf("path %q err %v", path, err)
	}

	var out bytes.Buffer
	w := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	printComparison(w, api.Comparison{
		Page:      []api.Fact{{Name: "Title", A: "Old", B: "New", Changed: true}, {Name: "IP", A: "192.0.2.1", B: "192.0.2.1"}},
		Resources: []api.Resource{{Kind: api.KindRenamed, URL: "https://example.com/v2.js", PreviousURL: "https://example.com/v1.js"}},
		Hosts:     []api.Item{{Kind: api.KindNew, Value: "new.example"}},
	})
	w.Flush()
	text := out.String()
	for _, want := range []string{"Old → New", "renamed", "from https://example.com/v1.js", "new.example"} {
		if !strings.Contains(text, want) {
			t.Errorf("summary lacks %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "192.0.2.1") {
		t.Errorf("summary lists an unchanged fact:\n%s", text)
	}
}
