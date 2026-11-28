package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
)

var monitoringCmd = &cobra.Command{
	Use:   "monitoring",
	Short: "Manage watchlists and page monitors",
	Long: `Manage your watchlists and page monitors, and your team's.

A watchlist is a named set of indicators, such as one threat's: every new
report that observes any of them is recorded. A page monitor rescans a URL on
a schedule and compares each scan with a baseline report.`,
}

var watchlistCmd = &cobra.Command{Use: "watchlist", Short: "Manage watchlists"}
var pageMonitorCmd = &cobra.Command{Use: "page", Short: "Manage page monitors"}

// batch is what adding indicators did, kept as the API returned it.
type batch struct {
	Added   []json.RawMessage `json:"added"`
	Skipped []json.RawMessage `json:"skipped"`
}

// createdWatchlist is a new watchlist and what adding its indicators did.
type createdWatchlist struct {
	Watchlist json.RawMessage `json:"watchlist"`
	batch
}

// indicatorValues returns the values given as arguments and in --file (one
// or more per line, "-" for standard input), split on whitespace.
func indicatorValues(cmd *cobra.Command, args []string) ([]string, error) {
	values := append([]string(nil), args...)
	if file, _ := cmd.Flags().GetString("file"); file != "" {
		text, err := readSource(file)
		if err != nil {
			return nil, err
		}
		values = append(values, strings.Fields(text)...)
	}
	return values, nil
}

// addIndicators adds values to a watchlist, api.MaxIndicators at a time, and
// returns what every call did.
func addIndicators(ctx context.Context, c *api.Client, id string, values []string) (batch, error) {
	result := batch{Added: []json.RawMessage{}, Skipped: []json.RawMessage{}}
	for start := 0; start < len(values); start += api.MaxIndicators {
		data, err := c.AddWatchlistIndicators(ctx, id, values[start:min(start+api.MaxIndicators, len(values))])
		if err != nil {
			return result, err
		}
		var part batch
		if err := api.Decode(data, &part); err != nil {
			return result, err
		}
		result.Added = append(result.Added, part.Added...)
		result.Skipped = append(result.Skipped, part.Skipped...)
	}
	return result, nil
}

func printWatchlists(w *tabwriter.Writer, lists []api.Watchlist) {
	fmt.Fprintln(w, "WATCHLIST ID\tNAME\tOWNER\tENABLED\tINDICATORS\tLAST REPORT")
	for _, l := range lists {
		fmt.Fprintf(w, "%s\t%s\t%s\t%t\t%d\t%s\n", l.ID, l.Name, l.Owner, l.Enabled, l.Indicators, timestamp(l.LastReportAt))
	}
}

func printBatch(w *tabwriter.Writer, b api.IndicatorBatch) {
	fmt.Fprintf(w, "added: %d, skipped: %d\n", len(b.Added), len(b.Skipped))
	for _, s := range b.Skipped {
		fmt.Fprintf(w, "%s\t%s\t%s\n", s.Code, s.Input, s.Reason)
	}
}

func printPageMonitors(w *tabwriter.Writer, monitors []api.PageMonitor) {
	fmt.Fprintln(w, "MONITOR ID\tNAME\tINTERVAL\tSTATUS\tLAST RUN\tLAST CHANGE\tURL")
	for _, m := range monitors {
		status := "active"
		switch {
		case m.PausedReason != "":
			status = "paused: " + m.PausedReason
		case !m.Enabled:
			status = "paused"
		}
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%s\t%s\t%s\n", m.ID, short(m.Name, 40), m.Interval, status, timestamp(m.LastRunAt), timestamp(m.LastChangeAt), short(m.URL, 60))
	}
}

var watchlistListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your watchlists",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.Watchlists(cmd.Context())
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list struct{ Items []api.Watchlist }) { printWatchlists(w, list.Items) })
	},
}

var watchlistGetCmd = &cobra.Command{
	Use:   "get <watchlist_id>",
	Short: "Show a watchlist",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.Watchlist(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, l api.Watchlist) { printWatchlists(w, []api.Watchlist{l}) })
	},
}

