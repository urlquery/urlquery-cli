// Package api is urlquery-cli's client for the public urlquery v2 API
// (/public/v2). Most calls return the response's data as sent, so the CLI can
// print it unchanged; Decode turns it into a model when a summary needs one.
package api

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"
)

const (
	DefaultBaseURL   = "https://api.urlquery.net"
	DefaultUserAgent = "urlquery-cli/dev (+https://urlquery.net)"

	apiPrefix = "/public/v2"

	// maxJSONBytes bounds JSON responses. Full reports are the largest.
	maxJSONBytes int64 = 64 << 20
)

// Client calls the public v2 API with one API key.
type Client struct {
	baseURL   string
	apiKey    string
	userAgent string
	http      *http.Client
}

// Option configures a Client.
type Option func(*Client)

// BaseURL sets the API address, without the /public/v2 prefix.
func BaseURL(base string) Option {
	return func(c *Client) {
		if base != "" {
			c.baseURL = strings.TrimRight(base, "/")
		}
	}
}

// Version sets the CLI version the User-Agent reports, such as
// "urlquery-cli/0.8.2 (+https://urlquery.net)", so the API can tell releases
// apart. A leading "v", as "go install" builds have, is dropped.
func Version(version string) Option {
	return func(c *Client) {
		if version = strings.TrimPrefix(version, "v"); version != "" {
			c.userAgent = "urlquery-cli/" + version + " (+https://urlquery.net)"
		}
	}
}

// HTTPClient replaces the HTTP client. Tests use it.
func HTTPClient(client *http.Client) Option {
	return func(c *Client) { c.http = client }
}

// New returns a client that sends apiKey as x-apikey.
func New(apiKey string, opts ...Option) *Client {
	c := &Client{
		baseURL:   DefaultBaseURL,
		apiKey:    apiKey,
		userAgent: DefaultUserAgent,
		// Downloads and exports can be large, so only the connection and
		// headers are bounded; callers pass a context for the rest.
		http: &http.Client{Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			ResponseHeaderTimeout: 2 * time.Minute,
		}},
	}
	for _, opt := range opts {
		opt(c)
	}
	return c
}

// APIError is a v2 error response. Code is the stable error code, such as
// NOT_FOUND or RATE_LIMIT_EXCEEDED; it is empty when the response had no v2
// error envelope.
type APIError struct {
	StatusCode int    `json:"http_code"`
	Code       string `json:"error"`
	Message    string `json:"message"`
	// RetryAfter is the Retry-After header of a 429, in seconds.
	RetryAfter string `json:"-"`
}

func (e *APIError) Error() string {
	code := e.Code
	if code == "" {
		code = http.StatusText(e.StatusCode)
	}
	msg := fmt.Sprintf("%d %s", e.StatusCode, code)
	if e.Message != "" {
		msg += ": " + e.Message
	}
	if e.RetryAfter != "" {
		msg += " (retry after " + e.RetryAfter + "s)"
	}
	return msg
}

// ErrInvalidResponse is a response that is not a valid v2 answer.
var ErrInvalidResponse = errors.New("invalid API response")

type envelope struct {
	Success bool            `json:"success"`
	Data    json.RawMessage `json:"data"`
	Error   *APIError       `json:"error"`
}

// Decode decodes data returned by a call into v.
func Decode(data json.RawMessage, v any) error {
	if err := json.Unmarshal(data, v); err != nil {
		return fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	return nil
}

func (c *Client) get(ctx context.Context, path string, query url.Values) (json.RawMessage, error) {
	return c.send(ctx, http.MethodGet, withQuery(path, query), nil)
}

// send makes a JSON call and returns the data of the success envelope.
func (c *Client) send(ctx context.Context, method, path string, body any) (json.RawMessage, error) {
	var reader io.Reader
	if body != nil {
		encoded, err := json.Marshal(body)
		if err != nil {
			return nil, fmt.Errorf("encode request: %w", err)
		}
		reader = bytes.NewReader(encoded)
	}
	resp, err := c.do(ctx, method, path, reader, "application/json")
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, maxJSONBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read response: %w", err)
	}
	if int64(len(data)) > maxJSONBytes {
		return nil, fmt.Errorf("%w: response larger than %d bytes", ErrInvalidResponse, maxJSONBytes)
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return nil, statusError(resp, data)
	}
	var reply envelope
	if err := json.Unmarshal(data, &reply); err != nil {
		return nil, fmt.Errorf("%w: %v", ErrInvalidResponse, err)
	}
	if !reply.Success || reply.Error != nil || len(reply.Data) == 0 {
		return nil, fmt.Errorf("%w: unexpected envelope", ErrInvalidResponse)
	}
	return reply.Data, nil
}

// download copies a binary or streamed response to w and returns its
// Content-Type.
func (c *Client) download(ctx context.Context, path string, query url.Values, w io.Writer) (string, error) {
	resp, err := c.do(ctx, http.MethodGet, withQuery(path, query), nil, "*/*")
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return "", statusError(resp, data)
	}
	if _, err := io.Copy(w, resp.Body); err != nil {
		return "", fmt.Errorf("read response: %w", err)
	}
	return resp.Header.Get("Content-Type"), nil
}

func (c *Client) do(ctx context.Context, method, path string, body io.Reader, accept string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, method, c.baseURL+apiPrefix+path, body)
	if err != nil {
		return nil, fmt.Errorf("create request: %w", err)
	}
	req.Header.Set("x-apikey", c.apiKey)
	req.Header.Set("User-Agent", c.userAgent)
	req.Header.Set("Accept", accept)
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("%s %s: %w", method, apiPrefix+path, err)
	}
	return resp, nil
}

// statusError converts a non-2xx response to an APIError, with the code and
// message of the v2 error envelope when there is one.
func statusError(resp *http.Response, body []byte) error {
	apiErr := &APIError{StatusCode: resp.StatusCode, RetryAfter: resp.Header.Get("Retry-After")}
	var reply envelope
	if json.Unmarshal(body, &reply) == nil && reply.Error != nil {
		apiErr.Code = reply.Error.Code
		apiErr.Message = strings.Join(strings.Fields(reply.Error.Message), " ")
	}
	return apiErr
}

func withQuery(path string, query url.Values) string {
	if len(query) == 0 {
		return path
	}
	return path + "?" + query.Encode()
}

func setString(query url.Values, key, value string) {
	if value != "" {
		query.Set(key, value)
	}
}

func setInt(query url.Values, key string, value int) {
	if value > 0 {
		query.Set(key, fmt.Sprint(value))
	}
}

func escape(segment string) string { return url.PathEscape(segment) }
