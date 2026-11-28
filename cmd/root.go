// Package cmd holds the urlquery-cli commands.
package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"reflect"
	"strings"
	"text/tabwriter"
	"unicode/utf8"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"

	"github.com/urlquery/urlquery-cli/internal/api"
)

const configName = ".urlquery-cli"

var rootCmd = &cobra.Command{
	Use:   "urlquery-cli",
	Short: "Command-line client for the urlquery v2 API",
	Long: `urlquery-cli calls the urlquery v2 API (/public/v2): submit URLs, read and
search reports, look up reputation, explore hosts, and manage YARA rules,
watchlists and page monitors.

Output is the API's JSON data. Commands with a natural table, such as lists,
also take --summary.

Settings come from flags, then URLQUERY_* environment variables, then
~/.urlquery-cli.yaml (see 'urlquery-cli config').

Documentation: https://docs.urlquery.net/docs/cli/overview`,
	SilenceUsage:  true,
	SilenceErrors: true,
	PersistentPreRunE: func(cmd *cobra.Command, args []string) error {
		return loadConfig()
	},
}

func init() {
	flags := rootCmd.PersistentFlags()
	flags.String("apikey", "", "API key (default from config or URLQUERY_APIKEY)")
	flags.String("base-url", "", "API address (default "+api.DefaultBaseURL+")")
	flags.String("output", "", "directory for downloaded files (default the current directory)")
	_ = viper.BindPFlag("apikey", flags.Lookup("apikey"))
	_ = viper.BindPFlag("base_url", flags.Lookup("base-url"))
	_ = viper.BindPFlag("output", flags.Lookup("output"))
}

// Execute runs the CLI, which reports version with --version. Ctrl-C
// cancels the request in flight.
func Execute(version string) {
	rootCmd.Version = version
	flush := guardTerminals()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	err := rootCmd.ExecuteContext(ctx)
	stop()
	if err != nil {
		fmt.Fprintln(stderr, "Error:", err)
	}
	flush()
	if err != nil {
		os.Exit(1)
	}
}

// configPath is the config file, in the home directory.
func configPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("find home directory: %w", err)
	}
	return filepath.Join(home, configName+".yaml"), nil
}

func loadConfig() error {
	path, err := configPath()
	if err != nil {
		return err
	}
	viper.SetConfigFile(path)
	viper.SetEnvPrefix("URLQUERY")
	viper.SetEnvKeyReplacer(strings.NewReplacer("-", "_"))
	viper.AutomaticEnv()
	if err := viper.ReadInConfig(); err != nil && !errors.Is(err, os.ErrNotExist) {
		var notFound viper.ConfigFileNotFoundError
		if !errors.As(err, &notFound) {
			return fmt.Errorf("read %s: %w", path, err)
		}
	}
	return nil
}

// client returns an API client for the configured key and address.
func client() (*api.Client, error) {
	key := viper.GetString("apikey")
	if key == "" {
		return nil, errors.New("an API key is required: run 'urlquery-cli config set apikey <key>', set URLQUERY_APIKEY, or pass --apikey")
	}
	return api.New(key, api.BaseURL(viper.GetString("base_url")), api.Version(rootCmd.Version)), nil
}

// addSummary gives commands the --summary flag.
func addSummary(cmds ...*cobra.Command) {
	for _, cmd := range cmds {
		cmd.Flags().Bool("summary", false, "print a short table instead of JSON")
	}
}

func summary(cmd *cobra.Command) bool {
	value, _ := cmd.Flags().GetBool("summary")
	return value
}

// printJSON prints API data indented.
func printJSON(data json.RawMessage) error {
	var out bytes.Buffer
	if err := json.Indent(&out, data, "", "  "); err != nil {
		return fmt.Errorf("%w: %v", api.ErrInvalidResponse, err)
	}
	out.WriteByte('\n')
	_, err := out.WriteTo(stdout)
	return err
}

// show prints data as JSON, or decodes it into model and prints the
// summary with --summary.
func show[T any](cmd *cobra.Command, data json.RawMessage, print func(*tabwriter.Writer, T)) error {
	if !summary(cmd) {
		return printJSON(data)
	}
	var model T
	if err := api.Decode(data, &model); err != nil {
		return err
	}
	// Report values become table cells; see cell.
	cleanStrings(reflect.ValueOf(&model))
	w := tabwriter.NewWriter(stdout, 0, 0, 2, ' ', 0)
	print(w, model)
	return w.Flush()
}

// outputFile returns where to save a download: file when given, else name in
// the output directory. "-" is standard output.
func outputFile(file, name string) string {
	if file != "" {
		return file
	}
	return filepath.Join(viper.GetString("output"), name)
}

// save writes a download to path, or to standard output for "-". The file is
// removed again when the download fails.
func save(path string, download func(io.Writer) error) error {
	if path == "-" {
		return download(stdout)
	}
	if dir := filepath.Dir(path); dir != "." {
		if err := os.MkdirAll(dir, 0o755); err != nil {
			return err
		}
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	if err := download(f); err != nil {
		f.Close()
		os.Remove(path)
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	fmt.Fprintln(stderr, "Saved", path)
	return nil
}

// readSource reads a file, or standard input for "-".
func readSource(path string) (string, error) {
	var data []byte
	var err error
	if path == "-" {
		data, err = io.ReadAll(os.Stdin)
	} else {
		data, err = os.ReadFile(path)
	}
	if err != nil {
		return "", err
	}
	return string(data), nil
}

// short trims a value for a table column to at most max characters, ending
// in "…" when it was cut.
func short(value string, max int) string {
	if utf8.RuneCountInString(value) <= max {
		return value
	}
	// Cut whole characters, so an IDN host or a non-ASCII title is never
	// split inside a character.
	return string([]rune(value)[:max-1]) + "…"
}

// timestamp shortens an RFC 3339 time to "2006-01-02 15:04:05" (UTC as sent).
func timestamp(value string) string {
	if len(value) < 19 {
		return value
	}
	return strings.Replace(value[:19], "T", " ", 1)
}

// nextPage prints how to fetch the next cursor page.
func nextPage(w io.Writer, page api.CursorPage) {
	if page.HasMore && page.NextCursor != "" {
		fmt.Fprintf(w, "\nmore: --cursor %s\n", page.NextCursor)
	}
}

// addListFlags adds cursor paging flags.
func addListFlags(cmd *cobra.Command) {
	cmd.Flags().Int("limit", 0, "results per page (default from the API)")
	cmd.Flags().String("cursor", "", "cursor from the previous page")
}

func listRequest(cmd *cobra.Command) api.ListRequest {
	limit, _ := cmd.Flags().GetInt("limit")
	cursor, _ := cmd.Flags().GetString("cursor")
	return api.ListRequest{Limit: limit, Cursor: cursor}
}
