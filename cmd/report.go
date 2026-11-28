package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime"
	"os"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
	"github.com/urlquery/urlquery-cli/internal/diff"
	"github.com/urlquery/urlquery-cli/internal/jsbeautifier"
)

var reportCmd = &cobra.Command{
	Use:   "report",
	Short: "Read, list, search and delete reports",
}

var reportGetCmd = &cobra.Command{
	Use:   "get <report_id>",
	Short: "Print the full report",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.Report(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return printJSON(data)
	},
}

var reportOverviewCmd = &cobra.Command{
	Use:   "overview <report_id>",
	Short: "Print a report's overview",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.ReportOverview(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, r api.ReportOverview) {
			printReports(w, []api.ReportOverview{r})
		})
	},
}

var reportCompareCmd = &cobra.Command{
	Use:   "compare <report_a> <report_b>",
	Short: "Compare two reports: report A, the earlier or baseline, with report B",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.CompareReports(cmd.Context(), args[0], args[1])
		if err != nil {
			return err
		}
		return show(cmd, data, printComparison)
	},
}

// printComparison prints what differs: changed page facts, then resources,
// hosts, cookies and detections, one per line.
func printComparison(w *tabwriter.Writer, c api.Comparison) {
	fmt.Fprintf(w, "A\t%s\t%s\n", c.A.ReportID, c.A.URL)
	fmt.Fprintf(w, "B\t%s\t%s\n", c.B.ReportID, c.B.URL)
	fmt.Fprintln(w, "\nWHAT\tKIND\tVALUE\tDETAIL")
	for _, f := range c.Page {
		if f.Changed {
			fmt.Fprintf(w, "page\tchanged\t%s\t%s → %s\n", f.Name, f.A, f.B)
		}
	}
	if c.DOM != nil {
		fmt.Fprintf(w, "page\tchanged\tDOM\t%s\n", c.DOM.Similarity.String())
	}
	for _, r := range c.Resources {
		detail := r.Similarity.String()
		if r.PreviousURL != "" {
			detail = strings.TrimSpace("from " + r.PreviousURL + " " + detail)
		}
		fmt.Fprintf(w, "resource\t%s\t%s\t%s\n", r.Kind, r.URL, detail)
	}
	for _, group := range []struct {
		what  string
		items []api.Item
	}{{"host", c.Hosts}, {"cookie", c.Cookies}, {"detection", c.Detections}} {
		for _, item := range group.items {
			fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", group.what, item.Kind, item.Value, item.Detail)
		}
	}
	fmt.Fprintf(w, "\n%d identical resources\n", c.SameResources)
}

// maxDiffBytes is the most of each resource report diff reads.
const maxDiffBytes = 5 << 20

var reportDiffCmd = &cobra.Command{
	Use:   "diff <report_a> <sha256_a> <report_b> <sha256_b>",
	Short: "Diff one text resource between two reports",
	Long: `Print a unified diff of a text resource, such as a page, script or JSON
response, from report A, the earlier, to report B. Take the hashes from
"report compare". --beautify formats minified JavaScript first.`,
	Args: cobra.ExactArgs(4),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		var texts [2]string
		for i, side := range [][2]string{{args[0], args[1]}, {args[2], args[3]}} {
			var buf bytes.Buffer
			err := c.Resource(cmd.Context(), side[0], side[1], &limitWriter{w: &buf, n: maxDiffBytes})
			if err != nil && !errors.Is(err, errTooLarge) {
				return err
			}
			if err != nil || !utf8.Valid(buf.Bytes()) || bytes.IndexByte(buf.Bytes(), 0) >= 0 {
				return fmt.Errorf("resource %s in report %s is not text of at most 5 MiB, so it cannot be diffed", side[1], side[0])
			}
			texts[i] = buf.String()
			if beautify, _ := cmd.Flags().GetBool("beautify"); beautify {
				if texts[i], err = jsbeautifier.Beautify(&texts[i], jsbeautifier.DefaultOptions()); err != nil {
					return err
				}
			}
		}
		d := diff.Lines(texts[0], texts[1])
		switch {
		case d.TooLarge:
			return fmt.Errorf("a resource has more than %d lines, too many to diff", diff.MaxInputLines)
		case d.Same():
			fmt.Fprintln(stdout, "No differing lines.")
			return nil
		}
		fmt.Fprintf(stdout, "+%d −%d lines\n%s", d.Added, d.Removed, d.Unified())
		if d.Truncated {
			fmt.Fprintf(stdout, "… more than %d diff lines; the rest is left out\n", diff.MaxShownLines)
		}
		return nil
	},
}

// errTooLarge is a limitWriter that is full.
var errTooLarge = errors.New("larger than the limit")

// limitWriter passes on at most n bytes. A write that does not fit fails
// with errTooLarge, which stops the download writing to it.
type limitWriter struct {
	w io.Writer
	n int
}

func (l *limitWriter) Write(p []byte) (int, error) {
	if len(p) <= l.n {
		n, err := l.w.Write(p)
		l.n -= n
		return n, err
	}
	n, err := l.w.Write(p[:l.n])
	l.n -= n
	if err == nil {
		err = errTooLarge
	}
	return n, err
}

