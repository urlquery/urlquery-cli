package api

import "encoding/json"

// The models below hold only the fields the CLI's summaries print; commands
// without --summary print the API's JSON unchanged. They follow the v2
// OpenAPI description, https://docs.urlquery.net/openapi/public-v2.yaml.

// Address is a URL or IP address as reports give it.
type Address struct {
	Addr string `json:"addr"`
}

// ReportOverview is the part of a report overview the summaries print.
type ReportOverview struct {
	ID        string  `json:"report_id"`
	Date      string  `json:"date"`
	URL       Address `json:"url"`
	IP        Address `json:"ip"`
	Detection struct {
		IDS      []json.RawMessage `json:"ids"`
		Analyzer []json.RawMessage `json:"analyzer"`
		URLQuery []json.RawMessage `json:"urlquery"`
	} `json:"detection"`
}

// Alerts counts the report's alerts of every kind.
func (r ReportOverview) Alerts() int {
	return len(r.Detection.IDS) + len(r.Detection.Analyzer) + len(r.Detection.URLQuery)
}

// CursorPage is the page of a cursor-paged list.
type CursorPage struct {
	Limit      int    `json:"limit"`
	NextCursor string `json:"next_cursor"`
	HasMore    bool   `json:"has_more"`
}

// ReportList is a page of recent or related reports.
type ReportList struct {
	Items []ReportOverview `json:"items"`
	Page  CursorPage       `json:"page"`
}

// ReportSearchResult is a page of a report search.
type ReportSearchResult struct {
	Query string           `json:"query"`
	Items []ReportOverview `json:"items"`
	Page  struct {
		Limit     int `json:"limit"`
		Offset    int `json:"offset"`
		TotalHits int `json:"total_hits"`
	} `json:"page"`
}

type Submission struct {
	QueueID  string  `json:"queue_id"`
	ReportID string  `json:"report_id"`
	Status   string  `json:"status"`
	URL      Address `json:"url"`
	Access   string  `json:"access"`
}

type ReputationLookup struct {
	Input     string `json:"input"`
	Verdict   string `json:"verdict"`
	AppliedTo string `json:"applied_to"`
}

// HostRef is a host as lists and relations return it.
type HostRef struct {
	Host      string `json:"host"`
	HostType  string `json:"host_type"`
	FirstSeen string `json:"first_seen"`
	LastSeen  string `json:"last_seen"`
	TimesSeen int    `json:"times_seen"`
}

// HostList is a page of hosts from a pivot or a search.
type HostList struct {
	Items []struct {
		Host          HostRef `json:"host"`
		FactTimesSeen int     `json:"fact_times_seen"`
	} `json:"items"`
	Page CursorPage `json:"page"`
}

// RelationList is a page of host relations.
type RelationList struct {
	Items []struct {
		Source       HostRef `json:"source"`
		Target       HostRef `json:"target"`
		RelationType string  `json:"relation_type"`
		TimesSeen    int     `json:"times_seen"`
		LastSeen     string  `json:"last_seen"`
	} `json:"items"`
	Page CursorPage `json:"page"`
}

// HostDetails is a host's profile.
type HostDetails struct {
	Host HostRef `json:"host"`
	IPs  []struct {
		IP          string `json:"ip"`
		ASN         int    `json:"asn"`
		ASName      string `json:"as_name"`
		CountryCode string `json:"country_code"`
		LastSeen    string `json:"last_seen"`
	} `json:"ips"`
	Technologies []struct {
		Technology string `json:"technology"`
		LastSeen   string `json:"last_seen"`
	} `json:"technologies"`
	Certificates []struct {
		SHA256            string `json:"sha256"`
		SubjectCommonName string `json:"subject_common_name"`
		IssuerCommonName  string `json:"issuer_common_name"`
		LastSeen          string `json:"last_seen"`
	} `json:"certificates"`
	Cookies []struct {
		Name     string `json:"name"`
		LastSeen string `json:"last_seen"`
	} `json:"cookies"`
	Headers []struct {
		Name     string `json:"name"`
		LastSeen string `json:"last_seen"`
	} `json:"headers"`
	MIMETypes []struct {
		MIMEType string `json:"mime_type"`
		LastSeen string `json:"last_seen"`
	} `json:"mime_types"`
	RelationCount struct {
		Incoming int `json:"incoming"`
		Outgoing int `json:"outgoing"`
	} `json:"relation_count"`
}

type YARASet struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Visibility  string `json:"visibility"`
	Rules       int    `json:"rules"`
}

type YARARule struct {
	ID              string `json:"id"`
	SetID           string `json:"set_id"`
	Name            string `json:"name"`
	Description     string `json:"description"`
	Content         string `json:"content"`
	RuleCount       int    `json:"rule_count"`
	Enabled         bool   `json:"enabled"`
	Visibility      string `json:"visibility"`
	AlertVisibility string `json:"alert_visibility"`
	CanTeamEdit     bool   `json:"can_team_edit"`
}