var watchlistCreateCmd = &cobra.Command{
	Use:   "create <name> [indicator...]",
	Short: "Create a watchlist with indicators",
	Long: `Create a watchlist with indicators given as arguments, or in a file with
--file: SHA256 hashes, IPs, domains, FQDNs, URLs, or URL patterns with * such
as */gate.php. Defanged values are accepted. Values are sent 500 at a time;
those not added are listed under skipped with why.`,
	Example: `  urlquery-cli monitoring watchlist create "Kit X" evil.example '*/gate.php'
  urlquery-cli monitoring watchlist create "Kit X" --file iocs.txt --summary`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		values, err := indicatorValues(cmd, args[1:])
		if err != nil {
			return err
		}
		first := values[:min(len(values), api.MaxIndicators)]
		data, err := c.CreateWatchlist(cmd.Context(), api.WatchlistRequest{Name: &args[0], Indicators: first})
		if err != nil {
			return err
		}
		var created createdWatchlist
		if err := api.Decode(data, &created); err != nil {
			return err
		}
		if len(values) > len(first) {
			var w api.Watchlist
			if err := api.Decode(created.Watchlist, &w); err != nil {
				return err
			}
			more, err := addIndicators(cmd.Context(), c, w.ID, values[len(first):])
			created.Added = append(created.Added, more.Added...)
			created.Skipped = append(created.Skipped, more.Skipped...)
			if err != nil {
				return fmt.Errorf("watchlist %s created, but adding the rest failed: %w", w.ID, err)
			}
			if created.Watchlist, err = c.Watchlist(cmd.Context(), w.ID); err != nil {
				return err
			}
		}
		out, err := json.Marshal(created)
		if err != nil {
			return err
		}
		return show(cmd, out, func(w *tabwriter.Writer, cw api.CreatedWatchlist) {
			printWatchlists(w, []api.Watchlist{cw.Watchlist})
			fmt.Fprintln(w)
			printBatch(w, cw.IndicatorBatch)
		})
	},
}

var watchlistAddCmd = &cobra.Command{
	Use:   "add <watchlist_id> [indicator...]",
	Short: "Add indicators to a watchlist",
	Long: `Add indicators given as arguments, or in a file with --file, 500 at a time.
Values not added are listed under skipped with why: invalid, exists, or limit
when your limit was reached.`,
	Example: `  urlquery-cli monitoring watchlist add <watchlist_id> new-gate.example
  feed-export | urlquery-cli monitoring watchlist add <watchlist_id> --file - --summary`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		values, err := indicatorValues(cmd, args[1:])
		if err != nil {
			return err
		}
		if len(values) == 0 {
			return fmt.Errorf("give indicators as arguments or with --file")
		}
		result, err := addIndicators(cmd.Context(), c, args[0], values)
		if err != nil {
			return err
		}
		out, err := json.Marshal(result)
		if err != nil {
			return err
		}
		return show(cmd, out, printBatch)
	},
}

var watchlistIndicatorsCmd = &cobra.Command{
	Use:   "indicators <watchlist_id>",
	Short: "List a watchlist's indicators",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.WatchlistIndicators(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list struct{ Items []api.Indicator }) {
			fmt.Fprintln(w, "KIND\tVALUE")
			for _, i := range list.Items {
				fmt.Fprintf(w, "%s\t%s\n", i.Kind, i.Value)
			}
		})
	},
}

var watchlistRemoveCmd = &cobra.Command{
	Use:     "remove <watchlist_id> <kind> <value>",
	Short:   "Remove an indicator; the reports it matched stay listed",
	Example: `  urlquery-cli monitoring watchlist remove <watchlist_id> domain evil.example`,
	Args:    cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		if err := c.RemoveWatchlistIndicator(cmd.Context(), args[0], args[1], args[2]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Removed", args[1], args[2])
		return nil
	},
}

var watchlistReportsCmd = &cobra.Command{
	Use:   "reports <watchlist_id>",
	Short: "List the reports a watchlist matched, newest first",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.WatchlistReports(cmd.Context(), args[0], listRequest(cmd))
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list api.WatchlistReportList) {
			fmt.Fprintln(w, "OBSERVED AT\tREPORT ID\tMATCHED\tURL")
			for _, r := range list.Items {
				matched := make([]string, 0, len(r.Matches))
				for _, m := range r.Matches {
					matched = append(matched, m.Value+" ("+strings.Join(m.SeenAs, ",")+")")
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", timestamp(r.ObservedAt), r.ReportID, short(strings.Join(matched, "; "), 60), short(r.URL, 80))
			}
			if list.Hidden > 0 {
				fmt.Fprintf(w, "\n%d matched reports you cannot open are not listed\n", list.Hidden)
			}
			nextPage(w, list.Page)
		})
	},
}

var watchlistStatsCmd = &cobra.Command{
	Use:   "stats <watchlist_id>",
	Short: "Show a watchlist's activity over 7, 30 or 90 days",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		days, _ := cmd.Flags().GetInt("days")
		data, err := c.WatchlistStats(cmd.Context(), args[0], days)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, s api.WatchlistStats) {
			fmt.Fprintf(w, "last %d days: %d reports, %d sites, %d indicators matched, last %s\n", s.Days, s.Reports, s.Sites, s.Matched, timestamp(s.LastReportAt))
			if len(s.TopIndicators) > 0 {
				fmt.Fprintln(w, "\nKIND\tINDICATOR\tREPORTS")
				for _, i := range s.TopIndicators {
					fmt.Fprintf(w, "%s\t%s\t%d\n", i.Kind, i.Value, i.Reports)
				}
			}
			fmt.Fprintln(w, "\nDATE\tREPORTS")
			for _, d := range s.Daily {
				fmt.Fprintf(w, "%s\t%d\n", d.Date, d.Reports)
			}
		})
	},
}

