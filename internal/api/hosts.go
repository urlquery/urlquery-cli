package api

import (
	"context"
	"encoding/json"
	"net/url"
)

// HostPivots are the facts ListHosts can pivot on.
var HostPivots = []string{"domain", "ip", "asn", "country", "technology", "certificate", "cookie", "header", "mime"}

// Host returns a host's profile. limit bounds each fact list (0 for the default).
func (c *Client) Host(ctx context.Context, host string, limit int) (json.RawMessage, error) {
	query := url.Values{}
	setInt(query, "limit", limit)
	return c.get(ctx, "/hosts/"+escape(host), query)
}

// ListHosts lists the hosts sharing one fact: query holds exactly one pivot
// (see HostPivots), its filters and paging.
func (c *Client) ListHosts(ctx context.Context, query url.Values) (json.RawMessage, error) {
	return c.get(ctx, "/hosts", query)
}

// SearchHosts searches hosts by time and relation filters.
func (c *Client) SearchHosts(ctx context.Context, query url.Values) (json.RawMessage, error) {
	return c.get(ctx, "/hosts/search", query)
}

// HostRelations lists one host's relations.
func (c *Client) HostRelations(ctx context.Context, host string, query url.Values) (json.RawMessage, error) {
	return c.get(ctx, "/hosts/"+escape(host)+"/relations", query)
}

// Relations lists relations between a source and a target.
func (c *Client) Relations(ctx context.Context, query url.Values) (json.RawMessage, error) {
	return c.get(ctx, "/hosts/relations", query)
}
