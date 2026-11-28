package cmd

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
)

func TestAddIndicatorsSendsBatchesOf500(t *testing.T) {
	var sizes []int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body struct{ Indicators []string }
		_ = json.NewDecoder(r.Body).Decode(&body)
		sizes = append(sizes, len(body.Indicators))
		w.Write([]byte(`{"success":true,"data":{"added":[{"kind":"domain","value":"a.example"}],"skipped":[]}}`))
	}))
	t.Cleanup(server.Close)
	values := make([]string, 1001)
	for i := range values {
		values[i] = "a.example"
	}
	result, err := addIndicators(t.Context(), api.New("key", api.BaseURL(server.URL)), "w1", values)
	if err != nil || len(sizes) != 3 || sizes[0] != 500 || sizes[2] != 1 || len(result.Added) != 3 {
		t.Fatalf("sizes %v added %d err %v", sizes, len(result.Added), err)
	}
}

func TestPageMonitorFlagsSendOnlyGivenFields(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().AddFlagSet(pageMonitorUpdateCmd.Flags())
	if err := cmd.Flags().Parse([]string{"--interval", "weekly", "--ignore", "", "--changed", "page=major"}); err != nil {
		t.Fatal(err)
	}
	request := pageMonitorFlags(cmd)
	data, _ := json.Marshal(request)
	if want := `{"interval":"weekly","checks":null,"new":null,"changed":{"page":"major"},"only":null,"ignore":[]}`; string(data) != want {
		t.Fatalf("request %s, want %s", data, want)
	}
	if request.Name != nil || request.Checks != nil || request.Interval == nil || *request.Interval != "weekly" || request.Changed["page"] != "major" {
		t.Fatalf("request %+v", request)
	}
}