var watchlistUpdateCmd = &cobra.Command{
	Use:   "update <watchlist_id>",
	Short: "Rename, pause or resume a watchlist",
	Example: `  urlquery-cli monitoring watchlist update <watchlist_id> --name "Kit X v2"
  urlquery-cli monitoring watchlist update <watchlist_id> --enabled=false`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		var request api.WatchlistRequest
		request.Name = stringFlag(cmd, "name")
		request.Enabled = boolFlag(cmd, "enabled")
		if request.Name == nil && request.Enabled == nil {
			return fmt.Errorf("give --name or --enabled")
		}
		data, err := c.UpdateWatchlist(cmd.Context(), args[0], request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, l api.Watchlist) { printWatchlists(w, []api.Watchlist{l}) })
	},
}

var watchlistDeleteCmd = &cobra.Command{
	Use:   "delete <watchlist_id>",
	Short: "Delete a watchlist, its indicators and its list of reports",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes && !confirm("Delete watchlist "+args[0]+", its indicators and its list of reports?") {
			return fmt.Errorf("not deleted")
		}
		if err := c.DeleteWatchlist(cmd.Context(), args[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Deleted", args[0])
		return nil
	},
}

var pageMonitorListCmd = &cobra.Command{
	Use:   "list",
	Short: "List your page monitors",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.PageMonitors(cmd.Context())
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list struct{ Items []api.PageMonitor }) { printPageMonitors(w, list.Items) })
	},
}

var pageMonitorGetCmd = &cobra.Command{
	Use:   "get <monitor_id>",
	Short: "Show a page monitor",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.PageMonitor(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, m api.PageMonitor) { printPageMonitors(w, []api.PageMonitor{m}) })
	},
}

var pageMonitorCreateCmd = &cobra.Command{
	Use:   "create <report_id>",
	Short: "Monitor a report's URL for changes",
	Long: `Create a page monitor from a baseline report you can read. Its URL is
rescanned with the report's scan settings, and every scan is compared with
the report. The first scan runs within a minute. Flags you do not give take
the API's defaults.`,
	Example: `  urlquery-cli monitoring page create <report_id> --interval daily
  urlquery-cli monitoring page create <report_id> --changed page=moderate,script=minor --ignore 'https://www.google-analytics.com/*'`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		request := pageMonitorFlags(cmd)
		request.ReportID = args[0]
		data, err := c.CreatePageMonitor(cmd.Context(), request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, m api.PageMonitor) { printPageMonitors(w, []api.PageMonitor{m}) })
	},
}

var pageMonitorUpdateCmd = &cobra.Command{
	Use:   "update <monitor_id>",
	Short: "Change, pause or resume a page monitor",
	Long:  `Change a page monitor. Flags you do not give keep their values; a list flag replaces the monitor's list.`,
	Example: `  urlquery-cli monitoring page update <monitor_id> --interval weekly
  urlquery-cli monitoring page update <monitor_id> --enabled=false`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		request := pageMonitorFlags(cmd)
		request.Enabled = boolFlag(cmd, "enabled")
		data, err := c.UpdatePageMonitor(cmd.Context(), args[0], request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, m api.PageMonitor) { printPageMonitors(w, []api.PageMonitor{m}) })
	},
}

var pageMonitorRunsCmd = &cobra.Command{
	Use:   "runs <monitor_id>",
	Short: "List a page monitor's latest scans and how they differ from the baseline",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		limit, _ := cmd.Flags().GetInt("limit")
		data, err := c.PageMonitorRuns(cmd.Context(), args[0], limit)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list struct{ Items []api.PageMonitorRun }) {
			fmt.Fprintln(w, "SUBMITTED AT\tSTATUS\tREPORT ID\tCHANGES")
			for _, r := range list.Items {
				changes := strings.Join(r.Changes, ",")
				if r.Error != "" {
					changes = r.Error
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", timestamp(r.SubmittedAt), r.Status, r.ReportID, changes)
			}
		})
	},
}

var pageMonitorBaselineCmd = &cobra.Command{
	Use:   "baseline <monitor_id> <report_id>",
	Short: "Make another report of the monitor's URL its baseline",
	Args:  cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.SetPageMonitorBaseline(cmd.Context(), args[0], args[1])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, m api.PageMonitor) { printPageMonitors(w, []api.PageMonitor{m}) })
	},
}

