package cmd

import (
	"testing"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// A report test's matches carry each rule with its strings, as the API sends
// them.
func TestYARATestDecodes(t *testing.T) {
	data := []byte(`{"valid":true,"rule_count":1,"scanned":3,"matches":[{"kind":"dom","url":"https://example.com/","sha256":"ab","rules":[{"name":"kit","strings":[{"name":"$a","count":2,"matches":[{"offset":10,"length":4,"data":"kit!"}]}]}]}]}`)
	var v api.YARAValidation
	if err := api.Decode(data, &v); err != nil {
		t.Fatal(err)
	}
	if len(v.Matches) != 1 || v.Matches[0].Rules[0].Name != "kit" || v.Matches[0].Rules[0].Strings[0].Count != 2 {
		t.Fatalf("%+v", v.Matches)
	}
}
