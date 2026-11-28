package proxmox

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

// WriteClient performs Proxmox API requests that change state. It is kept
// apart from the read helpers so that read-only consumers (the MCP server)
// never link it, and so every mutation goes through one audited code path
// (the pveactions engine).
type WriteClient struct {
	c *proxmox.Client
}

func NewWriteClient(apiURL, tokenID, tokenSecret, fingerprint string, timeout time.Duration) (*WriteClient, error) {
	baseURL := normalizeAPIURL(apiURL)
	u, err := url.Parse(baseURL)
	if err != nil || u.Scheme != "https" || u.Host == "" {
		return nil, fmt.Errorf("api url must be https://host[:port], got %q", apiURL)
	}
	httpClient := &http.Client{
		Timeout:   timeout,
		Transport: &http.Transport{TLSClientConfig: security.PVETLSConfig(u.Hostname(), fingerprint)},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	return &WriteClient{c: proxmox.NewClient(baseURL,
		proxmox.WithHTTPClient(httpClient),
		proxmox.WithAPIToken(tokenID, tokenSecret),
	)}, nil
}

// Do sends method to path. POST/PUT carry params as a JSON body; GET and
// DELETE carry them in the query string (PVE ignores DELETE bodies).
func (w *WriteClient) Do(ctx context.Context, method, path string, params map[string]any, v any) error {
	var err error
	switch method {
	case http.MethodGet:
		if len(params) > 0 {
			err = w.c.GetWithParams(ctx, path, params, v)
		} else {
			err = w.c.Get(ctx, path, v)
		}
	case http.MethodPost:
		err = w.c.Post(ctx, path, nonNil(params), v)
	case http.MethodPut:
		err = w.c.Put(ctx, path, nonNil(params), v)
	case http.MethodDelete:
		if q := encodeQuery(params); q != "" {
			path += "?" + q
		}
		err = w.c.Delete(ctx, path, v)
	default:
		return fmt.Errorf("unsupported method %s", method)
	}
	return security.ExplainPVETLSError(err)
}

func nonNil(params map[string]any) map[string]any {
	if params == nil {
		return map[string]any{}
	}
	return params
}

func encodeQuery(params map[string]any) string {
	values := url.Values{}
	for k, v := range params {
		switch t := v.(type) {
		case []string:
			for _, s := range t {
				values.Add(k, s)
			}
		default:
			values.Set(k, fmt.Sprint(t))
		}
	}
	return values.Encode()
}

// TaskStatus returns /nodes/{node}/tasks/{upid}/status.
func (w *WriteClient) TaskStatus(ctx context.Context, node, upid string) (map[string]any, error) {
	var out map[string]any
	err := w.c.Get(ctx, "/nodes/"+url.PathEscape(node)+"/tasks/"+url.PathEscape(upid)+"/status", &out)
	return out, err
}

// ErrTaskFailed is returned by WaitTask when the task ends with an exit
// status other than OK.
var ErrTaskFailed = errors.New("proxmox task failed")

// WaitTask polls a task until it stops, the context ends or timeout passes.
func (w *WriteClient) WaitTask(ctx context.Context, node, upid string, poll, timeout time.Duration) (map[string]any, error) {
	if poll <= 0 {
		poll = time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		status, err := w.TaskStatus(ctx, node, upid)
		if err != nil {
			return nil, err
		}
		if s, _ := status["status"].(string); s == "stopped" {
			if exit, _ := status["exitstatus"].(string); exit != "OK" && !strings.HasPrefix(exit, "WARNINGS") {
				return status, fmt.Errorf("%w: %s", ErrTaskFailed, exit)
			}
			return status, nil
		}
		select {
		case <-ctx.Done():
			return status, ctx.Err()
		case <-ticker.C:
		}
	}
}

// NodeFromUPID extracts the node name from "UPID:node:...".
func NodeFromUPID(upid string) string {
	parts := strings.Split(upid, ":")
	if len(parts) > 2 && parts[0] == "UPID" {
		return parts[1]
	}
	return ""
}
