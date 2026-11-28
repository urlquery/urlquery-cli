package cmd

import (
	"fmt"
	"net/url"
	"slices"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
)

// Query parameters the host commands pass through unchanged, each as a flag
// with dashes for underscores (first_seen_after is --first-seen-after). The
// API validates the values.
var (
	pageParams       = []string{"limit", "sort", "order", "cursor"}
	cookieParams     = []string{"secure", "http_only", "partitioned", "host_only", "persistent", "same_site", "path"}
	hostListParams   = slices.Concat(api.HostPivots, []string{"include_apex"}, cookieParams, pageParams)
	hostSearchParams = slices.Concat([]string{
		"first_seen_after", "first_seen_before", "last_seen_after", "last_seen_before",
	}, relationFilterParams(), pageParams)
	hostRelationsParams = slices.Concat([]string{"direction", "type"}, pageParams)
	relationsParams     = slices.Concat([]string{"source", "target", "type"}, pageParams)
)

func relationFilterParams() []string {
	var params []string
	for _, direction := range []string{"incoming", "outgoing"} {
		params = append(params, direction+"_relation_type")
		for _, bound := range []string{"min", "max"} {
			for _, metric := range []string{"total", "relation_count", "relation_ratio"} {
				params = append(params, bound+"_"+direction+"_"+metric)
			}
		}
	}
	return params
}

func flagName(param string) string { return strings.ReplaceAll(param, "_", "-") }

func addQueryFlags(cmd *cobra.Command, params []string, usage map[string]string) {
	for _, param := range params {
		cmd.Flags().String(flagName(param), "", usage[param])
	}
}

// queryFromFlags returns the set flags as query parameters.
func queryFromFlags(cmd *cobra.Command, params []string) url.Values {
	query := url.Values{}
	for _, param := range params {
		if value, _ := cmd.Flags().GetString(flagName(param)); value != "" {
			query.Set(param, value)
		}
	}
	return query
}

var pageUsage = map[string]string{
	"limit":  "results per page (default from the API)",
	"sort":   "first_seen or last_seen (search also takes relation metrics)",
	"order":  "asc or desc",
	"cursor": "cursor from the previous page",
}

var hostCmd = &cobra.Command{
	Use:   "host",
	Short: "Explore host profiles, pivots and relations",
	Long: `Explore what urlquery has observed about host names and IP addresses: their
profiles, the hosts that share a fact (pivots), cohorts by time and relation
metrics, and the redirects, loads, calls and embeds between hosts.`,
}

var hostGetCmd = &cobra.Command{
	Use:   "get <host>",
	Short: "Show a host's profile",
	Example: `  urlquery-cli host get example.com
  urlquery-cli host get 93.184.215.14 --limit 50`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		limit, _ := cmd.Flags().GetInt("limit")
		data, err := c.Host(cmd.Context(), args[0], limit)
		if err != nil {
			return err
		}
		return show(cmd, data, printHostDetails)
	},
}

var hostListCmd = &cobra.Command{
	Use:   "list --<pivot> <value>",
	Short: "List the hosts that share one fact",
	Long: `List the hosts that share one fact. Give exactly one pivot:
--domain, --ip, --asn, --country, --technology, --certificate, --cookie,
--header or --mime (type/subtype).

--include-apex applies to --domain only, and the cookie attribute filters
(--secure, --http-only, --partitioned, --host-only, --persistent, --same-site,
--path) to --cookie only.`,
	Example: `  urlquery-cli host list --cookie _ga --secure true --summary
  urlquery-cli host list --asn 13335 --sort first_seen --order desc`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		query := queryFromFlags(cmd, hostListParams)
		pivots := 0
		for _, pivot := range api.HostPivots {
			if query.Has(pivot) {
				pivots++
			}
		}
		if pivots != 1 {
			return fmt.Errorf("give exactly one pivot: --%s", strings.Join(api.HostPivots, ", --"))
		}
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.ListHosts(cmd.Context(), query)
		if err != nil {
			return err
		}
		return show(cmd, data, printHostList)
	},
}

var hostSearchCmd = &cobra.Command{
	Use:   "search",
	Short: "Find hosts by observation time and relation metrics",
	Long: `Find hosts by when they were seen and by their incoming or outgoing relations.
Times are inclusive RFC 3339 timestamps. Relation count and ratio filters, and
sorting by them, need the matching --incoming-relation-type or
--outgoing-relation-type (redirects_to, loads_from, calls or embeds).`,
	Example: `  urlquery-cli host search --first-seen-after 2026-11-01T00:00:00Z --summary
  urlquery-cli host search --incoming-relation-type redirects_to --min-incoming-relation-count 10`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.SearchHosts(cmd.Context(), queryFromFlags(cmd, hostSearchParams))
		if err != nil {
			return err
		}
		return show(cmd, data, printHostList)
	},
}

