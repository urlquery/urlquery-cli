package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

const monitoringPrefix = "/monitoring"

// MaxIndicators is the most indicators one request adds.
const MaxIndicators = 500

// WatchlistRequest creates a watchlist, or renames, pauses or resumes one.
// Indicators is sent only on create.
type WatchlistRequest struct {
	Name       *string  `json:"name,omitempty"`
	Indicators []string `json:"indicators,omitempty"`
	Enabled    *bool    `json:"enabled,omitempty"`
}

// PageMonitorRequest creates a page monitor from a report, or changes one.
// Nil fields are left out or sent as null: on create they take the API's
// defaults, on change they keep the monitor's values. An empty list is sent
// as [], which clears it.
type PageMonitorRequest struct {
	ReportID string            `json:"report_id,omitempty"`
	Name     *string           `json:"name,omitempty"`
	Interval *string           `json:"interval,omitempty"`
	Access   *string           `json:"access,omitempty"`
	Checks   []string          `json:"checks"`
	New      []string          `json:"new"`
	Changed  map[string]string `json:"changed"`
	Scope    *string           `json:"scope,omitempty"`
	Only     []string          `json:"only"`
	Ignore   []string          `json:"ignore"`
	Enabled  *bool             `json:"enabled,omitempty"`
}

func watchlistPath(id string) string   { return monitoringPrefix + "/watchlists/" + escape(id) }
func pageMonitorPath(id string) string { return monitoringPrefix + "/pages/" + escape(id) }

func (c *Client) Watchlists(ctx context.Context) (json.RawMessage, error) {
	return c.get(ctx, monitoringPrefix+"/watchlists", nil)
}

func (c *Client) Watchlist(ctx context.Context, id string) (json.RawMessage, error) {
	return c.get(ctx, watchlistPath(id), nil)
}

// CreateWatchlist creates a watchlist with at most MaxIndicators indicators.
func (c *Client) CreateWatchlist(ctx context.Context, request WatchlistRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, monitoringPrefix+"/watchlists", request)
}

func (c *Client) UpdateWatchlist(ctx context.Context, id string, request WatchlistRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPatch, watchlistPath(id), request)
}

func (c *Client) DeleteWatchlist(ctx context.Context, id string) error {
	_, err := c.send(ctx, http.MethodDelete, watchlistPath(id), nil)
	return err
}

func (c *Client) WatchlistIndicators(ctx context.Context, id string) (json.RawMessage, error) {
	return c.get(ctx, watchlistPath(id)+"/indicators", nil)
}

// AddWatchlistIndicators adds at most MaxIndicators indicators.
func (c *Client) AddWatchlistIndicators(ctx context.Context, id string, indicators []string) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, watchlistPath(id)+"/indicators", map[string][]string{"indicators": indicators})
}

// RemoveWatchlistIndicator removes an indicator given by its kind and value
// as WatchlistIndicators lists them.
func (c *Client) RemoveWatchlistIndicator(ctx context.Context, id, kind, value string) error {
	query := url.Values{"kind": {kind}, "value": {value}}
	_, err := c.send(ctx, http.MethodDelete, withQuery(watchlistPath(id)+"/indicators", query), nil)
	return err
}

func (c *Client) WatchlistReports(ctx context.Context, id string, page ListRequest) (json.RawMessage, error) {
	return c.get(ctx, watchlistPath(id)+"/reports", page.query())
}

// WatchlistStats returns a watchlist's activity over 7, 30 or 90 days; zero
// uses the API default.
func (c *Client) WatchlistStats(ctx context.Context, id string, days int) (json.RawMessage, error) {
	query := url.Values{}
	setInt(query, "days", days)
	return c.get(ctx, watchlistPath(id)+"/stats", query)
}

func (c *Client) PageMonitors(ctx context.Context) (json.RawMessage, error) {
	return c.get(ctx, monitoringPrefix+"/pages", nil)
}

func (c *Client) PageMonitor(ctx context.Context, id string) (json.RawMessage, error) {
	return c.get(ctx, pageMonitorPath(id), nil)
}

func (c *Client) CreatePageMonitor(ctx context.Context, request PageMonitorRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, monitoringPrefix+"/pages", request)
}

func (c *Client) UpdatePageMonitor(ctx context.Context, id string, request PageMonitorRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPatch, pageMonitorPath(id), request)
}

func (c *Client) DeletePageMonitor(ctx context.Context, id string) error {
	_, err := c.send(ctx, http.MethodDelete, pageMonitorPath(id), nil)
	return err
}

// PageMonitorRuns returns a monitor's latest runs; zero limit uses the API
// default.
func (c *Client) PageMonitorRuns(ctx context.Context, id string, limit int) (json.RawMessage, error) {
	query := url.Values{}
	setInt(query, "limit", limit)
	return c.get(ctx, pageMonitorPath(id)+"/runs", query)
}

func (c *Client) SetPageMonitorBaseline(ctx context.Context, id, reportID string) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, pageMonitorPath(id)+"/baseline", map[string]string{"report_id": reportID})
}
