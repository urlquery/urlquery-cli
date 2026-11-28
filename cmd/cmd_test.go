package cmd

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

func TestSubmissionRequestMeta(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().AddFlagSet(submitCmd.Flags())
	if err := cmd.Flags().Parse([]string{"--meta", "ticket = SOC-1", "--tags", "a,b", "--sanitize-url"}); err != nil {
		t.Fatal(err)
	}
	request, err := submissionRequest(cmd, "https://example.com")
	if err != nil || request.Meta["ticket"] != "SOC-1" || len(request.Tags) != 2 || request.SanitizeURL == nil || !*request.SanitizeURL {
		t.Fatalf("request %+v %v", request, err)
	}

	bad := &cobra.Command{}
	bad.Flags().AddFlagSet(submitCmd.Flags())
	_ = bad.Flags().Set("meta", "no-equals")
	if _, err := submissionRequest(bad, "https://example.com"); err == nil || !strings.Contains(err.Error(), "key=value") {
		t.Fatalf("bad meta: %v", err)
	}
}

func TestHostSearchFlags(t *testing.T) {
	if hostSearchCmd.Flags().Lookup("min-outgoing-relation-ratio") == nil || hostSearchCmd.Flags().Lookup("first-seen-after") == nil {
		t.Fatal("host search filter flags missing")
	}
	if err := hostSearchCmd.Flags().Set("incoming-relation-type", "redirects_to"); err != nil {
		t.Fatal(err)
	}
	if query := queryFromFlags(hostSearchCmd, hostSearchParams); query.Encode() != "incoming_relation_type=redirects_to" {
		t.Fatalf("query %s", query.Encode())
	}
}

// Table columns are cut by character, never inside one.
func TestShortCutsCharacters(t *testing.T) {
	for _, test := range []struct {
		value string
		max   int
		want  string
	}{
		{"bücher.example/løgin", 8, "bücher.…"},
		{"Вход в систему", 6, "Вход …"},
		{"日本語のタイトル", 4, "日本語…"},
		{"short", 8, "short"},
		{"exactly8", 8, "exactly8"},
	} {
		got := short(test.value, test.max)
		if got != test.want || !utf8.ValidString(got) {
			t.Errorf("short(%q, %d) = %q, want %q", test.value, test.max, got, test.want)
		}
	}
}
