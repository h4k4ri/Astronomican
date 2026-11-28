// Package pveread is a read-only Proxmox VE API client.
//
// It is the only Proxmox client the MCP server links. Writes are impossible by
// construction, in two independent ways:
//
//  1. The underlying go-proxmox client is unexported and only Get/GetWithParams
//     are exposed, so no caller can reach Post/Put/Delete.
//  2. The HTTP transport refuses every method other than GET and HEAD before
//     the request leaves the process, so even a future change that called a
//     write method internally would fail closed.
package pveread

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
	"github.com/luthermonson/go-proxmox"
)

// ErrWriteBlocked is returned for any non-read HTTP method.
var ErrWriteBlocked = errors.New("pveread: write request blocked")

// ReadOnlyTransport rejects any request whose method is not GET or HEAD.
type ReadOnlyTransport struct {
	Base http.RoundTripper
}

func (t ReadOnlyTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		return nil, fmt.Errorf("%w: %s %s", ErrWriteBlocked, r.Method, r.URL.Path)
	}
	base := t.Base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(r)
}

// Client exposes read operations only.
type Client struct {
	c *proxmox.Client
}

// New builds a read-only client. TLS is always authenticated: either the
// SHA-256 fingerprint pins PVE's certificate or the chain must be CA-trusted.
func New(apiURL, tokenID, tokenSecret, fingerprint string, timeout time.Duration) (*Client, error) {
	baseURL := strings.TrimSuffix(strings.TrimSpace(apiURL), "/")
	if !strings.HasSuffix(baseURL, "/api2/json") {
		baseURL += "/api2/json"
	}
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("pveread: api url must be https://host[:port], got %q", apiURL)
	}
	if tokenID == "" || tokenSecret == "" {
		return nil, errors.New("pveread: api token id and secret are required")
	}

	httpClient := &http.Client{
		Timeout: timeout,
		Transport: ReadOnlyTransport{Base: &http.Transport{
			TLSClientConfig:     security.PVETLSConfig(u.Hostname(), fingerprint),
			TLSHandshakeTimeout: 10 * time.Second,
			MaxIdleConns:        10,
			IdleConnTimeout:     90 * time.Second,
		}},
		// Never follow redirects: the API does not use them and following one
		// could send the token somewhere else.
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}

	return &Client{c: proxmox.NewClient(baseURL,
		proxmox.WithHTTPClient(httpClient),
		proxmox.WithAPIToken(tokenID, tokenSecret),
	)}, nil
}

func (c *Client) Get(ctx context.Context, path string, v any) error {
	return c.c.Get(ctx, path, v)
}

func (c *Client) GetWithParams(ctx context.Context, path string, params any, v any) error {
	return c.c.GetWithParams(ctx, path, params, v)
}
