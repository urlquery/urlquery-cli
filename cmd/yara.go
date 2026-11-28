package cmd

import (
	"fmt"
	"sort"
	"strings"
	"text/tabwriter"

	"github.com/spf13/cobra"

	"github.com/urlquery/urlquery-cli/internal/api"
)

var yaraCmd = &cobra.Command{
	Use:   "yara",
	Short: "Manage YARA rule sets and rules",
	Long: `Manage your YARA rule sets and rules, check sources, and test them against a
report. Rules match new reports as they are analyzed; matches appear in
'report recent --scope alerted' and 'yara rule matches'.

Rule sources are read from a file, or standard input with "-".`,
}

var yaraSetCmd = &cobra.Command{Use: "set", Short: "Manage rule sets"}
var yaraRuleCmd = &cobra.Command{Use: "rule", Short: "Manage rules"}

func printSets(w *tabwriter.Writer, sets []api.YARASet) {
	fmt.Fprintln(w, "SET ID\tNAME\tVISIBILITY\tRULES\tDESCRIPTION")
	for _, s := range sets {
		fmt.Fprintf(w, "%s\t%s\t%s\t%d\t%s\n", s.ID, s.Name, s.Visibility, s.Rules, short(s.Description, 60))
	}
}

func printRules(w *tabwriter.Writer, rules []api.YARARule) {
	fmt.Fprintln(w, "RULE ID\tNAME\tENABLED\tRULES\tVISIBILITY\tALERTS\tTEAM EDIT")
	for _, r := range rules {
		fmt.Fprintf(w, "%s\t%s\t%t\t%d\t%s\t%s\t%t\n", r.ID, r.Name, r.Enabled, r.RuleCount, r.Visibility, r.AlertVisibility, r.CanTeamEdit)
	}
}

func printValidation(w *tabwriter.Writer, v api.YARAValidation) {
	fmt.Fprintf(w, "valid: %t, rules: %d\n", v.Valid, v.RuleCount)
	for _, d := range v.Diagnostics {
		fmt.Fprintf(w, "line %d\t%s\t%s\n", d.Line, d.Level, d.Message)
	}
}

func printRuleStats(w *tabwriter.Writer, s api.YARARuleStats) {
	fmt.Fprintf(w, "rule %s, last %d days, enabled: %t\n", s.RuleID, s.Days, s.Enabled)
	fmt.Fprintf(w, "matches\t%d (%d from you or your team)\n", s.Matches, s.OwnMatches)
	fmt.Fprintf(w, "hosts\t%d FQDNs, %d domains\n", s.FQDNs, s.Domains)
	if s.Matches > 0 {
		fmt.Fprintf(w, "first / last\t%s / %s\n", timestamp(s.FirstMatchAt), timestamp(s.LastMatchAt))
	}
	severities := make([]string, 0, len(s.Severity))
	for severity := range s.Severity {
		severities = append(severities, severity)
	}
	sort.Strings(severities)
	for _, severity := range severities {
		fmt.Fprintf(w, "severity %s\t%d\n", severity, s.Severity[severity])
	}
	if len(s.MatchedRules) > 0 {
		fmt.Fprintln(w, "\nRULE\tMATCHES")
		for _, r := range s.MatchedRules {
			fmt.Fprintf(w, "%s\t%d\n", r.Name, r.Matches)
		}
	}
	fmt.Fprintln(w, "\nDATE\tMATCHES")
	for _, d := range s.Daily {
		fmt.Fprintf(w, "%s\t%d\n", d.Date, d.Matches)
	}
}

var yaraSetListCmd = &cobra.Command{
	Use:   "list",
	Short: "List the rule sets you can see",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.YARASets(cmd.Context())
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list struct{ Items []api.YARASet }) {
			printSets(w, list.Items)
		})
	},
}

var yaraSetGetCmd = &cobra.Command{
	Use:   "get <set_id>",
	Short: "Show a rule set",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.YARASet(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, s api.YARASet) { printSets(w, []api.YARASet{s}) })
	},
}

