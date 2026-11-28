package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// When --wait gives up, the URL is still queued: the output keeps its
// submission, with the queue and report IDs, next to the error.
func TestWaitTimeoutKeepsSubmission(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"success":true,"data":{"queue_id":"q1","report_id":"r1","status":"queued"}}`))
	}))
	defer server.Close()
	t.Setenv("HOME", t.TempDir())
	t.Setenv("URLQUERY_APIKEY", "key")
	var out bytes.Buffer
	stdout, stderr = &out, &bytes.Buffer{}
	t.Cleanup(func() { stdout, stderr = os.Stdout, os.Stderr })
	run := func(args ...string) error {
		out.Reset()
		// Other tests share submit's flags; start from their defaults.
		resetFlags(rootCmd)
		t.Cleanup(func() { resetFlags(rootCmd) })
		rootCmd.SetArgs(append([]string{"--base-url", server.URL}, args...))
		return rootCmd.ExecuteContext(t.Context())
	}

	// One URL: the last state is printed, and the command fails.
	err := run("submit", "https://a.example", "--wait", "--wait-timeout", "50ms")
	var s struct{ QueueID, ReportID string }
	json.Unmarshal(out.Bytes(), &struct {
		QueueID  *string `json:"queue_id"`
		ReportID *string `json:"report_id"`
	}{&s.QueueID, &s.ReportID})
	if err == nil || !strings.Contains(err.Error(), "still queued") || s.QueueID != "q1" || s.ReportID != "r1" {
		t.Errorf("single: err %v, output %s", err, out.String())
	}

	// A batch: each line keeps its submission next to the error.
	list := filepath.Join(t.TempDir(), "urls.txt")
	os.WriteFile(list, []byte("https://a.example\n"), 0o600)
	err = run("submit", "--file", list, "--wait", "--wait-timeout", "50ms")
	var line struct {
		Submission struct {
			QueueID string `json:"queue_id"`
		} `json:"submission"`
		Error *struct {
			Message string `json:"message"`
		} `json:"error"`
	}
	if jsonErr := json.Unmarshal(out.Bytes(), &line); err == nil || jsonErr != nil || line.Submission.QueueID != "q1" || line.Error == nil {
		t.Errorf("batch: err %v, output %s", err, out.String())
	}
}

// resetFlags sets every flag of cmd and its subcommands back to its default.
func resetFlags(cmd *cobra.Command) {
	reset := func(f *pflag.Flag) {
		if slice, ok := f.Value.(pflag.SliceValue); ok {
			_ = slice.Replace(nil)
		} else {
			_ = f.Value.Set(f.DefValue)
		}
		f.Changed = false
	}
	cmd.Flags().VisitAll(reset)
	cmd.PersistentFlags().VisitAll(reset)
	for _, sub := range cmd.Commands() {
		resetFlags(sub)
	}
}
