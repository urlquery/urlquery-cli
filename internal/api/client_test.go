package api

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func testClient(t *testing.T, handler http.HandlerFunc) *Client {
	t.Helper()
	server := httptest.NewServer(handler)
	t.Cleanup(server.Close)
	return New("key-1", BaseURL(server.URL), HTTPClient(server.Client()))
}

func TestSendReturnsEnvelopeData(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		if r.Method != http.MethodPost || r.URL.Path != "/public/v2/submissions" || r.Header.Get("x-apikey") != "key-1" ||
			string(body) != `{"url":"https://example.com","tags":["a"]}` {
			t.Errorf("request %s %s key=%q body=%s", r.Method, r.URL.Path, r.Header.Get("x-apikey"), body)
		}
		w.Write([]byte(`{"success":true,"data":{"queue_id":"q1","status":"queued"}}`))
	})
	data, err := c.Submit(t.Context(), SubmissionRequest{URL: "https://example.com", Tags: []string{"a"}})
	if err != nil {
		t.Fatal(err)
	}
	var s Submission
	if err := Decode(data, &s); err != nil || s.QueueID != "q1" || s.Status != "queued" {
		t.Fatalf("submission %+v %v", s, err)
	}
}

func TestErrorEnvelope(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.RawQuery != "limit=5&query=domain%3Aexample.com" {
			t.Errorf("query %s", r.URL.RawQuery)
		}
		w.Header().Set("Retry-After", "27")
		w.WriteHeader(http.StatusTooManyRequests)
		w.Write([]byte(`{"success":false,"error":{"http_code":429,"error":"RATE_LIMIT_EXCEEDED","message":"quota\n exhausted"}}`))
	})
	_, err := c.SearchReports(t.Context(), "domain:example.com", 5, 0)
	var apiErr *APIError
	if !errors.As(err, &apiErr) || apiErr.StatusCode != 429 || apiErr.Code != "RATE_LIMIT_EXCEEDED" || apiErr.RetryAfter != "27" {
		t.Fatalf("error %#v", err)
	}
	if err.Error() != "429 RATE_LIMIT_EXCEEDED: quota exhausted (retry after 27s)" {
		t.Fatalf("message %q", err.Error())
	}
}

func TestDownload(t *testing.T) {
	c := testClient(t, func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/public/v2/reports/r1/screenshot" {
			w.Header().Set("Content-Type", "image/png")
			w.Write([]byte("png-bytes"))
			return
		}
		w.WriteHeader(http.StatusNotFound)
		json.NewEncoder(w).Encode(map[string]any{"success": false, "error": map[string]any{"http_code": 404, "error": "NOT_FOUND", "message": "report not found"}})
	})
	var out bytes.Buffer
	contentType, err := c.Screenshot(t.Context(), "r1", &out)
	if err != nil || contentType != "image/png" || out.String() != "png-bytes" {
		t.Fatalf("screenshot %q %q %v", contentType, out.String(), err)
	}
	var apiErr *APIError
	if err := c.Resource(t.Context(), "r2", "abc", &out); !errors.As(err, &apiErr) || apiErr.Code != "NOT_FOUND" {
		t.Fatalf("missing resource: %v", err)
	}
}

// The User-Agent carries the CLI's version, the same for release builds and
// "go install" builds, so the API can count versions.
func TestUserAgentVersion(t *testing.T) {
	for version, want := range map[string]string{
		"0.8.2":  "urlquery-cli/0.8.2 (+https://urlquery.net)",
		"v0.8.2": "urlquery-cli/0.8.2 (+https://urlquery.net)",
		"":       DefaultUserAgent,
	} {
		var got string
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			got = r.Header.Get("User-Agent")
			w.Write([]byte(`{"success":true,"data":{}}`))
		}))
		c := New("key", BaseURL(server.URL), Version(version))
		if _, err := c.ReportOverview(t.Context(), "id"); err != nil || got != want {
			t.Errorf("version %q: User-Agent %q, want %q (err %v)", version, got, want, err)
		}
		server.Close()
	}
}
