package api

import (
	"encoding/json"
	"os"
	"testing"
)

// The fixtures come from the API's own types; the monorepo's
// public/contract test keeps them current.

// A report overview decodes into the fields the summaries print.
func TestReportOverviewContract(t *testing.T) {
	var r ReportOverview
	if err := Decode(read(t, "testdata/overview.json"), &r); err != nil {
		t.Fatal(err)
	}
	if r.ID == "" || r.Date == "" || r.URL.Addr == "" || r.IP.Addr == "" || r.Alerts() != 4 {
		t.Errorf("%+v, %d alerts", r, r.Alerts())
	}
}

// The comparison model has every field the API sends: decoding and encoding
// it again gives the same JSON.
func TestComparisonContract(t *testing.T) {
	data := read(t, "testdata/comparison.json")
	var c Comparison
	if err := Decode(data, &c); err != nil {
		t.Fatal(err)
	}
	again, err := json.Marshal(c)
	if err != nil {
		t.Fatal(err)
	}
	var want, got any
	_ = json.Unmarshal(data, &want)
	_ = json.Unmarshal(again, &got)
	wantJSON, _ := json.Marshal(want)
	gotJSON, _ := json.Marshal(got)
	if string(wantJSON) != string(gotJSON) {
		t.Errorf("comparison model lost fields:\nwant %s\ngot  %s", wantJSON, gotJSON)
	}
}

func read(t *testing.T, path string) []byte {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
