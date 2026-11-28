package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/url"
)

// LookupReputation returns urlquery's verdict for a URL over the last 30 days.
func (c *Client) LookupReputation(ctx context.Context, rawURL string) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, "/reputation/lookup", map[string]string{"url": rawURL})
}

// ExportRequest selects a reputation export. Zero values use the API defaults.
type ExportRequest struct {
	// Timeframe is a number followed by h or d, or all.
	Timeframe string
	// AsOf is an RFC 3339 time.
	AsOf  string
	Types []string
}

// ExportReputation streams the NDJSON reputation export to w. The last line
// is a completion record; an export without one is incomplete.
func (c *Client) ExportReputation(ctx context.Context, request ExportRequest, w io.Writer) error {
	query := url.Values{}
	setString(query, "timeframe", request.Timeframe)
	setString(query, "as_of", request.AsOf)
	for _, t := range request.Types {
		query.Add("type", t)
	}
	_, err := c.download(ctx, "/reputation/export", query, w)
	return err
}