var reportScreenshotCmd = &cobra.Command{
	Use:   "screenshot <report_id>",
	Short: "Download a report's screenshot",
	Long: `Download a report's screenshot to <report_id>.<ext> in the output directory,
or to --file ("-" for standard output).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		// Screenshots are small; the file name's extension follows the
		// image type, which is known once the download is done.
		var image bytes.Buffer
		contentType, err := c.Screenshot(cmd.Context(), args[0], &image)
		if err != nil {
			return err
		}
		file, _ := cmd.Flags().GetString("file")
		return save(outputFile(file, args[0]+imageExtension(contentType)), func(w io.Writer) error {
			_, err := image.WriteTo(w)
			return err
		})
	},
}

func imageExtension(contentType string) string {
	media, _, _ := mime.ParseMediaType(contentType)
	switch media {
	case "image/png":
		return ".png"
	case "image/jpeg":
		return ".jpg"
	case "image/webp":
		return ".webp"
	}
	return ".img"
}

var reportResourceCmd = &cobra.Command{
	Use:   "resource <report_id> <hash>",
	Short: "Download content a report captured",
	Long: `Download a script, page or file the report captured, by its SHA-256, to
<hash>.bin in the output directory or to --file ("-" for standard output).

The content comes from the analyzed site and may be malicious. It is saved
as-is, without an extension that would open it.`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		file, _ := cmd.Flags().GetString("file")
		return save(outputFile(file, args[1]+".bin"), func(w io.Writer) error {
			return c.Resource(cmd.Context(), args[0], args[1], w)
		})
	},
}

var reportDeleteCmd = &cobra.Command{
	Use:   "delete <report_id>",
	Short: "Delete a report you own",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes && !confirm("Delete report "+args[0]+"?") {
			return fmt.Errorf("not deleted")
		}
		if err := c.DeleteReport(cmd.Context(), args[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Deleted", args[0])
		return nil
	},
}

// confirm asks a yes/no question on the terminal.
func confirm(question string) bool {
	fmt.Fprint(stderr, question+" [y/N] ")
	answer, _ := bufio.NewReader(os.Stdin).ReadString('\n')
	answer = strings.ToLower(strings.TrimSpace(answer))
	return answer == "y" || answer == "yes"
}

var reportRecentCmd = &cobra.Command{
	Use:   "recent",
	Short: "List recent reports",
	Long: `List recent reports, newest first. --scope is all (default), user (yours),
team (your team's) or alerted (reports your YARA rules matched).

A page can be short, or empty, while more results exist; follow --cursor.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		scope, _ := cmd.Flags().GetString("scope")
		data, err := c.RecentReports(cmd.Context(), scope, listRequest(cmd))
		if err != nil {
			return err
		}
		return show(cmd, data, printReportList)
	},
}

var reportRelatedCmd = &cobra.Command{
	Use:   "related <ip|asn|domain> <value>",
	Short: "List reports that share an IP, ASN or domain",
	Example: `  urlquery-cli report related domain example.com
  urlquery-cli report related asn 13335 --summary`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.RelatedReports(cmd.Context(), args[0], args[1], listRequest(cmd))
		if err != nil {
			return err
		}
		return show(cmd, data, printReportList)
	},
}

var reportSearchCmd = &cobra.Command{
	Use:   "search <query>",
	Short: "Search reports",
	Long: `Search reports from the last year. The query uses the report search syntax,
for example url.domain:example.com or tags:phishing; see
https://docs.urlquery.net/docs/concepts/search-syntax for the fields.

--offset plus --limit can reach at most 10000 results.`,
	Example: `  urlquery-cli report search 'url.domain:example.com' --summary
  urlquery-cli report search 'tags:phishing' --limit 50 --offset 50`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		limit, _ := cmd.Flags().GetInt("limit")
		offset, _ := cmd.Flags().GetInt("offset")
		data, err := c.SearchReports(cmd.Context(), args[0], limit, offset)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, r api.ReportSearchResult) {
			printReports(w, r.Items)
			fmt.Fprintf(w, "\n%d matches\n", r.Page.TotalHits)
		})
	},
}

func printReportList(w *tabwriter.Writer, list api.ReportList) {
	printReports(w, list.Items)
	nextPage(w, list.Page)
}

func printReports(w *tabwriter.Writer, reports []api.ReportOverview) {
	fmt.Fprintln(w, "DATE\tREPORT ID\tALERTS\tIP\tURL")
	for _, r := range reports {
		fmt.Fprintf(w, "%s\t%s\t%d\t%s\t%s\n", timestamp(r.Date), r.ID, r.Alerts(), r.IP.Addr, short(r.URL.Addr, 80))
	}
}

func init() {
	for _, cmd := range []*cobra.Command{reportScreenshotCmd, reportResourceCmd} {
		cmd.Flags().String("file", "", `file to save to ("-" for standard output)`)
	}
	addSummary(reportOverviewCmd, reportCompareCmd, reportRecentCmd, reportRelatedCmd, reportSearchCmd)
	reportDeleteCmd.Flags().Bool("yes", false, "do not ask for confirmation")
	reportRecentCmd.Flags().String("scope", "", "all, user, team or alerted")
	addListFlags(reportRecentCmd)
	addListFlags(reportRelatedCmd)
	reportSearchCmd.Flags().Int("limit", 0, "results per page, 1-100 (default 25)")
	reportSearchCmd.Flags().Int("offset", 0, "results to skip")

	reportDiffCmd.Flags().Bool("beautify", false, "format minified JavaScript before diffing")
	reportCmd.AddCommand(reportGetCmd, reportOverviewCmd, reportCompareCmd, reportDiffCmd, reportScreenshotCmd, reportResourceCmd, reportDeleteCmd,
		reportRecentCmd, reportRelatedCmd, reportSearchCmd)
	rootCmd.AddCommand(reportCmd)
}
