package jsbeautifier

import (
	"os"
	"testing"
)

// Scripts are formatted as urlquery.net formats them, packed code left
// packed (testdata/pretty.js comes from it; the monorepo's public/contract
// test keeps it current).
func TestBeautifyMatchesUrlquery(t *testing.T) {
	script, err := os.ReadFile("testdata/script.js")
	if err != nil {
		t.Fatal(err)
	}
	want, err := os.ReadFile("testdata/pretty.js")
	if err != nil {
		t.Fatal(err)
	}
	text := string(script)
	got, err := Beautify(&text, DefaultOptions())
	if err != nil || got != string(want) {
		t.Errorf("err %v, got\n%s", err, got)
	}
}
