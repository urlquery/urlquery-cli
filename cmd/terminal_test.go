package cmd

import (
	"bytes"
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"text/tabwriter"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// Escape sequences, carriage returns, C1 controls, bidirectional overrides
// and invalid bytes from a hostile page reach a terminal only as visible
// escapes; line breaks, tabs and other characters are kept.
func TestTerminalWriterEscapes(t *testing.T) {
	var out bytes.Buffer
	w := &terminalWriter{w: &out}
	input := "+\x1b]0;owned\x07\x1b[2J line\r\n\tsafe\u0085 \u202eevil\u202c bücher \xff\n"
	if _, err := w.Write([]byte(input)); err != nil {
		t.Fatal(err)
	}
	want := `+\x1b]0;owned\x07\x1b[2J line\r` + "\n\tsafe" + `\u0085 \u202eevil\u202c` + " bücher " + `\xff` + "\n"
	if got := out.String(); got != want {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

// A character split across two writes, as downloads can split it, is held
// back until it is complete, and an incomplete one is escaped by Flush.
func TestTerminalWriterSplitCharacter(t *testing.T) {
	var out bytes.Buffer
	w := &terminalWriter{w: &out}
	ü := []byte("ü")
	w.Write([]byte{'a', ü[0]})
	w.Write([]byte{ü[1], 'b', 0xe2})
	if err := w.Flush(); err != nil {
		t.Fatal(err)
	}
	if got, want := out.String(), `aüb\xe2`; got != want {
		t.Errorf("got %q, want %q", got, want)
	}
}

// Report values in a summary can't add rows or send escape sequences: every
// string of the model is escaped, line breaks and tabs included.
func TestSummaryCellsAreEscaped(t *testing.T) {
	c := api.Comparison{
		Page:  []api.Fact{{Name: "Title", A: "Bank\n2026-11-28 fake row", B: "\x1b[31mred\x1b[0m\tx", Changed: true}},
		Hosts: []api.Item{{Kind: api.KindNew, Value: "\u202egro.elpmaxe"}},
	}
	cleanStrings(reflect.ValueOf(&c))
	var out bytes.Buffer
	w := tabwriter.NewWriter(&out, 0, 0, 2, ' ', 0)
	printComparison(w, c)
	w.Flush()
	text := out.String()
	for _, raw := range []string{"\x1b", "\u202e", "\nfake row"} {
		if strings.Contains(text, raw) {
			t.Errorf("summary holds %q:\n%s", raw, text)
		}
	}
	for _, escaped := range []string{`Bank\n2026-11-28 fake row`, `\x1b[31mred\x1b[0m\tx`, `\u202egro.elpmaxe`} {
		if !strings.Contains(text, escaped) {
			t.Errorf("summary lacks %q:\n%s", escaped, text)
		}
	}
}

// JSON printed to a terminal stays valid JSON: the only unsafe runes JSON
// can hold raw are past ASCII, and they are shown as JSON escapes.
func TestTerminalJSONStaysValid(t *testing.T) {
	data, _ := json.Marshal(map[string]string{"title": "a\u0085b\u202ec\x1bd"})
	var out bytes.Buffer
	w := &terminalWriter{w: &out}
	w.Write(data)
	var v map[string]string
	if err := json.Unmarshal(out.Bytes(), &v); err != nil || v["title"] != "a\u0085b\u202ec\x1bd" {
		t.Errorf("%s: %v %q", out.String(), err, v["title"])
	}
}
