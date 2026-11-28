package cmd

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// A status check that fails for a reason that can pass is repeated: a 429
// after its Retry-After, a server error and a dropped connection after the
// poll interval. Other failures end the wait at once.
func TestWaitRetriesStatusChecks(t *testing.T) {
	pollInterval = 10 * time.Millisecond
	stderr = &bytes.Buffer{}
	t.Cleanup(func() { pollInterval, stderr = 5*time.Second, os.Stderr })

	var checks atomic.Int32
	answers := []func(http.ResponseWriter){
		func(w http.ResponseWriter) {
			w.Header().Set("Retry-After", "1")
			w.WriteHeader(http.StatusTooManyRequests)
			w.Write([]byte(`{"success":false,"error":{"http_code":429,"error":"RATE_LIMIT_EXCEEDED","message":"rate limit exceeded"}}`))
		},
		func(w http.ResponseWriter) {
			w.WriteHeader(http.StatusBadGateway)
			w.Write([]byte(`{"success":false,"error":{"http_code":502,"error":"BAD_GATEWAY","message":"queue failed"}}`))
		},
		func(w http.ResponseWriter) {
			conn, _, _ := w.(http.Hijacker).Hijack()
			conn.Close()
		},
		func(w http.ResponseWriter) {
			w.Write([]byte(`{"success":true,"data":{"queue_id":"q1","report_id":"r1","status":"done"}}`))
		},
	}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		answers[min(int(checks.Add(1))-1, len(answers)-1)](w)
	}))
	defer server.Close()
	c := api.New("key", api.BaseURL(server.URL))
	queued := []byte(`{"queue_id":"q1","report_id":"r1","status":"queued"}`)

	data, err := waitForSubmission(t.Context(), c, queued, time.Minute)
	if err != nil || !strings.Contains(string(data), `"done"`) || checks.Load() != 4 {
		t.Fatalf("data %s, err %v, %d checks", data, err, checks.Load())
	}

	// A 404 can't pass: the wait ends at once, keeping the last state.
	server.Config.Handler = http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		checks.Add(1)
		w.WriteHeader(http.StatusNotFound)
		w.Write([]byte(`{"success":false,"error":{"http_code":404,"error":"NOT_FOUND","message":"not found"}}`))
	})
	checks.Store(0)
	data, err = waitForSubmission(t.Context(), c, queued, time.Minute)
	if err == nil || !strings.Contains(err.Error(), "404") || checks.Load() != 1 || !strings.Contains(string(data), `"q1"`) {
		t.Fatalf("404: data %s, err %v, %d checks", data, err, checks.Load())
	}
}
