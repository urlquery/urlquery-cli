package api

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
)

const yaraPrefix = "/detection/yara"

// YARASetRequest creates or replaces a rule set.
type YARASetRequest struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Visibility  string `json:"visibility,omitempty"`
}

// YARARuleRequest creates or replaces a rule. On replace, a nil Enabled keeps
// the rule's state.
type YARARuleRequest struct {
	Name            string `json:"name"`
	Description     string `json:"description,omitempty"`
	Content         string `json:"content"`
	Visibility      string `json:"visibility,omitempty"`
	AlertVisibility string `json:"alert_visibility,omitempty"`
	CanTeamEdit     *bool  `json:"can_team_edit,omitempty"`
	Enabled         *bool  `json:"enabled,omitempty"`
}

func (c *Client) YARASets(ctx context.Context) (json.RawMessage, error) {
	return c.get(ctx, yaraPrefix+"/sets", nil)
}

func (c *Client) YARASet(ctx context.Context, setID string) (json.RawMessage, error) {
	return c.get(ctx, yaraPrefix+"/sets/"+escape(setID), nil)
}

func (c *Client) CreateYARASet(ctx context.Context, request YARASetRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, yaraPrefix+"/sets", request)
}

func (c *Client) UpdateYARASet(ctx context.Context, setID string, request YARASetRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPut, yaraPrefix+"/sets/"+escape(setID), request)
}

func (c *Client) DeleteYARASet(ctx context.Context, setID string) error {
	_, err := c.send(ctx, http.MethodDelete, yaraPrefix+"/sets/"+escape(setID), nil)
	return err
}

func (c *Client) YARARules(ctx context.Context, setID string) (json.RawMessage, error) {
	return c.get(ctx, yaraPrefix+"/sets/"+escape(setID)+"/rules", nil)
}

func (c *Client) YARARule(ctx context.Context, ruleID string) (json.RawMessage, error) {
	return c.get(ctx, yaraPrefix+"/rules/"+escape(ruleID), nil)
}

func (c *Client) CreateYARARule(ctx context.Context, setID string, request YARARuleRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, yaraPrefix+"/sets/"+escape(setID)+"/rules", request)
}

func (c *Client) UpdateYARARule(ctx context.Context, ruleID string, request YARARuleRequest) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPut, yaraPrefix+"/rules/"+escape(ruleID), request)
}

func (c *Client) DeleteYARARule(ctx context.Context, ruleID string) error {
	_, err := c.send(ctx, http.MethodDelete, yaraPrefix+"/rules/"+escape(ruleID), nil)
	return err
}

// YARARuleStats returns a rule's match statistics over the last days.
func (c *Client) YARARuleStats(ctx context.Context, ruleID string, days int) (json.RawMessage, error) {
	query := url.Values{}
	setInt(query, "days", days)
	return c.get(ctx, yaraPrefix+"/rules/"+escape(ruleID)+"/stats", query)
}

// YARARuleMatches lists the reports a rule matched over the last days.
func (c *Client) YARARuleMatches(ctx context.Context, ruleID string, days int, page ListRequest) (json.RawMessage, error) {
	query := page.query()
	setInt(query, "days", days)
	return c.get(ctx, yaraPrefix+"/rules/"+escape(ruleID)+"/matches", query)
}

// ValidateYARA compiles a rule source without saving it.
func (c *Client) ValidateYARA(ctx context.Context, content string) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, yaraPrefix+"/validate", map[string]string{"content": content})
}

// TestYARA runs a rule source against a report the caller can read.
func (c *Client) TestYARA(ctx context.Context, content, reportID string) (json.RawMessage, error) {
	return c.send(ctx, http.MethodPost, yaraPrefix+"/test", map[string]string{"content": content, "report_id": reportID})
}
