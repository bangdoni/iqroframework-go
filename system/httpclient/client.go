// Package httpclient is a thin JSON-friendly wrapper around net/http.
package httpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	stdhttp "net/http"
	"time"
)

// Client performs outbound HTTP requests.
type Client struct {
	HTTP    *stdhttp.Client
	BaseURL string
	Headers stdhttp.Header
}

// New creates a client with a sensible timeout.
func New(timeout ...time.Duration) *Client {
	duration := 15 * time.Second
	if len(timeout) > 0 && timeout[0] > 0 {
		duration = timeout[0]
	}
	return &Client{HTTP: &stdhttp.Client{Timeout: duration}, Headers: stdhttp.Header{}}
}

// Response is a buffered outbound response.
type Response struct {
	Status  int
	Headers stdhttp.Header
	Body    []byte
}

// JSON decodes the response body.
func (r *Response) JSON(destination any) error {
	return json.Unmarshal(r.Body, destination)
}

// String returns the body as text.
func (r *Response) String() string { return string(r.Body) }

// Request sends a request.
func (c *Client) Request(ctx context.Context, method, target string, body []byte, headers ...stdhttp.Header) (*Response, error) {
	if c.BaseURL != "" && len(target) > 0 && target[0] == '/' {
		target = c.BaseURL + target
	}
	request, err := stdhttp.NewRequestWithContext(ctx, method, target, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	for key, values := range c.Headers {
		for _, value := range values {
			request.Header.Add(key, value)
		}
	}
	if len(headers) > 0 {
		for key, values := range headers[0] {
			for _, value := range values {
				request.Header.Set(key, value)
			}
		}
	}
	response, err := c.HTTP.Do(request)
	if err != nil {
		return nil, err
	}
	defer response.Body.Close()
	data, err := io.ReadAll(response.Body)
	if err != nil {
		return nil, err
	}
	return &Response{Status: response.StatusCode, Headers: response.Header, Body: data}, nil
}

// Get performs a GET request.
func (c *Client) Get(ctx context.Context, target string, headers ...stdhttp.Header) (*Response, error) {
	return c.Request(ctx, stdhttp.MethodGet, target, nil, headers...)
}

// PostJSON sends a JSON payload.
func (c *Client) PostJSON(ctx context.Context, target string, payload any, headers ...stdhttp.Header) (*Response, error) {
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	header := stdhttp.Header{}
	if len(headers) > 0 {
		header = headers[0]
	}
	header.Set("Content-Type", "application/json")
	return c.Request(ctx, stdhttp.MethodPost, target, data, header)
}

// PostForm sends an URL-encoded form.
func (c *Client) PostForm(ctx context.Context, target string, values map[string]string, headers ...stdhttp.Header) (*Response, error) {
	form := ""
	for key, value := range values {
		if form != "" {
			form += "&"
		}
		form += fmt.Sprintf("%s=%s", urlEncode(key), urlEncode(value))
	}
	header := stdhttp.Header{}
	if len(headers) > 0 {
		header = headers[0]
	}
	header.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.Request(ctx, stdhttp.MethodPost, target, []byte(form), header)
}

// SetHeader sets a default header.
func (c *Client) SetHeader(key, value string) *Client {
	c.Headers.Set(key, value)
	return c
}

func urlEncode(value string) string {
	// net/url is imported in a helper to keep this file's imports focused.
	return queryEscape(value)
}
