package agent

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"strings"
	"time"
)

// PVE is the small slice of the local Proxmox API the agent needs.
type PVE interface {
	Get(ctx context.Context, path string, q url.Values) (json.RawMessage, error)
	// Do sends POST/PUT/DELETE with form values and returns the "data" field.
	Do(ctx context.Context, method, path string, form url.Values) (json.RawMessage, error)
}

type pveClient struct {
	base  string
	auth  string
	httpc *http.Client
}

// NewPVEClient builds a client for the local API with an API token, verifying
// the node certificate against the cluster CA file.
func NewPVEClient(cfg *Config) (PVE, error) {
	secret, err := os.ReadFile(cfg.PVETokenSecretFile)
	if err != nil {
		return nil, fmt.Errorf("read pve token secret: %w", err)
	}
	if cfg.PVETokenID == "" {
		return nil, errors.New("config: pve_token_id is required")
	}
	pool := x509.NewCertPool()
	if pem, err := os.ReadFile(cfg.PVECAFile); err == nil {
		pool.AppendCertsFromPEM(pem)
	} else {
		return nil, fmt.Errorf("read pve ca: %w", err)
	}
	u, err := url.Parse(cfg.PVEURL)
	if err != nil {
		return nil, err
	}
	tr := &http.Transport{
		TLSClientConfig: &tls.Config{MinVersion: tls.VersionTLS12, RootCAs: pool},
		Proxy:           nil, // never send the local API through a proxy
	}
	// pve-ssl.pem carries localhost/127.0.0.1 and the node name as SANs.
	if h := u.Hostname(); h == "127.0.0.1" || h == "::1" {
		tr.TLSClientConfig.ServerName = "localhost"
	}
	return &pveClient{
		base:  strings.TrimRight(cfg.PVEURL, "/") + "/api2/json",
		auth:  "PVEAPIToken=" + cfg.PVETokenID + "=" + strings.TrimSpace(string(secret)),
		httpc: &http.Client{Transport: tr, Timeout: 2 * time.Minute},
	}, nil
}

func (c *pveClient) Get(ctx context.Context, path string, q url.Values) (json.RawMessage, error) {
	u := c.base + path
	if len(q) > 0 {
		u += "?" + q.Encode()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, err
	}
	return c.send(req)
}

func (c *pveClient) Do(ctx context.Context, method, path string, form url.Values) (json.RawMessage, error) {
	var body io.Reader
	u := c.base + path
	if method == http.MethodDelete {
		if len(form) > 0 {
			u += "?" + form.Encode()
		}
	} else {
		body = strings.NewReader(form.Encode())
	}
	req, err := http.NewRequestWithContext(ctx, method, u, body)
	if err != nil {
		return nil, err
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	return c.send(req)
}

// PVEError is a non-2xx answer from the API.
type PVEError struct {
	Status int
	Msg    string
}

func (e *PVEError) Error() string { return fmt.Sprintf("pve api %d: %s", e.Status, e.Msg) }

func (c *pveClient) send(req *http.Request) (json.RawMessage, error) {
	req.Header.Set("Authorization", c.auth)
	resp, err := c.httpc.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	if err != nil {
		return nil, err
	}
	if resp.StatusCode/100 != 2 {
		msg := strings.TrimSpace(resp.Status)
		var env struct {
			Errors map[string]string `json:"errors"`
		}
		if json.Unmarshal(raw, &env) == nil && len(env.Errors) > 0 {
			parts := []string{}
			for k, v := range env.Errors {
				parts = append(parts, k+": "+strings.TrimSpace(v))
			}
			msg += " (" + strings.Join(parts, "; ") + ")"
		}
		return nil, &PVEError{Status: resp.StatusCode, Msg: msg}
	}
	var env struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &env); err != nil {
		return nil, fmt.Errorf("decode pve response: %w", err)
	}
	return env.Data, nil
}

// isNotFound reports a missing VM/config answer from PVE.
func isNotFound(err error) bool {
	var pe *PVEError
	if errors.As(err, &pe) {
		if pe.Status == http.StatusNotFound {
			return true
		}
		m := strings.ToLower(pe.Msg)
		return strings.Contains(m, "does not exist") || strings.Contains(m, "not exist")
	}
	return false
}

// upidOf extracts a task id from a response that may be a UPID string or null.
func upidOf(data json.RawMessage) string {
	var s string
	if json.Unmarshal(data, &s) == nil && strings.HasPrefix(s, "UPID:") {
		return s
	}
	return ""
}

// waitTask polls a task until it stops; a non-OK exit status is an error.
func waitTask(ctx context.Context, pve PVE, node, upid string, timeout time.Duration) error {
	if upid == "" {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	path := "/nodes/" + url.PathEscape(node) + "/tasks/" + url.PathEscape(upid) + "/status"
	delay := 500 * time.Millisecond
	for {
		data, err := pve.Get(ctx, path, nil)
		if err != nil {
			return fmt.Errorf("task status: %w", err)
		}
		var st struct {
			Status     string `json:"status"`
			ExitStatus string `json:"exitstatus"`
		}
		if err := json.Unmarshal(data, &st); err != nil {
			return err
		}
		if st.Status == "stopped" {
			if st.ExitStatus != "OK" && !strings.HasPrefix(st.ExitStatus, "WARNINGS") {
				return fmt.Errorf("task failed: %s", st.ExitStatus)
			}
			return nil
		}
		select {
		case <-ctx.Done():
			return fmt.Errorf("task %s: %w", upid, ctx.Err())
		case <-time.After(delay):
		}
		if delay < 3*time.Second {
			delay += 500 * time.Millisecond
		}
	}
}

func itoa(v int32) string { return strconv.Itoa(int(v)) }
