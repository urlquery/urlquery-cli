package diff

import (
	"fmt"
	"os"
	"testing"
)

// The diff matches urlquery.net's for the same texts (testdata/want.diff
// comes from it; the monorepo's public/contract test keeps it current).
func TestLinesMatchUrlquery(t *testing.T) {
	a, b, want := read(t, "testdata/a.txt"), read(t, "testdata/b.txt"), read(t, "testdata/want.diff")
	d := Lines(a, b)
	if got := fmt.Sprintf("+%d −%d lines\n%s", d.Added, d.Removed, d.Unified()); got != want {
		t.Errorf("got\n%s\nwant\n%s", got, want)
	}
	if !Lines("a\r\nb\r\n", "a\nb").Same() {
		t.Error("texts differing only in line endings are not the same")
	}
}

func read(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}
