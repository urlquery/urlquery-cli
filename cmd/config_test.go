package cmd

import (
	"os"
	"path/filepath"
	"testing"

	"gopkg.in/yaml.v2"
)

// A settings file from urlquery-cli v0.2 holds its flag defaults too; saving
// a setting keeps the known settings, drops the rest, and makes the file
// readable only by its owner.
func TestUpdateConfigUpgradesV02File(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".urlquery-cli.yaml")
	v02 := "access: public\napikey: key\nmeta: []\noutput: \"\"\ntags: \"\"\nuseragent: Firefox/134.0\n"
	if err := os.WriteFile(path, []byte(v02), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := updateConfig(func(s map[string]string) { s["access"] = "restricted" }, "Saved"); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := yaml.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]any{"access": "restricted", "apikey": "key", "useragent": "Firefox/134.0"}
	if len(got) != len(want) || got["access"] != want["access"] || got["apikey"] != want["apikey"] || got["useragent"] != want["useragent"] {
		t.Errorf("got %v, want %v", got, want)
	}
	if info, _ := os.Stat(path); info.Mode().Perm() != 0o600 {
		t.Errorf("mode %v, want 0600", info.Mode().Perm())
	}
}
