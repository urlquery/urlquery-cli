package api

import "strconv"

// Comparison kinds of resources and items.
const (
	KindNew     = "new"
	KindChanged = "changed"
	KindRenamed = "renamed"
	KindMissing = "missing"
)

// Comparison is what differs from report A to report B
// (GET /public/v2/reports/{a}/compare/{b}).
type Comparison struct {
	A             ReportRef  `json:"a"`
	B             ReportRef  `json:"b"`
	Page          []Fact     `json:"page"`
	DOM           *Resource  `json:"dom"`
	Resources     []Resource `json:"resources"`
	SameResources int        `json:"same_resources"`
	Hosts         []Item     `json:"hosts"`
	Cookies       []Item     `json:"cookies"`
	Detections    []Item     `json:"detections"`
}

// ReportRef is one of the compared reports.
type ReportRef struct {
	ReportID string `json:"report_id"`
	Date     string `json:"date"`
	URL      string `json:"url"`
	Title    string `json:"title"`
	Verdict  string `json:"verdict"`
}

// Fact is a page fact of both reports; Changed when they differ.
type Fact struct {
	Name    string `json:"name"`
	A       string `json:"a"`
	B       string `json:"b"`
	Changed bool   `json:"changed"`
}

// File is a resource's content in one report.
type File struct {
	SHA256    string `json:"sha256"`
	MIMEType  string `json:"mime_type"`
	SSDeep    string `json:"ssdeep"`
	TLSH      string `json:"tlsh"`
	Size      int    `json:"size"`
	Available bool   `json:"available"`
}

// Similarity is how alike a changed resource's two contents are: ssdeep
// 0-100 (100 identical) or TLSH distance (0 identical).
type Similarity struct {
	Method string `json:"method"`
	Score  int    `json:"score"`
}

func (s *Similarity) String() string {
	if s == nil {
		return ""
	}
	return s.Method + " " + strconv.Itoa(s.Score)
}

// Resource is a resource that differs, by URL without its query.
type Resource struct {
	Kind        string      `json:"kind"`
	Type        string      `json:"type"`
	URL         string      `json:"url"`
	PreviousURL string      `json:"previous_url,omitempty"`
	A           *File       `json:"a"`
	B           *File       `json:"b"`
	Similarity  *Similarity `json:"similarity"`
}

// Item is a host, cookie or detection that is new in B, missing from B, or
// changed.
type Item struct {
	Kind   string `json:"kind"`
	Value  string `json:"value"`
	Detail string `json:"detail"`
}
