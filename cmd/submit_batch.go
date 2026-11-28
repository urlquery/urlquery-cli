package cmd

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// maxParallel bounds --parallel. The submit quota limits throughput anyway.
const maxParallel = 8

// batchResult is one line of batch output: the submission, or why the URL
// was not submitted.
type batchResult struct {
	Input      string          `json:"input"`
	Submission json.RawMessage `json:"submission,omitempty"`
	Error      *batchError     `json:"error,omitempty"`
}

type batchError struct {
	HTTPCode int    `json:"http_code,omitempty"`
	Code     string `json:"error,omitempty"`
	Message  string `json:"message"`
}

func newBatchError(err error) *batchError {
	var apiErr *api.APIError
	if errors.As(err, &apiErr) {
		return &batchError{HTTPCode: apiErr.StatusCode, Code: apiErr.Code, Message: apiErr.Message}
	}
	return &batchError{Message: err.Error()}
}

// String is the error as the progress line and the table show it.
func (e *batchError) String() string {
	if e.HTTPCode == 0 {
		return e.Message
	}
	return strings.TrimSuffix(fmt.Sprintf("%d %s: %s", e.HTTPCode, e.Code, e.Message), ": ")
}

// readURLs reads one URL per line, skipping blank lines, # comments and
// repeats.
func readURLs(r io.Reader) ([]string, error) {
	var urls []string
	seen := map[string]bool{}
	scanner := bufio.NewScanner(r)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || seen[line] {
			continue
		}
		seen[line] = true
		urls = append(urls, line)
	}
	return urls, scanner.Err()
}

// submitBatch submits every URL and prints one result per URL as it
// finishes: a JSON line each, or a table row with --summary. It fails when
// any URL was not submitted.
func submitBatch(cmd *cobra.Command, c *api.Client, urls []string) error {
	parallel, _ := cmd.Flags().GetInt("parallel")
	if parallel < 1 || parallel > maxParallel {
		return fmt.Errorf("--parallel must be 1 to %d", maxParallel)
	}
	maxWait, _ := cmd.Flags().GetDuration("max-quota-wait")
	base, err := submissionRequest(cmd, "")
	if err != nil {
		return err
	}
	wait, _ := cmd.Flags().GetBool("wait")
	waitTimeout, _ := cmd.Flags().GetDuration("wait-timeout")

	ctx, cancel := context.WithCancel(cmd.Context())
	defer cancel()

	var (
		mu       sync.Mutex
		done     int
		failed   int
		stopped  error // set when the quota will not allow more submissions
		jobs     = make(chan string)
		wg       sync.WaitGroup
		table    = tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
		useTable = summary(cmd)
	)
	if useTable {
		fmt.Fprintln(table, "INPUT\tSTATUS\tQUEUE ID\tREPORT ID\tERROR")
	}
	emit := func(result batchResult) {
		mu.Lock()
		defer mu.Unlock()
		done++
		status := "submitted"
		if result.Error != nil {
			failed++
			status = "error: " + result.Error.String()
		}
		fmt.Fprintf(stderr, "[%d/%d] %s %s\n", done, len(urls), result.Input, status)
		if useTable {
			var s api.Submission
			_ = json.Unmarshal(result.Submission, &s)
			message := ""
			if result.Error != nil {
				message = result.Error.String()
			}
			fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", cell(short(result.Input, 60)), cell(s.Status), cell(s.QueueID), cell(s.ReportID), cell(message))
			return
		}
		line, _ := json.Marshal(result)
		fmt.Fprintln(stdout, string(line))
	}

	for range parallel {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for url := range jobs {
				result := batchResult{Input: url}
				mu.Lock()
				stop := stopped
				mu.Unlock()
				if stop != nil {
					result.Error = &batchError{Message: "not submitted: " + stop.Error()}
					emit(result)
					continue
				}
				request := base
				request.URL = url
				data, err := submitWithQuota(ctx, c, request, maxWait)
				var quota *quotaExhausted
				if errors.As(err, &quota) {
					mu.Lock()
					stopped = quota
					mu.Unlock()
				}
				if err == nil && wait {
					// The URL is queued: keep its submission whatever the wait
					// does, updated to the last state the wait saw.
					waited, waitErr := waitForSubmission(ctx, c, data, waitTimeout)
					if waited != nil {
						data = waited
					}
					err = waitErr
				}
				if err != nil {
					result.Error = newBatchError(err)
				}
				result.Submission = data
				emit(result)
			}
		}()
	}
	for _, url := range urls {
		jobs <- url
	}
	close(jobs)
	wg.Wait()
	if useTable {
		table.Flush()
	}
	if failed > 0 {
		return fmt.Errorf("%d of %d URLs failed", failed, len(urls))
	}
	return nil
}

// quotaExhausted stops a batch when the quota frees up only after longer
// than --max-quota-wait.
type quotaExhausted struct{ retryAfter time.Duration }

func (e *quotaExhausted) Error() string {
	return fmt.Sprintf("submit quota exhausted; it frees up in %s", e.retryAfter)
}

// submitWithQuota submits one URL, waiting out 429 and 503
// RATE_LIMIT_UNAVAILABLE answers. The gateway gives both before the request
// reaches the queue, so resubmitting cannot queue the URL twice. Any other
// failure is returned as is and never retried: the URL may have been queued.
func submitWithQuota(ctx context.Context, c *api.Client, request api.SubmissionRequest, maxWait time.Duration) (json.RawMessage, error) {
	for {
		data, err := c.Submit(ctx, request)
		var apiErr *api.APIError
		if err == nil || !errors.As(err, &apiErr) || !quotaRetryable(apiErr) {
			return data, err
		}
		delay := retryDelay(apiErr)
		if delay > maxWait {
			return nil, &quotaExhausted{retryAfter: delay}
		}
		fmt.Fprintf(stderr, "quota reached; waiting %s\n", delay)
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(delay):
		}
	}
}

func quotaRetryable(err *api.APIError) bool {
	return err.StatusCode == http.StatusTooManyRequests ||
		(err.StatusCode == http.StatusServiceUnavailable && err.Code == "RATE_LIMIT_UNAVAILABLE")
}

// retryDelay is the Retry-After of a 429, at least one second, or 10 seconds
// when there is none.
func retryDelay(err *api.APIError) time.Duration {
	seconds, convErr := strconv.Atoi(err.RetryAfter)
	if convErr != nil {
		return 10 * time.Second
	}
	return time.Duration(max(seconds, 1)) * time.Second
}
