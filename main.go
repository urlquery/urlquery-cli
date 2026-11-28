// Command urlquery-cli is a command-line client for the urlquery v2 API.
package main

import (
	"runtime/debug"

	"github.com/urlquery/urlquery-cli/cmd"
)

// version is set by release builds (-ldflags "-X main.version=...").
var version = ""

func main() {
	cmd.Execute(buildVersion())
}

// buildVersion is the release version, else the module version that
// "go install ...@version" records, else "dev".
func buildVersion() string {
	if version != "" {
		return version
	}
	if info, ok := debug.ReadBuildInfo(); ok && info.Main.Version != "" && info.Main.Version != "(devel)" {
		return info.Main.Version
	}
	return "dev"
}