var pageMonitorDeleteCmd = &cobra.Command{
	Use:   "delete <monitor_id>",
	Short: "Delete a page monitor and its runs; the reports are kept",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes && !confirm("Delete page monitor "+args[0]+" and its runs?") {
			return fmt.Errorf("not deleted")
		}
		if err := c.DeletePageMonitor(cmd.Context(), args[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Deleted", args[0])
		return nil
	},
}

// pageMonitorFlags returns the page monitor settings given on the command
// line; the others are left out.
func pageMonitorFlags(cmd *cobra.Command) api.PageMonitorRequest {
	request := api.PageMonitorRequest{
		Name: stringFlag(cmd, "name"), Interval: stringFlag(cmd, "interval"),
		Access: stringFlag(cmd, "access"), Scope: stringFlag(cmd, "scope"),
	}
	flags := cmd.Flags()
	for name, field := range map[string]*[]string{"checks": &request.Checks, "new": &request.New, "only": &request.Only, "ignore": &request.Ignore} {
		if flags.Changed(name) {
			*field, _ = flags.GetStringSlice(name)
			if *field == nil {
				*field = []string{}
			}
		}
	}
	if flags.Changed("changed") {
		request.Changed, _ = flags.GetStringToString("changed")
	}
	return request
}

// stringFlag is the flag's value when it was given, else nil.
func stringFlag(cmd *cobra.Command, name string) *string {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	value, _ := cmd.Flags().GetString(name)
	return &value
}

// boolFlag is the flag's value when it was given, else nil.
func boolFlag(cmd *cobra.Command, name string) *bool {
	if !cmd.Flags().Changed(name) {
		return nil
	}
	value, _ := cmd.Flags().GetBool(name)
	return &value
}

func init() {
	for _, cmd := range []*cobra.Command{watchlistCreateCmd, watchlistAddCmd} {
		cmd.Flags().String("file", "", `file of indicators, whitespace separated ("-" for standard input)`)
	}
	watchlistUpdateCmd.Flags().String("name", "", "new name")
	watchlistUpdateCmd.Flags().Bool("enabled", true, "false pauses the watchlist, true resumes it")
	watchlistStatsCmd.Flags().Int("days", 0, "7, 30 or 90 (default from the API)")
	addListFlags(watchlistReportsCmd)

	for _, cmd := range []*cobra.Command{pageMonitorCreateCmd, pageMonitorUpdateCmd} {
		cmd.Flags().String("name", "", "name (a new monitor: the report's title)")
		cmd.Flags().String("interval", "", "hourly, 6h, daily or weekly (a new monitor: daily)")
		cmd.Flags().String("access", "", "access of the scans' reports: public, restricted or private")
		cmd.Flags().String("scope", "", "site compares the site's resources, all every resource")
		cmd.Flags().StringSlice("checks", nil, "page checks: redirect, http_status, new_hosts, certificate, new_detections")
		cmd.Flags().StringSlice("new", nil, "resource types whose new URLs count: script, style, image, font, media, frame")
		cmd.Flags().StringToString("changed", nil, "resource type=level of changed content that counts: exact, minor, moderate, major")
		cmd.Flags().StringSlice("ignore", nil, "resource URLs never compared, such as https://cdn.example/*; * matches any text")
		cmd.Flags().StringSlice("only", nil, "the only resource URLs compared, exact URLs without *")
	}
	pageMonitorUpdateCmd.Flags().Bool("enabled", true, "false pauses the monitor, true resumes it")
	pageMonitorRunsCmd.Flags().Int("limit", 0, "runs to show (default from the API)")
	for _, cmd := range []*cobra.Command{watchlistDeleteCmd, pageMonitorDeleteCmd} {
		cmd.Flags().Bool("yes", false, "do not ask for confirmation")
	}

	addSummary(watchlistListCmd, watchlistGetCmd, watchlistCreateCmd, watchlistAddCmd, watchlistIndicatorsCmd,
		watchlistReportsCmd, watchlistStatsCmd, watchlistUpdateCmd,
		pageMonitorListCmd, pageMonitorGetCmd, pageMonitorCreateCmd, pageMonitorUpdateCmd, pageMonitorRunsCmd, pageMonitorBaselineCmd)
	watchlistCmd.AddCommand(watchlistListCmd, watchlistGetCmd, watchlistCreateCmd, watchlistAddCmd, watchlistIndicatorsCmd,
		watchlistRemoveCmd, watchlistReportsCmd, watchlistStatsCmd, watchlistUpdateCmd, watchlistDeleteCmd)
	pageMonitorCmd.AddCommand(pageMonitorListCmd, pageMonitorGetCmd, pageMonitorCreateCmd, pageMonitorUpdateCmd,
		pageMonitorRunsCmd, pageMonitorBaselineCmd, pageMonitorDeleteCmd)
	monitoringCmd.AddCommand(watchlistCmd, pageMonitorCmd)
	rootCmd.AddCommand(monitoringCmd)
}