var yaraSetCreateCmd = &cobra.Command{
	Use:     "create <name>",
	Short:   "Create a rule set",
	Example: `  urlquery-cli yara set create "Phishing kits" --visibility team`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		request := api.YARASetRequest{Name: args[0]}
		request.Description, _ = cmd.Flags().GetString("description")
		request.Visibility, _ = cmd.Flags().GetString("visibility")
		data, err := c.CreateYARASet(cmd.Context(), request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, s api.YARASet) { printSets(w, []api.YARASet{s}) })
	},
}

var yaraSetUpdateCmd = &cobra.Command{
	Use:   "update <set_id>",
	Short: "Change a rule set's name, description or visibility",
	Long:  `Change a rule set you own. Fields you do not give keep their current values.`,
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		current, err := c.YARASet(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		var set api.YARASet
		if err := api.Decode(current, &set); err != nil {
			return err
		}
		request := api.YARASetRequest{Name: set.Name, Description: set.Description, Visibility: set.Visibility}
		flags := cmd.Flags()
		if flags.Changed("name") {
			request.Name, _ = flags.GetString("name")
		}
		if flags.Changed("description") {
			request.Description, _ = flags.GetString("description")
		}
		if flags.Changed("visibility") {
			request.Visibility, _ = flags.GetString("visibility")
		}
		data, err := c.UpdateYARASet(cmd.Context(), args[0], request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, s api.YARASet) { printSets(w, []api.YARASet{s}) })
	},
}

var yaraSetDeleteCmd = &cobra.Command{
	Use:   "delete <set_id>",
	Short: "Delete a rule set and its rules",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes && !confirm("Delete rule set "+args[0]+" and all its rules?") {
			return fmt.Errorf("not deleted")
		}
		if err := c.DeleteYARASet(cmd.Context(), args[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Deleted", args[0])
		return nil
	},
}

var yaraRuleListCmd = &cobra.Command{
	Use:   "list <set_id>",
	Short: "List the rules in a set",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.YARARules(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list struct{ Items []api.YARARule }) {
			printRules(w, list.Items)
		})
	},
}

var yaraRuleGetCmd = &cobra.Command{
	Use:   "get <rule_id>",
	Short: "Show a rule; --source prints only its source",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		data, err := c.YARARule(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		if source, _ := cmd.Flags().GetBool("source"); source {
			var rule api.YARARule
			if err := api.Decode(data, &rule); err != nil {
				return err
			}
			fmt.Fprint(stdout, rule.Content)
			if !strings.HasSuffix(rule.Content, "\n") {
				fmt.Fprintln(stdout)
			}
			return nil
		}
		return show(cmd, data, func(w *tabwriter.Writer, r api.YARARule) { printRules(w, []api.YARARule{r}) })
	},
}

var yaraRuleCreateCmd = &cobra.Command{
	Use:   "create <set_id> <name> <file>",
	Short: "Create a rule from a source file",
	Example: `  urlquery-cli yara rule create 01J... "Kit loader" kit.yar --visibility team
  cat kit.yar | urlquery-cli yara rule create 01J... "Kit loader" -`,
	Args: cobra.ExactArgs(3),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		content, err := readSource(args[2])
		if err != nil {
			return err
		}
		request := api.YARARuleRequest{Name: args[1], Content: content}
		applyRuleFlags(cmd, &request)
		data, err := c.CreateYARARule(cmd.Context(), args[0], request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, r api.YARARule) { printRules(w, []api.YARARule{r}) })
	},
}

