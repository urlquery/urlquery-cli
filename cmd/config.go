package cmd

import (
	"fmt"
	"os"
	"slices"
	"sort"
	"strings"

	"github.com/spf13/cobra"
	"github.com/spf13/viper"
	"gopkg.in/yaml.v2"
)

// configKeys are the settings the config file may hold, with their meaning.
var configKeys = map[string]string{
	"apikey":      "your urlquery API key",
	"base_url":    "API address, for example https://api.urlquery.net",
	"output":      "directory for downloaded files",
	"access":      "default submission access: public, restricted or private",
	"useragent":   "default submission User-Agent",
	"device_type": "default submission device: desktop, mobile or tablet",
}

var configValues = map[string][]string{
	"access":      {"public", "restricted", "private"},
	"device_type": {"desktop", "mobile", "tablet"},
}

var configCmd = &cobra.Command{
	Use:   "config",
	Short: "Show or change saved settings",
	Long: `Show or change the settings saved in ~/.urlquery-cli.yaml.

Keys:
` + configKeyHelp() + `
Environment variables override the file: URLQUERY_APIKEY, URLQUERY_BASE_URL,
URLQUERY_OUTPUT, URLQUERY_ACCESS, URLQUERY_USERAGENT, URLQUERY_DEVICE_TYPE.`,
}

func configKeyHelp() string {
	keys := make([]string, 0, len(configKeys))
	for key := range configKeys {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, key := range keys {
		fmt.Fprintf(&b, "  %-12s %s\n", key, configKeys[key])
	}
	return b.String()
}

var configShowCmd = &cobra.Command{
	Use:   "show",
	Short: "Show the settings in effect (the API key is masked)",
	Args:  cobra.NoArgs,
	Run: func(cmd *cobra.Command, args []string) {
		path, _ := configPath()
		fmt.Fprintln(stdout, "Config file:", path)
		keys := make([]string, 0, len(configKeys))
		for key := range configKeys {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			value := viper.GetString(key)
			if key == "apikey" && len(value) > 8 {
				value = value[:4] + strings.Repeat("*", len(value)-8) + value[len(value)-4:]
			}
			fmt.Fprintf(stdout, "  %-12s %s\n", key, value)
		}
	},
}

var configSetCmd = &cobra.Command{
	Use:   "set <key> <value>",
	Short: "Save a setting",
	Example: `  urlquery-cli config set apikey <key>
  urlquery-cli config set access restricted
  urlquery-cli config set output ./downloads`,
	Args: cobra.ExactArgs(2),
	RunE: func(cmd *cobra.Command, args []string) error {
		key, value := args[0], args[1]
		if _, ok := configKeys[key]; !ok {
			return fmt.Errorf("unknown key %q; keys are:\n%s", key, configKeyHelp())
		}
		if allowed, ok := configValues[key]; ok && !slices.Contains(allowed, value) {
			return fmt.Errorf("%s must be one of %s", key, strings.Join(allowed, ", "))
		}
		return updateConfig(func(settings map[string]string) { settings[key] = value }, "Saved "+key)
	},
}

var configUnsetCmd = &cobra.Command{
	Use:   "unset <key>",
	Short: "Remove a saved setting",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return updateConfig(func(settings map[string]string) { delete(settings, args[0]) }, "Removed "+args[0])
	},
}

// updateConfig rewrites the config file with change applied. The file holds
// the API key, so only the owner can read it.
func updateConfig(change func(map[string]string), done string) error {
	path, err := configPath()
	if err != nil {
		return err
	}
	settings := map[string]string{}
	if data, err := os.ReadFile(path); err == nil {
		// Files from urlquery-cli v0.2 also hold its flag defaults, such as
		// meta: []; only the settings this version knows are kept.
		saved := map[string]any{}
		if err := yaml.Unmarshal(data, &saved); err != nil {
			return fmt.Errorf("read %s: %w", path, err)
		}
		for key, value := range saved {
			if text, ok := value.(string); ok && text != "" && configKeys[key] != "" {
				settings[key] = text
			}
		}
	} else if !os.IsNotExist(err) {
		return err
	}
	change(settings)
	data, err := yaml.Marshal(settings)
	if err != nil {
		return err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return err
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return err
	}
	fmt.Fprintln(stdout, done, "in", path)
	return nil
}

func init() {
	configCmd.AddCommand(configShowCmd, configSetCmd, configUnsetCmd)
	rootCmd.AddCommand(configCmd)
}