var hostRelationsCmd = &cobra.Command{
	Use:   "relations [host]",
	Short: "List relations of a host, or between hosts",
	Long: `With a host, list that host's relations (--direction incoming, outgoing or
both). Without one, list relations across all hosts, optionally limited to a
--source and --target. --type is redirects_to, loads_from, calls or embeds.`,
	Example: `  urlquery-cli host relations example.com --direction outgoing --summary
  urlquery-cli host relations --source example.com --type redirects_to`,
	Args: cobra.MaximumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		var data []byte
		if len(args) == 1 {
			if cmd.Flags().Changed("source") || cmd.Flags().Changed("target") {
				return fmt.Errorf("--source and --target apply only without a host")
			}
			data, err = c.HostRelations(cmd.Context(), args[0], queryFromFlags(cmd, hostRelationsParams))
		} else {
			if cmd.Flags().Changed("direction") {
				return fmt.Errorf("--direction applies only with a host")
			}
			data, err = c.Relations(cmd.Context(), queryFromFlags(cmd, relationsParams))
		}
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list api.RelationList) {
			fmt.Fprintln(w, "SOURCE\tRELATION\tTARGET\tTIMES SEEN\tLAST SEEN")
			for _, r := range list.Items {
				fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\n", r.Source.Host, r.RelationType, r.Target.Host, r.TimesSeen, timestamp(r.LastSeen))
			}
			nextPage(w, list.Page)
		})
	},
}

func printHostDetails(w *tabwriter.Writer, d api.HostDetails) {
	h := d.Host
	fmt.Fprintf(w, "%s (%s)\tfirst seen %s\tlast seen %s\tseen %d times\n", h.Host, h.HostType, timestamp(h.FirstSeen), timestamp(h.LastSeen), h.TimesSeen)
	fmt.Fprintf(w, "relations\t%d incoming\t%d outgoing\n\n", d.RelationCount.Incoming, d.RelationCount.Outgoing)
	fmt.Fprintln(w, "FACT\tVALUE\tDETAIL\tLAST SEEN")
	for _, ip := range d.IPs {
		fmt.Fprintf(w, "ip\t%s\tAS%d %s %s\t%s\n", ip.IP, ip.ASN, short(ip.ASName, 30), ip.CountryCode, timestamp(ip.LastSeen))
	}
	for _, t := range d.Technologies {
		fmt.Fprintf(w, "technology\t%s\t\t%s\n", t.Technology, timestamp(t.LastSeen))
	}
	for _, c := range d.Certificates {
		fmt.Fprintf(w, "certificate\t%s\t%s (issuer %s)\t%s\n", short(c.SHA256, 16), c.SubjectCommonName, c.IssuerCommonName, timestamp(c.LastSeen))
	}
	for _, c := range d.Cookies {
		fmt.Fprintf(w, "cookie\t%s\t\t%s\n", c.Name, timestamp(c.LastSeen))
	}
	for _, h := range d.Headers {
		fmt.Fprintf(w, "header\t%s\t\t%s\n", h.Name, timestamp(h.LastSeen))
	}
	for _, m := range d.MIMETypes {
		fmt.Fprintf(w, "mime\t%s\t\t%s\n", m.MIMEType, timestamp(m.LastSeen))
	}
}

func printHostList(w *tabwriter.Writer, list api.HostList) {
	fmt.Fprintln(w, "HOST\tTYPE\tFIRST SEEN\tLAST SEEN\tTIMES SEEN")
	for _, item := range list.Items {
		h := item.Host
		fmt.Fprintf(w, "%s\t%s\t%s\t%s\t%d\n", h.Host, h.HostType, timestamp(h.FirstSeen), timestamp(h.LastSeen), h.TimesSeen)
	}
	nextPage(w, list.Page)
}

func init() {
	addSummary(hostGetCmd, hostListCmd, hostSearchCmd, hostRelationsCmd)
	hostGetCmd.Flags().Int("limit", 0, "entries per fact list (default from the API)")

	listUsage := map[string]string{
		"include_apex": "with --domain: false to leave out the registrable domain itself (default true)",
		"same_site":    "with --cookie: strict, lax, none or unspecified",
		"path":         "with --cookie: cookie path",
	}
	for _, pivot := range api.HostPivots {
		listUsage[pivot] = "pivot on this " + pivot
	}
	for _, param := range []string{"secure", "http_only", "partitioned", "host_only", "persistent"} {
		listUsage[param] = "with --cookie: true or false"
	}
	for key, value := range pageUsage {
		listUsage[key] = value
	}
	addQueryFlags(hostListCmd, hostListParams, listUsage)

	searchUsage := map[string]string{}
	for key, value := range pageUsage {
		searchUsage[key] = value
	}
	for _, param := range hostSearchParams {
		if searchUsage[param] != "" {
			continue
		}
		if strings.HasSuffix(param, "_relation_type") {
			searchUsage[param] = "redirects_to, loads_from, calls or embeds"
		} else if strings.Contains(param, "seen") {
			searchUsage[param] = "RFC 3339 time (inclusive)"
		} else {
			searchUsage[param] = "number"
		}
	}
	addQueryFlags(hostSearchCmd, hostSearchParams, searchUsage)

	addQueryFlags(hostRelationsCmd, slices.Concat([]string{"direction", "source", "target", "type"}, pageParams), map[string]string{
		"direction": "with a host: incoming, outgoing or both",
		"source":    "without a host: source host name or IP",
		"target":    "without a host: target host name or IP",
		"type":      "redirects_to, loads_from, calls or embeds",
		"limit":     pageUsage["limit"], "sort": pageUsage["sort"], "order": pageUsage["order"], "cursor": pageUsage["cursor"],
	})

	hostCmd.AddCommand(hostGetCmd, hostListCmd, hostSearchCmd, hostRelationsCmd)
	rootCmd.AddCommand(hostCmd)
}
