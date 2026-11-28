package cmd

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/urlquery/urlquery-cli/internal/api"
)

func TestReadURLs(t *testing.T) {
	urls, err := readURLs(strings.NewReader("https://a.example\n\n# note\n  https://b.example  \nhttps://a.example\n"))
	if err != nil || strings.Join(urls, " ") != "https://a.example https://b.example" {
		t.Fatalf("urls %q %v", urls, err)
	}
}

func TestSubmitWithQuota(t *testing.T) {
	var calls atomic.Int32
	status, retryAfter := http.StatusTooManyRequests, "0"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if calls.Add(1) == 1 || status == http.StatusInternalServerError || retryAfter == "600" {
			w.Header().Set("Retry-After", retryAfter)
			w.WriteHeader(status)
			w.Write([]byte(`{"success":false,"error":{"http_code":429,"error":"RATE_LIMIT_EXCEEDED","message":"quota"}}`))
			return
		}
		w.Write([]byte(`{"success":true,"data":{"queue_id":"q1","status":"queued"}}`))
	}))
	defer server.Close()
	c := api.New("k", api.BaseURL(server.URL), api.HTTPClient(server.Client()))
	request := api.SubmissionRequest{URL: "https://a.example"}

	// A 429 is waited out (at least a second) and the URL submitted once.
	if data, err := submitWithQuota(t.Context(), c, request, time.Minute); err != nil || !strings.Contains(string(data), "q1") || calls.Load() != 2 {
		t.Fatalf("429 retry: %s %v calls=%d", data, err, calls.Load())
	}

	// A quota that frees up later than the allowed wait stops the batch.
	retryAfter = "600"
	var quota *quotaExhausted
	if _, err := submitWithQuota(t.Context(), c, request, time.Minute); !errors.As(err, &quota) {
		t.Fatalf("long wait: %v", err)
	}

	// Any other failure is never retried: the URL may have been queued.
	status, retryAfter = http.StatusInternalServerError, ""
	calls.Store(1)
	if _, err := submitWithQuota(t.Context(), c, request, time.Minute); err == nil || calls.Load() != 2 {
		t.Fatalf("500: %v calls=%d", err, calls.Load())
	}
}
