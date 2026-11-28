# urlquery-cli

A command-line client for the urlquery v2 API (`/public/v2`). It covers
everything v2 offers: submissions, reports, reputation, host profiles, YARA
rules and monitoring. It replaces urlquery-cli v0.2, which used the deprecated
v1 API.
The concepts behind them, such as report visibility, search syntax and
detections, are explained at <https://docs.urlquery.net>.

## Install

Download the archive for your system from the
[releases](https://github.com/urlquery/urlquery-cli/releases), check it against
`checksums.txt`, and put `urlquery-cli` on your `PATH`. Or, with Go 1.25 or
later:

```sh
go install github.com/urlquery/urlquery-cli@latest
```

`urlquery-cli --version` prints the installed version. You need an API key from
your [urlquery.net](https://urlquery.net) account.

Shell completion for bash, zsh, fish and PowerShell:

```sh
urlquery-cli completion bash > /etc/bash_completion.d/urlquery-cli
urlquery-cli completion zsh > "${fpath[1]}/_urlquery-cli"
```

## Moving from v0.2

This version replaces urlquery-cli v0.2, which used the deprecated v1 API. The
settings file and its keys (`apikey`, `access`, `useragent`, `output`) are the
same, so your configuration keeps working. Some commands changed:

| v0.2 | Now |
|---|---|
| `report <id> report` | `report get <id>` (or `report overview <id>`) |
| `report <id> screenshot` | `report screenshot <id>` |
| `report <id> resource <hash>` | `report resource <id> <hash>` |
| `report <id> domain_graph` | Removed; domain graphs are no longer made |
| `search <query>` | `report search <query>`, in the [search syntax](https://docs.urlquery.net/docs/concepts/search-syntax) |
| `reputation <url>` | `reputation lookup <url>` |
| `submit`, `submit status` | Unchanged; `--wait` waits for the report |

Output is now the API's JSON data; add `--summary` for a table.

## Configuration

```sh
urlquery-cli config set apikey <your-api-key>
urlquery-cli config set access private      # default submission access
urlquery-cli config set output ./downloads  # where downloads are saved
urlquery-cli config show                    # the API key is masked
urlquery-cli config unset access
```

Settings are saved in `~/.urlquery-cli.yaml`, readable only by you. The
keys are `apikey`, `base_url`, `output`, `access`, `useragent` and
`device_type`. Flags override environment variables, which override the file:
`URLQUERY_APIKEY`, `URLQUERY_BASE_URL`, `URLQUERY_OUTPUT`, `URLQUERY_ACCESS`,
`URLQUERY_USERAGENT` and `URLQUERY_DEVICE_TYPE`. The global flags are
`--apikey`, `--base-url` and `--output`.

## Quick start

Investigate a URL from submission to related infrastructure:

```sh
# Analyze it privately and wait for the report, usually under a minute.
urlquery-cli submit https://example.com/login --access private --wait --summary

# What the page did, and what urlquery and YARA flagged.
urlquery-cli report overview <report_id> --summary
urlquery-cli report screenshot <report_id>

# Earlier reports of the same site, and what changed since one of them.
urlquery-cli report search 'url.fqdn:example.com' --summary
urlquery-cli report compare <earlier_report_id> <report_id> --summary

# The host behind it, and other hosts on its IP address.
urlquery-cli host get example.com --summary
urlquery-cli host list --ip <ip> --summary

# Keep watching: record every new report that contacts the domain or its subdomains.
urlquery-cli monitoring watchlist create "Case 1234" example.com
```

## Output

Every command prints the API's JSON data, so it can be piped to `jq`. Where a
short table fits, `--summary` prints one instead:

- `submit` and `submit status`
- `report overview`, `compare`, `recent`, `related` and `search`
- `reputation lookup`
- `host get`, `list`, `search` and `relations`
- `yara set list|get|create|update`, `yara rule list|get|create|update|stats|matches`, `yara validate` and `yara test`
- `monitoring watchlist list|get|create|add|indicators|reports|stats|update` and `monitoring page list|get|create|update|runs|baseline`

The full report, downloads, the reputation export and deletions have no
summary. Cursor-paged lists print the next page's `--cursor` at the end of the
summary.

Errors go to standard error with the API's error code, for example
`Error: 404 NOT_FOUND: the requested resource was not found`, and the exit
status is 1. A `429` includes how long to wait.

Report and monitor IDs are UUIDs; YARA rule set and rule IDs look like
`01JZX3FRVZETBJ8SKCDKXBJSRR`. A submission has a queue ID, for `submit status`,
and the report ID its report will have.

## Scripting

- **Exit status** is 0 on success and 1 on any error, including a batch in
  which some URL failed.
- **JSON** on standard output is the API's `data`, unchanged; progress and
  prompts go to standard error. For example, the IDs of the newest alerted
  reports:

  ```sh
  urlquery-cli report recent --scope alerted --limit 50 | jq -r '.items[].report_id'
  ```

- **Deletes ask for confirmation** and fail when no one answers, so pass
  `--yes` in scripts.
- **`submit --wait`** exits 0 when the analysis ends, whether it is `done` or
  `failed`: check `.status`. It exits 1 if `--wait-timeout` passes first.
- **Batch submit** prints one JSON line per URL (NDJSON), see below.

## Commands

### Submissions

```sh
urlquery-cli submit https://example.com
urlquery-cli submit https://example.com --access private --tags phishing,kit --meta ticket=SOC-123
urlquery-cli submit https://example.com --wait --summary   # wait until done or failed
urlquery-cli submit status <queue_id> [--wait]
```

Other submission flags: `--useragent`, `--device-type` (desktop, mobile,
tablet), `--run-time` and `--sanitize-url`. Metadata is visible only to you and
your team. A submission is never retried.

#### Batch submit

```sh
urlquery-cli submit --file urls.txt --tags campaign_42 --summary
cat urls.txt | urlquery-cli submit - --parallel 4 > submissions.ndjson
```

- One URL per line; blank lines, `#` comments and repeats are skipped. The
  other submission flags apply to every URL.
- Each URL prints as one JSON line, `{"input": ..., "submission": {...}}` or
  `{"input": ..., "error": {"http_code", "error", "message"}}`, in the order
  they finish; `--summary` prints a table instead. Progress goes to standard
  error.
- `--parallel` (1-8, default 1) submits several at once.
- When the submit quota is reached (`429`, or `503 RATE_LIMIT_UNAVAILABLE`),
  the batch waits for `Retry-After` and submits that URL again. The gateway
  answers these before anything is queued, so no URL is queued twice. If the
  quota frees up only after `--max-quota-wait` (default 5m), the batch stops
  and the remaining URLs are reported as not submitted.
- Any other failure is reported and never retried, since the URL may have been
  queued.
- `--wait` follows each URL until its analysis ends.
- The command exits with status 1 if any URL failed.

### Reports

```sh
urlquery-cli report get <report_id>                  # full report
urlquery-cli report overview <report_id> --summary
urlquery-cli report compare <report_a> <report_b> --summary  # what changed from A to B
urlquery-cli report diff <report_a> <sha256_a> <report_b> <sha256_b> --beautify  # lines of a changed resource
urlquery-cli report screenshot <report_id>           # saves <report_id>.png
urlquery-cli report resource <report_id> <sha256>    # saves <sha256>.bin
urlquery-cli report delete <report_id>               # your own reports; asks first
urlquery-cli report recent --scope alerted --summary # all, user, team or alerted
urlquery-cli report related domain example.com       # ip, asn or domain
urlquery-cli report search 'url.domain:example.com' --limit 50 --offset 50
```

Search uses urlquery's [search syntax](https://docs.urlquery.net/docs/concepts/search-syntax),
with field names from the report, for example:

```sh
urlquery-cli report search 'tags:phishing AND url.tld:xyz' --summary
urlquery-cli report search 'final.title:"Sign in" AND date:[2026-11-01 TO 2026-11-28]'
urlquery-cli report search 'http.response.data.sha256:<sha256>' --summary   # a response body
urlquery-cli report search 'javascript.script.sha256:<sha256>' --summary   # a script
urlquery-cli report search 'submit.tags:case_1234' --summary
```

Search covers the last year. A page can hold fewer reports than `--limit`, and
fewer than `page.total_hits` suggests, when a matching report was removed or
changed access since it was indexed; keep paging with `--offset`.

Downloads go to the output directory, or to `--file` (`-` for standard
output). Resources come from analyzed sites and may be malicious, so they are
saved without a usable extension.

### Reputation

```sh
urlquery-cli reputation lookup https://example.com/login --summary
urlquery-cli reputation export --timeframe 7d --type url --file indicators.ndjson
```

The export needs the `reputation_export` capability. An export without its
final completion record is incomplete.

### Hosts

```sh
urlquery-cli host get example.com
urlquery-cli host list --cookie _ga --secure true --summary   # exactly one pivot
urlquery-cli host search --first-seen-after 2026-11-01T00:00:00Z --summary
urlquery-cli host relations example.com --direction outgoing
urlquery-cli host relations --source example.com --type redirects_to
```

`host list` pivots are `--domain`, `--ip`, `--asn`, `--country`,
`--technology`, `--certificate`, `--cookie`, `--header` and `--mime`. Every
documented filter of `GET /public/v2/hosts/search` is a flag (see
`urlquery-cli host search --help`).

`host get` takes a host name, or an IP address that pages were loaded from
directly. For the hosts on an IP, use `host list --ip`.

### YARA

```sh
urlquery-cli yara set list --summary
urlquery-cli yara set create "Phishing kits" --visibility team
urlquery-cli yara rule create <set_id> "Kit loader" kit.yar
urlquery-cli yara rule update <rule_id> --file kit.yar
urlquery-cli yara rule update <rule_id> --enabled=false
urlquery-cli yara rule get <rule_id> --source
urlquery-cli yara rule stats <rule_id> --days 30 --summary  # totals, severities, top rules, per day
urlquery-cli yara rule matches <rule_id> --days 7 --summary
urlquery-cli yara validate kit.yar --summary
urlquery-cli yara test kit.yar <report_id> --summary
```

`update` keeps every field you do not give. New rules are always enabled; switch
one off with `rule update --enabled=false`. Sources can be read from standard
input with `-`. `yara test` lists each match's kind (`dom`, `script` or
`response`), the rules that matched, and the resource's SHA-256 and URL.

### Monitoring

Watchlists record every new report that observes one of their indicators; page
monitors rescan a URL on a schedule and compare it with a baseline report.

```sh
urlquery-cli monitoring watchlist create "Kit X" evil.example 203.0.113.7 '*/gate.php'
urlquery-cli monitoring watchlist add <watchlist_id> --file iocs.txt --summary
feed-export | urlquery-cli monitoring watchlist add <watchlist_id> --file - --summary
urlquery-cli monitoring watchlist indicators <watchlist_id> --summary
urlquery-cli monitoring watchlist remove <watchlist_id> domain evil.example
urlquery-cli monitoring watchlist reports <watchlist_id> --limit 50 --summary
urlquery-cli monitoring watchlist stats <watchlist_id> --days 7 --summary
urlquery-cli monitoring watchlist update <watchlist_id> --enabled=false
urlquery-cli monitoring page create <report_id> --interval daily --ignore 'https://www.google-analytics.com/*'
urlquery-cli monitoring page runs <monitor_id> --summary
urlquery-cli monitoring page baseline <monitor_id> <report_id>
urlquery-cli monitoring page update <monitor_id> --enabled=false
```

Indicators are given as arguments or in a file of whitespace-separated values
(`--file`, `-` for standard input) and sent 500 at a time; the output lists
the values that were added and those skipped, with why. Indicators are
SHA256 hashes, IPs, domains, FQDNs, URLs, or URL patterns with `*`, and may be
defanged. Page monitor `update` keeps every flag you do not give; a list flag
replaces the list, and an empty one (`--ignore ''`) clears it. `--ignore` takes
URLs that name a host, with `*` for any text, such as
`https://www.google-analytics.com/*`; `--only` takes exact URLs. `delete` asks
for confirmation unless `--yes` is given.

Every scan of a page monitor is a submission on your account: its first scan
runs within a minute of `page create`, so choose the URL and `--interval` with
that in mind. A watchlist matches only reports analyzed after its indicators
were added; search the past with `report search`.

## Issues and contributing

Report bugs and ask for features in the
[issues](https://github.com/urlquery/urlquery-cli/issues). Pull requests are
welcome; this repository is published from urlquery's main repository, so an
accepted change is applied there and arrives here with the next release. For
other questions, write to [contact@urlquery.net](mailto:contact@urlquery.net).

## Development

```sh
go test ./...
go build
```

`internal/api` is the CLI's client for the v2 API; its models hold only the
fields the summaries print, so the JSON output is always the API's data
unchanged. `internal/diff` and `internal/jsbeautifier` make `report diff` match
the diffs on urlquery.net. The `testdata` fixtures come from urlquery's own
report types and code, and are updated with them.

Releases are built by GoReleaser when a `v*` tag is pushed.

## License

MIT © [urlquery.net](https://urlquery.net), see [LICENSE](LICENSE). `internal/jsbeautifier` is a modified copy of
[jsbeautifier-go](https://github.com/ditashi/jsbeautifier-go), also MIT.
