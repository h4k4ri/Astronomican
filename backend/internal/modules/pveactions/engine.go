package pveactions

import (
	"context"
	"errors"
	"fmt"
	"math"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/h4k4ri/astronomican/backend/internal/shared/audit"
)

var (
	ErrConfirmationRequired = errors.New("esta ação é destrutiva: envie confirm=true para prosseguir")
	ErrForbidden            = errors.New("permission denied")
)

// ValidationError is returned for bad input (HTTP 400).
type ValidationError struct{ Msg string }

func (e *ValidationError) Error() string { return e.Msg }

func invalid(format string, a ...any) error { return &ValidationError{Msg: fmt.Sprintf(format, a...)} }

// Request is the body of an action call.
type Request struct {
	Path    map[string]any `json:"path"`
	Params  map[string]any `json:"params"`
	Confirm bool           `json:"confirm"`
}

type Result struct {
	Action string `json:"action"`
	Path   string `json:"path"`
	UPID   string `json:"upid,omitempty"`
	Node   string `json:"node,omitempty"`
	Data   any    `json:"data,omitempty"`
}

var openKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,63}$`)

const (
	maxStringLen = 8192
	maxListLen   = 256
)

// Prepare validates a request against an action and returns the concrete API
// path and the parameters to send. It performs no I/O.
func Prepare(a *Action, req Request) (string, map[string]any, error) {
	path := a.Path
	for _, name := range a.PathParams {
		raw, ok := req.Path[name]
		if !ok {
			return "", nil, invalid("parâmetro de caminho %q é obrigatório", name)
		}
		value, err := scalarString(raw)
		if err != nil || !pathParamPatterns[name].MatchString(value) {
			return "", nil, invalid("parâmetro de caminho %q inválido", name)
		}
		path = strings.Replace(path, "{"+name+"}", url.PathEscape(value), 1)
	}
	for name := range req.Path {
		if !contains(a.PathParams, name) {
			return "", nil, invalid("parâmetro de caminho desconhecido %q", name)
		}
	}

	declared := map[string]Param{}
	for _, p := range a.Params {
		declared[p.Name] = p
	}

	out := map[string]any{}
	for key, raw := range req.Params {
		if raw == nil {
			continue
		}
		if _, isFixed := a.Fixed[key]; isFixed {
			return "", nil, invalid("parâmetro %q é fixo nesta ação", key)
		}
		if p, ok := declared[key]; ok {
			v, err := coerce(p, raw)
			if err != nil {
				return "", nil, err
			}
			out[key] = v
			continue
		}
		if !a.OpenParams {
			return "", nil, invalid("parâmetro desconhecido %q", key)
		}
		if !openKeyRe.MatchString(key) {
			return "", nil, invalid("nome de parâmetro inválido %q", key)
		}
		if a.deny[key] {
			return "", nil, invalid("o parâmetro %q não pode ser alterado pelo Astronomican", key)
		}
		v, err := coerceOpen(key, raw)
		if err != nil {
			return "", nil, err
		}
		out[key] = v
	}
	for _, p := range a.Params {
		if p.Required {
			if _, ok := out[p.Name]; !ok {
				return "", nil, invalid("parâmetro %q é obrigatório", p.Name)
			}
		}
	}
	for k, v := range a.Fixed {
		out[k] = v
	}
	if a.Destructive && !req.Confirm {
		return "", nil, ErrConfirmationRequired
	}
	return path, out, nil
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}

func scalarString(v any) (string, error) {
	switch t := v.(type) {
	case string:
		return t, nil
	case float64:
		if t != math.Trunc(t) {
			return "", errors.New("not an integer")
		}
		return strconv.FormatInt(int64(t), 10), nil
	case int:
		return strconv.Itoa(t), nil
	case int64:
		return strconv.FormatInt(t, 10), nil
	}
	return "", errors.New("unsupported type")
}

func toBool(v any) (int, bool) {
	switch t := v.(type) {
	case bool:
		if t {
			return 1, true
		}
		return 0, true
	case float64:
		if t == 0 || t == 1 {
			return int(t), true
		}
	case string:
		switch strings.ToLower(t) {
		case "1", "true", "yes", "on":
			return 1, true
		case "0", "false", "no", "off":
			return 0, true
		}
	}
	return 0, false
}

func coerce(p Param, raw any) (any, error) {
	switch p.Type {
	case TString:
		s, ok := raw.(string)
		if !ok {
			return nil, invalid("%q deve ser texto", p.Name)
		}
		if len(s) > maxStringLen {
			return nil, invalid("%q é longo demais", p.Name)
		}
		if p.Required && strings.TrimSpace(s) == "" {
			return nil, invalid("parâmetro %q é obrigatório", p.Name)
		}
		if p.pattern != nil && !p.pattern.MatchString(s) {
			return nil, invalid("%q tem formato inválido", p.Name)
		}
		return s, nil
	case TInt:
		s, err := scalarString(raw)
		if err != nil {
			return nil, invalid("%q deve ser um número inteiro", p.Name)
		}
		n, err := strconv.ParseInt(s, 10, 64)
		if err != nil {
			return nil, invalid("%q deve ser um número inteiro", p.Name)
		}
		return n, nil
	case TBool:
		b, ok := toBool(raw)
		if !ok {
			return nil, invalid("%q deve ser verdadeiro/falso", p.Name)
		}
		return b, nil
	case TEnum:
		s, err := scalarString(raw)
		if err != nil || !contains(p.Enum, s) {
			return nil, invalid("%q deve ser um de: %s", p.Name, strings.Join(p.Enum, ", "))
		}
		return s, nil
	case TList:
		items, ok := raw.([]any)
		if !ok || len(items) == 0 || len(items) > maxListLen {
			return nil, invalid("%q deve ser uma lista não vazia", p.Name)
		}
		out := make([]string, len(items))
		for i, it := range items {
			s, ok := it.(string)
			if !ok || len(s) > 1024 {
				return nil, invalid("%q deve conter apenas textos", p.Name)
			}
			out[i] = s
		}
		return out, nil
	}
	return nil, invalid("tipo de parâmetro não suportado")
}

func coerceOpen(key string, raw any) (any, error) {
	switch t := raw.(type) {
	case string:
		if len(t) > maxStringLen {
			return nil, invalid("%q é longo demais", key)
		}
		return t, nil
	case bool:
		b, _ := toBool(t)
		return b, nil
	case float64:
		if t == math.Trunc(t) {
			return int64(t), nil
		}
		return t, nil
	}
	return nil, invalid("%q deve ser texto, número ou booleano", key)
}

// Redact returns params safe to store in the audit log.
func Redact(a *Action, params map[string]any) map[string]any {
	secretNames := map[string]bool{}
	for _, p := range a.Params {
		if p.Secret {
			secretNames[p.Name] = true
		}
	}
	out := make(map[string]any, len(params))
	for k, v := range params {
		if secretNames[k] || IsSecretKey(k) {
			out[k] = "***"
			continue
		}
		out[k] = v
	}
	return out
}

// Executor sends a request to Proxmox (proxmox.WriteClient).
type Executor interface {
	Do(ctx context.Context, method, path string, params map[string]any, v any) error
}

// Identity of the caller, for authorization and audit.
type Identity struct {
	UserID   string
	ClientIP string
}

// PermissionChecker reports whether the user holds a permission.
type PermissionChecker func(ctx context.Context, userID, perm string) (bool, error)

type Engine struct {
	can      PermissionChecker
	recorder audit.Recorder
}

func NewEngine(can PermissionChecker, recorder audit.Recorder) *Engine {
	return &Engine{can: can, recorder: recorder}
}

// Execute authorizes, validates, runs and audits one action.
func (e *Engine) Execute(ctx context.Context, who Identity, connectionID string, client Executor, a *Action, req Request) (*Result, error) {
	start := time.Now()
	entry := audit.Entry{Kind: "action", Action: a.Key, ConnectionID: connectionID, UserID: who.UserID, ClientIP: who.ClientIP}
	finish := func(res *Result, err error) (*Result, error) {
		entry.DurationMS = int(time.Since(start).Milliseconds())
		entry.Success = err == nil
		if err != nil {
			entry.Error = err.Error()
		}
		if res != nil {
			entry.UPID = res.UPID
		}
		if e.recorder != nil {
			_ = e.recorder.Record(context.WithoutCancel(ctx), entry)
		}
		return res, err
	}

	ok, err := e.can(ctx, who.UserID, a.Permission)
	if err != nil {
		return finish(nil, err)
	}
	if !ok {
		entry.Target = a.Path
		return finish(nil, fmt.Errorf("%w: requer %s", ErrForbidden, a.Permission))
	}

	path, params, err := Prepare(a, req)
	entry.Target = path
	entry.Params = Redact(a, params)
	if err != nil {
		return finish(nil, err)
	}

	var data any
	if err := client.Do(ctx, a.Method, path, params, &data); err != nil {
		return finish(nil, err)
	}
	res := &Result{Action: a.Key, Path: path, Data: data}
	if s, ok := data.(string); ok && strings.HasPrefix(s, "UPID:") {
		res.UPID = s
		res.Data = nil
		if parts := strings.Split(s, ":"); len(parts) > 2 {
			res.Node = parts[1]
		}
	}
	return finish(res, nil)
}