type YARAValidation struct {
	Valid       bool `json:"valid"`
	RuleCount   int  `json:"rule_count"`
	Diagnostics []struct {
		Line    int    `json:"line"`
		Message string `json:"message"`
		Level   string `json:"level"`
	} `json:"diagnostics"`
	// Set by a test against a report.
	Scanned int `json:"scanned"`
	Matches []struct {
		Kind   string `json:"kind"`
		URL    string `json:"url"`
		SHA256 string `json:"sha256"`
		// Rules are the rules that matched, each with up to 20 of its
		// strings and their first matches.
		Rules []struct {
			Name    string `json:"name"`
			Strings []struct {
				Name    string `json:"name"`
				Count   int    `json:"count"`
				Matches []struct {
					Offset uint64 `json:"offset"`
					Length int    `json:"length"`
					Data   string `json:"data"`
				} `json:"matches"`
			} `json:"strings"`
		} `json:"rules"`
	} `json:"matches"`
}

type YARAMatchList struct {
	Items []struct {
		ReportID  string `json:"report_id"`
		MatchedAt string `json:"matched_at"`
		URL       string `json:"url"`
		Verdict   string `json:"verdict"`
	} `json:"items"`
	Hidden int        `json:"hidden"`
	Page   CursorPage `json:"page"`
}

// YARARuleStats is a rule's match statistics over the last Days days.
type YARARuleStats struct {
	RuleID       string         `json:"rule_id"`
	Days         int            `json:"days"`
	Enabled      bool           `json:"enabled"`
	Matches      int            `json:"matches"`
	FQDNs        int            `json:"fqdns"`
	Domains      int            `json:"domains"`
	OwnMatches   int            `json:"own_matches"`
	FirstMatchAt string         `json:"first_match_at"`
	LastMatchAt  string         `json:"last_match_at"`
	Severity     map[string]int `json:"severity"`
	Daily        []struct {
		Date    string `json:"date"`
		Matches int    `json:"matches"`
	} `json:"daily"`
	MatchedRules []struct {
		Name    string `json:"name"`
		Matches int    `json:"matches"`
	} `json:"matched_rules"`
}

// Watchlist is a named set of indicators matched against new reports.
type Watchlist struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	Owner        string `json:"owner"`
	Enabled      bool   `json:"enabled"`
	Indicators   int    `json:"indicators"`
	LastReportAt string `json:"last_report_at"`
}

// Indicator is a watched value.
type Indicator struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// SkippedIndicator is a value that was not added, with why.
type SkippedIndicator struct {
	Input  string `json:"input"`
	Code   string `json:"code"`
	Reason string `json:"reason,omitempty"`
}

// IndicatorBatch is what adding indicators did.
type IndicatorBatch struct {
	Added   []Indicator        `json:"added"`
	Skipped []SkippedIndicator `json:"skipped"`
}

// CreatedWatchlist is a new watchlist and what adding its indicators did.
type CreatedWatchlist struct {
	Watchlist Watchlist `json:"watchlist"`
	IndicatorBatch
}

// WatchlistReportList is a page of the reports a watchlist matched.
type WatchlistReportList struct {
	Items []struct {
		ReportID   string `json:"report_id"`
		URL        string `json:"url"`
		ObservedAt string `json:"observed_at"`
		Matches    []struct {
			Kind   string   `json:"kind"`
			Value  string   `json:"value"`
			SeenAs []string `json:"seen_as"`
		} `json:"matches"`
	} `json:"items"`
	Hidden int        `json:"hidden"`
	Page   CursorPage `json:"page"`
}

// WatchlistStats is a watchlist's activity over the last Days days.
type WatchlistStats struct {
	Days         int    `json:"days"`
	Reports      int    `json:"reports"`
	Sites        int    `json:"sites"`
	Matched      int    `json:"matched"`
	LastReportAt string `json:"last_report_at"`
	Daily        []struct {
		Date    string `json:"date"`
		Reports int    `json:"reports"`
	} `json:"daily"`
	TopIndicators []struct {
		Kind    string `json:"kind"`
		Value   string `json:"value"`
		Reports int    `json:"reports"`
	} `json:"top_indicators"`
}

// PageMonitor is a URL rescanned on a schedule and compared with a baseline.
type PageMonitor struct {
	ID           string `json:"id"`
	Name         string `json:"name"`
	URL          string `json:"url"`
	Interval     string `json:"interval"`
	Enabled      bool   `json:"enabled"`
	PausedReason string `json:"paused_reason"`
	LastRunAt    string `json:"last_run_at"`
	LastChangeAt string `json:"last_change_at"`
}

// PageMonitorRun is one scan of a page monitor.
type PageMonitorRun struct {
	ID          string   `json:"id"`
	ReportID    string   `json:"report_id"`
	Status      string   `json:"status"`
	Error       string   `json:"error"`
	SubmittedAt string   `json:"submitted_at"`
	Changes     []string `json:"changes"`
}