var yaraRuleUpdateCmd = &cobra.Command{
	Use:   "update <rule_id>",
	Short: "Change a rule's source or settings",
	Long: `Change a rule. Fields you do not give keep their current values: --file
replaces the source, and --enabled=false switches the rule off.`,
	Example: `  urlquery-cli yara rule update 01J... --file kit.yar
  urlquery-cli yara rule update 01J... --enabled=false`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		current, err := c.YARARule(cmd.Context(), args[0])
		if err != nil {
			return err
		}
		var rule api.YARARule
		if err := api.Decode(current, &rule); err != nil {
			return err
		}
		request := api.YARARuleRequest{
			Name: rule.Name, Description: rule.Description, Content: rule.Content,
			Visibility: rule.Visibility, AlertVisibility: rule.AlertVisibility, CanTeamEdit: &rule.CanTeamEdit,
		}
		if file, _ := cmd.Flags().GetString("file"); file != "" {
			if request.Content, err = readSource(file); err != nil {
				return err
			}
		}
		if cmd.Flags().Changed("name") {
			request.Name, _ = cmd.Flags().GetString("name")
		}
		applyRuleFlags(cmd, &request)
		data, err := c.UpdateYARARule(cmd.Context(), args[0], request)
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, r api.YARARule) { printRules(w, []api.YARARule{r}) })
	},
}

// applyRuleFlags sets the rule settings given on the command line.
func applyRuleFlags(cmd *cobra.Command, request *api.YARARuleRequest) {
	flags := cmd.Flags()
	if flags.Changed("description") {
		request.Description, _ = flags.GetString("description")
	}
	if flags.Changed("visibility") {
		request.Visibility, _ = flags.GetString("visibility")
	}
	if flags.Changed("alert-visibility") {
		request.AlertVisibility, _ = flags.GetString("alert-visibility")
	}
	if flags.Changed("can-team-edit") {
		value, _ := flags.GetBool("can-team-edit")
		request.CanTeamEdit = &value
	}
	if flags.Lookup("enabled") != nil && flags.Changed("enabled") {
		value, _ := flags.GetBool("enabled")
		request.Enabled = &value
	}
}

var yaraRuleDeleteCmd = &cobra.Command{
	Use:   "delete <rule_id>",
	Short: "Delete a rule",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		if yes, _ := cmd.Flags().GetBool("yes"); !yes && !confirm("Delete rule "+args[0]+"?") {
			return fmt.Errorf("not deleted")
		}
		if err := c.DeleteYARARule(cmd.Context(), args[0]); err != nil {
			return err
		}
		fmt.Fprintln(stdout, "Deleted", args[0])
		return nil
	},
}

var yaraRuleStatsCmd = &cobra.Command{
	Use:   "stats <rule_id>",
	Short: "Show a rule's match statistics",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		days, _ := cmd.Flags().GetInt("days")
		data, err := c.YARARuleStats(cmd.Context(), args[0], days)
		if err != nil {
			return err
		}
		return show(cmd, data, printRuleStats)
	},
}

var yaraRuleMatchesCmd = &cobra.Command{
	Use:   "matches <rule_id>",
	Short: "List the reports a rule matched",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		days, _ := cmd.Flags().GetInt("days")
		data, err := c.YARARuleMatches(cmd.Context(), args[0], days, listRequest(cmd))
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, list api.YARAMatchList) {
			fmt.Fprintln(w, "MATCHED AT\tREPORT ID\tVERDICT\tURL")
			for _, m := range list.Items {
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", timestamp(m.MatchedAt), m.ReportID, m.Verdict, short(m.URL, 80))
			}
			if list.Hidden > 0 {
				fmt.Fprintf(w, "\n%d matches in reports you cannot see are not listed\n", list.Hidden)
			}
			nextPage(w, list.Page)
		})
	},
}

var yaraValidateCmd = &cobra.Command{
	Use:     "validate <file>",
	Short:   "Check that a rule source compiles",
	Example: `  urlquery-cli yara validate kit.yar --summary`,
	Args:    cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		content, err := readSource(args[0])
		if err != nil {
			return err
		}
		data, err := c.ValidateYARA(cmd.Context(), content)
		if err != nil {
			return err
		}
		return show(cmd, data, printValidation)
	},
}

