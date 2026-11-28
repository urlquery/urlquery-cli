package cmd

import (
	"os"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/spf13/pflag"
)

// docsReference is the docs.urlquery.net command reference, in urlquery's
// main repository; the published repository has no copy, so the test skips.
const docsReference = "../../../service/docs/content/cli/commands.md"

// The command reference names every command and every flag.
func TestDocsCoverEveryCommand(t *testing.T) {
	data, err := os.ReadFile(docsReference)
	if os.IsNotExist(err) {
		t.Skip("the docs are not in this repository")
	}
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	var walk func(*cobra.Command)
	walk = func(c *cobra.Command) {
		for _, sub := range c.Commands() {
			if sub.Hidden || sub.Name() == "help" {
				continue
			}
			path := strings.TrimPrefix(sub.CommandPath(), rootCmd.Name()+" ")
			if !strings.Contains(doc, path) {
				t.Errorf("%s does not name %q", docsReference, path)
			}
			sub.LocalFlags().VisitAll(func(f *pflag.Flag) {
				if f.Name != "help" && !strings.Contains(doc, "`--"+f.Name+"`") {
					t.Errorf("%s does not name --%s of %q", docsReference, f.Name, path)
				}
			})
			if sub.Name() != "completion" {
				walk(sub)
			}
		}
	}
	walk(rootCmd)
}
