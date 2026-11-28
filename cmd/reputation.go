package cmd

import (
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
)

var reputationCmd = &cobra.Command{
	Use:   "reputation",
	Short: "Look up or export URL reputation",
}

var reputationLookupCmd = &cobra.Command{
	Use:   "lookup <url>",
	Short: "Show urlquery's verdict for a URL",
	Long: `Show urlquery's verdict for a URL over the last 30 days: malicious, suspicious,
benign or unknown. applied_to says whether it comes from the exact URL or its
host name.`,
	Example: `  urlquery-cli reputation lookup https://example.com/login --summary`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.LookupReputation(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, r api.ReputationLookup) {
			fmt.Fprintln(w, "VERDICT\tAPPLIED TO\tINPUT")
			fmt.Fprintf(w, "%s\t%s\t%s\n", r.Verdict, r.AppliedTo, r.Input)
		})
	},
}

var reputationExportCmd = &cobra.Command{
	Use:   "export",
	Short: "Export reputation indicators as NDJSON",
	Long: `Export urlquery's reputation indicators as NDJSON: a metadata record, one
record per indicator, and a completion record last. An export without the
completion record is incomplete; discard it. Needs the reputation_export
capability.

The export goes to standard output, or to --file.`,
	Example: `  urlquery-cli reputation export --timeframe 7d --type url --type domain --file indicators.ndjson`,
	Args:    cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		flags := cmd.Flags()
		var request api.ExportRequest
		request.Timeframe, _ = flags.GetString("timeframe")
		request.AsOf, _ = flags.GetString("as-of")
		request.Types, _ = flags.GetStringArray("type")
		file, _ := flags.GetString("file")
		if file == "" {
			file = "-"
		}
		return save(file, func(w io.Writer) error {
			return c.ExportReputation(cmd.Context(), request, w)
		})
	},
}

func init() {
	addSummary(reputationLookupCmd)
	flags := reputationExportCmd.Flags()
	flags.String("timeframe", "", "how far back: a number followed by h or d, or all (default from the API)")
	flags.String("as-of", "", "RFC 3339 time the export is evaluated at (default now)")
	flags.StringArray("type", nil, "indicator type to include (repeatable; default all)")
	flags.String("file", "", "file to save to (default standard output)")

	reputationCmd.AddCommand(reputationLookupCmd, reputationExportCmd)
	rootCmd.AddCommand(reputationCmd)
}
