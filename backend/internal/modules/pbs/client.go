package pbs

import (
	"bytes"
	"context"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/pveread"
	"github.com/h4k4ri/astronomican/backend/internal/shared/security"
)

// DefaultPort is the port the PBS API listens on.
const DefaultPort = "8007"

// TokenIDPattern is a PBS API token id: user@realm!tokenname.
var TokenIDPattern = regexp.MustCompile(`^[^\s:@/!]{1,64}@[A-Za-z0-9_][A-Za-z0-9._-]{0,31}![A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`)

// Credentials identify a PBS server and the API token used against it.
type Credentials struct {
	APIURL      string
	TokenID     string
	TokenSecret string
	Fingerprint string
}

// APIError is a non-2xx answer from PBS.
type APIError struct {
	Status  int
	Message string
}

func (e *APIError) Error() string {
	if e.Message == "" {
		return fmt.Sprintf("PBS respondeu HTTP %d", e.Status)
	}
	return fmt.Sprintf("PBS respondeu HTTP %d: %s", e.Status, e.Message)
}

// NormalizeURL returns https://host:port/api2/json for a PBS address. The
// port defaults to 8007, the PBS API port.
func NormalizeURL(apiURL string) (*url.URL, error) {
	raw := strings.TrimSuffix(strings.TrimSpace(apiURL), "/")
	raw = strings.TrimSuffix(raw, "/api2/json")
	u, err := url.Parse(raw)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" {
		return nil, fmt.Errorf("a URL do PBS deve ser https://host[:porta], recebido %q", apiURL)
	}
	if u.Port() == "" {
		u.Host = net.JoinHostPort(u.Hostname(), DefaultPort)
	}
	u.Path = strings.TrimSuffix(u.Path, "/") + "/api2/json"
	u.RawPath = ""
	return u, nil
}

// apiClient is the shared HTTP plumbing of ReadClient and WriteClient.
type apiClient struct {
	base *url.URL
	auth string
	http *http.Client
}

func newAPIClient(c Credentials, timeout time.Duration, readOnly bool) (*apiClient, error) {
	base, err := NormalizeURL(c.APIURL)
	if err != nil {
		return nil, err
	}
	if !TokenIDPattern.MatchString(c.TokenID) {
		return nil, errors.New("token id deve ter o formato usuario@realm!token")
	}
	if c.TokenSecret == "" || strings.ContainsAny(c.TokenSecret, "\r\n\x00 ") {
		return nil, errors.New("segredo do token inválido")
	}
	if timeout <= 0 {
		timeout = 30 * time.Second
	}
	var transport http.RoundTripper = &http.Transport{
		// TLS is always authenticated: the SHA-256 fingerprint pins the PBS
		// certificate (self-signed by default), otherwise the chain must be
		// CA-trusted.
		TLSClientConfig:     security.PVETLSConfig(base.Hostname(), c.Fingerprint),
		TLSHandshakeTimeout: 10 * time.Second,
		MaxIdleConns:        10,
		IdleConnTimeout:     90 * time.Second,
	}
	if readOnly {
		transport = pveread.ReadOnlyTransport{Base: transport}
	}
	return &apiClient{
		base: base,
		auth: "PBSAPIToken=" + c.TokenID + ":" + c.TokenSecret,
		http: &http.Client{
			Timeout:   timeout,
			Transport: transport,
			// Never follow redirects: the API does not use them and following
			// one could send the token elsewhere.
			CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
		},
	}, nil
}

// do sends one request. path must already be URL-escaped per segment.
func (c *apiClient) do(ctx context.Context, method, path string, query url.Values, body any, v any) error {
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	target := c.base.String() + path
	if len(query) > 0 {
		target += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		buf, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reader = bytes.NewReader(buf)
	}
	req, err := http.NewRequestWithContext(ctx, method, target, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", c.auth)
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return explainTLSError(err)
	}
	defer resp.Body.Close()
	raw, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return err
	}
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return &APIError{Status: resp.StatusCode, Message: errorMessage(resp.Status, raw)}
	}
	if v == nil || len(bytes.TrimSpace(raw)) == 0 {
		return nil
	}
	var envelope struct {
		Data json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(raw, &envelope); err != nil {
		return fmt.Errorf("resposta inválida do PBS: %w", err)
	}
	if len(envelope.Data) == 0 {
		return nil
	}
	return json.Unmarshal(envelope.Data, v)
}

// explainTLSError rewrites certificate verification failures into an
// actionable message for PBS; other errors are returned unchanged.
func explainTLSError(err error) error {
	var unknownAuthority x509.UnknownAuthorityError
	var hostname x509.HostnameError
	var invalidCert x509.CertificateInvalidError
	if errors.Is(err, security.ErrPVECertificateMismatch) || errors.As(err, &unknownAuthority) ||
		errors.As(err, &hostname) || errors.As(err, &invalidCert) ||
		strings.Contains(err.Error(), "certificate signed by unknown authority") {
		return fmt.Errorf("certificado TLS do PBS não confiável: informe o fingerprint SHA-256 da conexão "+
			"(no servidor: proxmox-backup-manager cert info) ou use um certificado emitido por uma CA confiável: %w", err)
	}
	return err
}

