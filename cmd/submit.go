package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/urlquery/urlquery-cli/internal/api"
)

var submitCmd = &cobra.Command{
	Use:   "submit <url | ->",
	Short: "Submit one URL, or a list of URLs, for analysis",
	Long: `Submit a URL for sandbox analysis. The response holds the queue_id to follow
the submission and the report_id the report will have.

--access, --useragent and --device-type default to the saved settings, then to
the API's defaults. Metadata (--meta) is visible only to you and your team; never put secrets in it.
A submission is never retried: if the request fails, it may still have been
queued.

Batch: "-" reads URLs from standard input, and --file from a file, one per
line; blank lines, # comments and repeats are skipped. Each URL is printed as
one JSON line with its input and the submission or the error (with --summary,
one table row), and progress goes to standard error. When the submit quota is
reached, the batch waits for it as long as --max-quota-wait allows and then
stops; those answers are given before anything is queued, so the waiting URL
is submitted once. The command fails if any URL failed. With --wait, each URL
is followed until its analysis ends; use --parallel to follow several.`,
	Example: `  urlquery-cli submit https://example.com
  urlquery-cli submit https://example.com --access restricted --tags phishing,kit --meta ticket=SOC-123
  urlquery-cli submit https://example.com --wait --summary
  urlquery-cli submit --file urls.txt --tags campaign_42 --summary
  cat urls.txt | urlquery-cli submit - --parallel 4 > submissions.ndjson`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		file, _ := cmd.Flags().GetString("file")
		switch {
		case file != "" && len(args) == 1:
			return fmt.Errorf("give a URL or --file, not both")
		case file != "" || (len(args) == 1 && args[0] == "-"):
			input := io.Reader(os.Stdin)
			if file != "" {
				f, err := os.Open(file)
				if err != nil {
					return err
				}
				defer f.Close()
				input = f
			}
			urls, err := readURLs(input)
			if err != nil {
				return err
			}
			if len(urls) == 0 {
				return fmt.Errorf("no URLs to submit")
			}
			return submitBatch(cmd, c, urls)
		case len(args) == 0:
			return fmt.Errorf("give a URL, - for standard input, or --file")
		}
		request, err := submissionRequest(cmd, args[0])
		if err != nil {
			return err
		}
		data, err := c.Submit(cmd.Context(), request)
		if err != nil {
			return err
		}
		return showSubmission(cmd, c, data)
	},
}

var submitStatusCmd = &cobra.Command{
	Use:     "status <queue_id>",
	Short:   "Show a submission's progress",
	Example: `  urlquery-cli submit status 902d9135-12fe-4e75-95bb-a6d1e8c79ed1 --wait`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.Submission(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return showSubmission(cmd, c, data)
	},
}

func submissionRequest(cmd *cobra.Command, url string) (api.SubmissionRequest, error) {
	flags := cmd.Flags()
	request := api.SubmissionRequest{
		URL:        url,
		Access:     viper.GetString("access"),
		UserAgent:  viper.GetString("useragent"),
		DeviceType: viper.GetString("device_type"),
	}
	request.RunTime, _ = flags.GetInt("run-time")
	request.Tags, _ = flags.GetStringSlice("tags")
	if flags.Changed("sanitize-url") {
		value, _ := flags.GetBool("sanitize-url")
		request.SanitizeURL = &value
	}
	meta, _ := flags.GetStringArray("meta")
	for _, pair := range meta {
		key, value, ok := strings.Cut(pair, "=")
		if !ok || strings.TrimSpace(key) == "" {
			return request, fmt.Errorf("--meta %q: want key=value", pair)
		}
		if request.Meta == nil {
			request.Meta = map[string]string{}
		}
		request.Meta[strings.TrimSpace(key)] = strings.TrimSpace(value)
	}
	return request, nil
}

// showSubmission prints a submission, first waiting for it to finish with
// --wait.
func showSubmission(cmd *cobra.Command, c *api.Client, data json.RawMessage) error {
	if wait, _ := cmd.Flags().GetBool("wait"); wait {
		timeout, _ := cmd.Flags().GetDuration("wait-timeout")
		var err error
		if data, err = waitForSubmission(cmd.Context(), c, data, timeout); err != nil {
			return err
		}
	}
	return show(cmd, data, func(w *tabwriter.Writer, s api.Submission) {
		fmt.Fprintln(w, "QUEUE ID\tSTATUS\tREPORT ID\tACCESS\tURL")
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\n", s.QueueID, s.Status, s.ReportID, s.Access, s.URL.Addr)
	})
}

// waitForSubmission polls until the submission is done or failed.
func waitForSubmission(ctx context.Context, c *api.Client, data json.RawMessage, timeout time.Duration) (json.RawMessage, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	for {
		var s api.Submission
		if err := api.Decode(data, &s); err != nil {
			return nil, err
		}
		if s.Status == api.StatusDone || s.Status == api.StatusFailed {
			return data, nil
		}
		fmt.Fprintf(os.Stderr, "%s: %s\n", s.QueueID, s.Status)
		select {
		case <-ctx.Done():
			return nil, fmt.Errorf("submission %s is still %s: %w", s.QueueID, s.Status, ctx.Err())
		case <-time.After(5 * time.Second):
		}
		var err error
		if data, err = c.Submission(ctx, s.QueueID); err != nil {
			return nil, err
		}
	}
}

func addWaitFlags(cmd *cobra.Command) {
	cmd.Flags().Bool("wait", false, "wait until the analysis is done or failed")
	cmd.Flags().Duration("wait-timeout", 5*time.Minute, "how long --wait waits")
}

func init() {
	flags := submitCmd.Flags()
	flags.String("access", "", "public, restricted or private")
	flags.String("useragent", "", "User-Agent the browser sends")
	flags.String("device-type", "", "desktop, mobile or tablet")
	flags.Int("run-time", 0, "seconds the page runs (default from the API)")
	flags.StringSlice("tags", nil, "comma-separated tags, each 1-64 letters, digits or underscores")
	flags.StringArray("meta", nil, "key=value metadata only you and your team see (repeatable)")
	flags.Bool("sanitize-url", false, "replace a base64-encoded email address at the end of the URL path with a placeholder")
	_ = viper.BindPFlag("access", flags.Lookup("access"))
	_ = viper.BindPFlag("useragent", flags.Lookup("useragent"))
	_ = viper.BindPFlag("device_type", flags.Lookup("device-type"))
	flags.String("file", "", "file with one URL per line to submit")
	flags.Int("parallel", 1, "batch: URLs submitted at the same time (1-8)")
	flags.Duration("max-quota-wait", 5*time.Minute, "batch: longest wait for the submit quota before stopping")
	addSummary(submitCmd, submitStatusCmd)
	addWaitFlags(submitCmd)
	addWaitFlags(submitStatusCmd)

	submitCmd.AddCommand(submitStatusCmd)
	rootCmd.AddCommand(submitCmd)
}
