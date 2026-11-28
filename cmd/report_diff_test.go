package cmd

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// A resource over the diff limit stops its download once the limit is
// passed, instead of reading the rest and throwing it away.
func TestDiffDownloadStopsAtLimit(t *testing.T) {
	const size = 64 << 20
	var sent atomic.Int64
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		chunk := bytes.Repeat([]byte("a"), 32<<10)
		for sent.Load() < size {
			n, err := w.Write(chunk)
			sent.Add(int64(n))
			if err != nil {
				return
			}
		}
	}))
	defer server.Close()
	var buf bytes.Buffer
	err := api.New("key", api.BaseURL(server.URL)).Resource(t.Context(), "r", "h", &limitWriter{w: &buf, n: maxDiffBytes})
	if !errors.Is(err, errTooLarge) {
		t.Fatalf("err %v, want errTooLarge", err)
	}
	if buf.Len() != maxDiffBytes {
		t.Errorf("kept %d bytes, want %d", buf.Len(), maxDiffBytes)
	}
	server.Close() // waits for the handler, which stops once the client hangs up
	if sent.Load() >= size {
		t.Errorf("the server sent all %d bytes; the download did not stop", size)
	}
}

// Content of exactly the limit fits.
func TestLimitWriterExactFit(t *testing.T) {
	var buf bytes.Buffer
	w := &limitWriter{w: &buf, n: 4}
	if n, err := w.Write([]byte("abcd")); n != 4 || err != nil {
		t.Fatalf("n %d err %v", n, err)
	}
	if n, err := w.Write([]byte("e")); n != 0 || !errors.Is(err, errTooLarge) {
		t.Fatalf("n %d err %v, want errTooLarge", n, err)
	}
}
