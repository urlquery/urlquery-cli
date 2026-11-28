package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
	"strconv"
)

// Report returns the full report document.
func (c *Client) Report(ctx context.Context, reportID string) (json.RawMessage, error) {
	return c.get(ctx, "/reports/"+escape(reportID), nil)
}

// ReportOverview returns a report's overview.
func (c *Client) ReportOverview(ctx context.Context, reportID string) (json.RawMessage, error) {
	return c.get(ctx, "/reports/"+escape(reportID)+"/overview", nil)
}

// CompareReports returns what differs from report a, the earlier or
// baseline, to report b. It counts as two report lookups.
func (c *Client) CompareReports(ctx context.Context, a, b string) (json.RawMessage, error) {
	return c.get(ctx, "/reports/"+escape(a)+"/compare/"+escape(b), nil)
}

// DeleteReport deletes a report the caller owns.
func (c *Client) DeleteReport(ctx context.Context, reportID string) error {
	_, err := c.send(ctx, http.MethodDelete, "/reports/"+escape(reportID), nil)
	return err
}

// Screenshot writes the report's screenshot to w and returns its type.
func (c *Client) Screenshot(ctx context.Context, reportID string, w io.Writer) (string, error) {
	return c.download(ctx, "/reports/"+escape(reportID)+"/screenshot", nil, w)
}

// Resource writes content the report captured, by hash, to w. It comes from
// the analyzed site and may be malicious.
func (c *Client) Resource(ctx context.Context, reportID, hash string, w io.Writer) error {
	_, err := c.download(ctx, "/reports/"+escape(reportID)+"/resources/"+escape(hash)+"/content", nil, w)
	return err
}

// ListRequest selects a cursor page. Zero values use the API defaults.
type ListRequest struct {
	Limit  int
	Cursor string
}

func (r ListRequest) query() url.Values {
	query := url.Values{}
	setInt(query, "limit", r.Limit)
	setString(query, "cursor", r.Cursor)
	return query
}

// RecentReports lists recent reports: scope is all, user, team or alerted.
func (c *Client) RecentReports(ctx context.Context, scope string, page ListRequest) (json.RawMessage, error) {
	query := page.query()
	setString(query, "scope", scope)
	return c.get(ctx, "/reports/recent", query)
}

// RelatedReports lists reports that share an ip, asn or domain with value.
func (c *Client) RelatedReports(ctx context.Context, scope, value string, page ListRequest) (json.RawMessage, error) {
	query := page.query()
	query.Set("scope", scope)
	query.Set("value", value)
	return c.get(ctx, "/reports/related", query)
}

// SearchReports returns one page of a report search.
func (c *Client) SearchReports(ctx context.Context, q string, limit, offset int) (json.RawMessage, error) {
	query := url.Values{"query": {q}}
	setInt(query, "limit", limit)
	if offset > 0 {
		query.Set("offset", strconv.Itoa(offset))
	}
	return c.get(ctx, "/reports/search", query)
}