func errorMessage(status string, raw []byte) string {
	var e struct {
		Message string            `json:"message"`
		Errors  map[string]string `json:"errors"`
	}
	if json.Unmarshal(raw, &e) == nil && (e.Message != "" || len(e.Errors) > 0) {
		msg := e.Message
		for k, v := range e.Errors {
			msg += fmt.Sprintf(" %s: %s;", k, v)
		}
		return strings.TrimSpace(msg)
	}
	msg := strings.TrimSpace(string(raw))
	if len(msg) > 500 {
		msg = msg[:500]
	}
	if msg == "" {
		return status
	}
	return msg
}

// ReadClient performs GET requests only. Its transport refuses every other
// method before the request leaves the process.
type ReadClient struct{ c *apiClient }

func NewReadClient(c Credentials, timeout time.Duration) (*ReadClient, error) {
	api, err := newAPIClient(c, timeout, true)
	if err != nil {
		return nil, err
	}
	return &ReadClient{c: api}, nil
}

func (r *ReadClient) Get(ctx context.Context, path string, v any) error {
	return r.c.do(ctx, http.MethodGet, path, nil, nil, v)
}

func (r *ReadClient) GetWithParams(ctx context.Context, path string, params map[string]string, v any) error {
	q := url.Values{}
	for k, val := range params {
		q.Set(k, val)
	}
	return r.c.do(ctx, http.MethodGet, path, q, nil, v)
}

// Version returns /version (version, release, repoid).
func (r *ReadClient) Version(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	if err := r.Get(ctx, "/version", &out); err != nil {
		return nil, err
	}
	return out, nil
}

// WriteClient performs PBS requests that change state. Only the pbsactions
// engine uses it, so every mutation is authorized and audited in one place.
type WriteClient struct{ c *apiClient }

func NewWriteClient(c Credentials, timeout time.Duration) (*WriteClient, error) {
	api, err := newAPIClient(c, timeout, false)
	if err != nil {
		return nil, err
	}
	return &WriteClient{c: api}, nil
}

// Do sends method to path. POST/PUT carry params as a JSON body; GET and
// DELETE carry them in the query string.
func (w *WriteClient) Do(ctx context.Context, method, path string, params map[string]any, v any) error {
	switch method {
	case http.MethodPost, http.MethodPut:
		if params == nil {
			params = map[string]any{}
		}
		return w.c.do(ctx, method, path, nil, params, v)
	case http.MethodGet, http.MethodDelete:
		return w.c.do(ctx, method, path, encodeQuery(params), nil, v)
	}
	return fmt.Errorf("método não suportado %s", method)
}

func encodeQuery(params map[string]any) url.Values {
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
	return values
}

// Getter is anything that can GET a PBS path (ReadClient, WriteClient).
type Getter interface {
	Get(ctx context.Context, path string, v any) error
}

// Get reads a path; WriteClient needs it to follow tasks it started.
func (w *WriteClient) Get(ctx context.Context, path string, v any) error {
	return w.c.do(ctx, http.MethodGet, path, nil, nil, v)
}

// TaskStatus returns /nodes/{node}/tasks/{upid}/status.
func TaskStatus(ctx context.Context, g Getter, node, upid string) (map[string]any, error) {
	var out map[string]any
	err := g.Get(ctx, "/nodes/"+url.PathEscape(node)+"/tasks/"+url.PathEscape(upid)+"/status", &out)
	return out, err
}

func (w *WriteClient) TaskStatus(ctx context.Context, node, upid string) (map[string]any, error) {
	return TaskStatus(ctx, w, node, upid)
}

// ErrTaskFailed is returned by WaitTask when the task ends with an exit
// status other than OK or WARNINGS.
var ErrTaskFailed = errors.New("tarefa do PBS falhou")

// WaitTask polls a task until it stops, the context ends or timeout passes.
// node defaults to the one encoded in the UPID.
func WaitTask(ctx context.Context, g Getter, node, upid string, poll, timeout time.Duration) (map[string]any, error) {
	if node == "" {
		node = NodeFromUPID(upid)
	}
	if node == "" {
		return nil, fmt.Errorf("UPID inválido %q", upid)
	}
	if poll <= 0 {
		poll = time.Second
	}
	if timeout <= 0 {
		timeout = 10 * time.Minute
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	ticker := time.NewTicker(poll)
	defer ticker.Stop()
	for {
		status, err := TaskStatus(ctx, g, node, upid)
		if err != nil {
			return status, err
		}
		if s, _ := status["status"].(string); s == "stopped" {
			exit, _ := status["exitstatus"].(string)
			if exit != "OK" && !strings.HasPrefix(exit, "WARNINGS") {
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

func (w *WriteClient) WaitTask(ctx context.Context, node, upid string, poll, timeout time.Duration) (map[string]any, error) {
	return WaitTask(ctx, w, node, upid, poll, timeout)
}

func (r *ReadClient) WaitTask(ctx context.Context, node, upid string, poll, timeout time.Duration) (map[string]any, error) {
	return WaitTask(ctx, r, node, upid, poll, timeout)
}

// NodeFromUPID extracts the node name from "UPID:node:pid:pstart:...".
func NodeFromUPID(upid string) string {
	parts := strings.Split(upid, ":")
	if len(parts) > 2 && parts[0] == "UPID" {
		return parts[1]
	}
	return ""
}