var yaraTestCmd = &cobra.Command{
	Use:   "test <file> <report_id>",
	Short: "Run a rule source against a report",
	Long: `Run a rule source against the final DOM, scripts and stored response bodies
of a report you can read, without saving the rule. Content written with
document.write, and files inside archives, are not tested.`,
	Example: `  urlquery-cli yara test kit.yar 0bd0eba2-82c7-4c39-bdec-dfa9d9fc582e --summary`,
	Args:    cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		c, err := client()
		if err != nil {
			return err
		}
		content, err := readSource(args[0])
		if err != nil {
			return err
		}
		data, err := c.TestYARA(cmd.Context(), content, args[1])
		if err != nil {
			return err
		}
		return show(cmd, data, func(w *tabwriter.Writer, v api.YARAValidation) {
			printValidation(w, v)
			fmt.Fprintf(w, "scanned: %d, matches: %d\n", v.Scanned, len(v.Matches))
			for _, m := range v.Matches {
				names := make([]string, len(m.Rules))
				for i, r := range m.Rules {
					names[i] = r.Name
				}
				fmt.Fprintf(w, "%s\t%s\t%s\t%s\n", m.Kind, strings.Join(names, ","), m.SHA256, short(m.URL, 80))
			}
		})
	},
}

func init() {
	for _, cmd := range []*cobra.Command{yaraSetCreateCmd, yaraSetUpdateCmd} {
		cmd.Flags().String("description", "", "description")
		cmd.Flags().String("visibility", "", "private or team")
	}
	yaraSetUpdateCmd.Flags().String("name", "", "new name")

	for _, cmd := range []*cobra.Command{yaraRuleCreateCmd, yaraRuleUpdateCmd} {
		cmd.Flags().String("description", "", "description")
		cmd.Flags().String("visibility", "", "who sees the rule: private or team")
		cmd.Flags().String("alert-visibility", "", "who sees its matches: private or team")
		cmd.Flags().Bool("can-team-edit", false, "let teammates change a team rule")
	}
	// New rules are always enabled; only an update can switch one off.
	yaraRuleUpdateCmd.Flags().Bool("enabled", true, "whether the rule matches new reports")
	yaraRuleUpdateCmd.Flags().String("name", "", "new name")
	yaraRuleUpdateCmd.Flags().String("file", "", `new source file ("-" for standard input)`)
	yaraRuleGetCmd.Flags().Bool("source", false, "print only the rule source")

	for _, cmd := range []*cobra.Command{yaraRuleStatsCmd, yaraRuleMatchesCmd} {
		cmd.Flags().Int("days", 0, "days to look back (default from the API)")
	}
	addListFlags(yaraRuleMatchesCmd)
	for _, cmd := range []*cobra.Command{yaraSetDeleteCmd, yaraRuleDeleteCmd} {
		cmd.Flags().Bool("yes", false, "do not ask for confirmation")
	}

	addSummary(yaraSetListCmd, yaraSetGetCmd, yaraSetCreateCmd, yaraSetUpdateCmd,
		yaraRuleListCmd, yaraRuleGetCmd, yaraRuleCreateCmd, yaraRuleUpdateCmd, yaraRuleStatsCmd, yaraRuleMatchesCmd,
		yaraValidateCmd, yaraTestCmd)
	yaraSetCmd.AddCommand(yaraSetListCmd, yaraSetGetCmd, yaraSetCreateCmd, yaraSetUpdateCmd, yaraSetDeleteCmd)
	yaraRuleCmd.AddCommand(yaraRuleListCmd, yaraRuleGetCmd, yaraRuleCreateCmd, yaraRuleUpdateCmd, yaraRuleDeleteCmd, yaraRuleStatsCmd, yaraRuleMatchesCmd)
	yaraCmd.AddCommand(yaraSetCmd, yaraRuleCmd, yaraValidateCmd, yaraTestCmd)
	rootCmd.AddCommand(yaraCmd)
}
