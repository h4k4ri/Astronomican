// Package pbsactions is the single, audited code path for every Proxmox
// Backup Server API call that changes state. It mirrors pveactions: actions
// are declared in a registry (method, path template, permission, typed
// parameters); the engine validates input, enforces RBAC and confirmation for
// destructive actions, executes through pbs.WriteClient and writes an audit
// record.
//
// Unlike pveactions, the registry is generated from the PBS API schema
// (schema/pbs-api.json) by tools/pbsgen, so it covers every management
// endpoint and stays reproducible. Endpoints left out on purpose are listed,
// with the reason, at the top of registry_gen.go and in Excluded.
package pbsactions

//go:generate go run ../../../tools/pbsgen -schema schema/pbs-api.json -out registry_gen.go

import (
	"regexp"
	"sort"
	"strings"
)

type ParamType string

const (
	TString ParamType = "string"
	TInt    ParamType = "int"
	TNumber ParamType = "number"
	TBool   ParamType = "bool"
	TEnum   ParamType = "enum"
	TList   ParamType = "list" // list of strings (enum-checked when Enum is set)
)

type Param struct {
	Name     string    `json:"name"`
	Type     ParamType `json:"type"`
	Required bool      `json:"required,omitempty"`
	Enum     []string  `json:"enum,omitempty"`
	Secret   bool      `json:"secret,omitempty"`
	MaxLen   int       `json:"max_length,omitempty"`
	Min      *int64    `json:"minimum,omitempty"`
	Max      *int64    `json:"maximum,omitempty"`
	Help     string    `json:"help,omitempty"`
}

type Action struct {
	Key         string   `json:"key"`
	Group       string   `json:"group"`
	Label       string   `json:"label"`
	Method      string   `json:"method"`
	Path        string   `json:"path"`
	Permission  string   `json:"permission"`
	Destructive bool     `json:"destructive,omitempty"`
	ReturnsUPID bool     `json:"returns_upid,omitempty"`
	Params      []Param  `json:"params,omitempty"`
	PathParams  []string `json:"path_params"`
}

// ReadEndpoint is a PBS GET reachable through the generic read endpoint.
type ReadEndpoint struct {
	Path        string  `json:"path"`
	Permission  string  `json:"permission"`
	Description string  `json:"description,omitempty"`
	Params      []Param `json:"params,omitempty"`
}

// Exclusion is a PBS endpoint left out on purpose.
type Exclusion struct {
	Method string `json:"method"`
	Path   string `json:"path"`
	Reason string `json:"reason"`
}

// Path parameter validators. Values are URL-escaped when substituted.
var pathParamPatterns = map[string]*regexp.Regexp{
	"node":           regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9.-]{0,62}$`),
	"store":          regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{2,31}$`),
	"name":           regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`),
	"id":             regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._:-]{0,127}$`),
	"realm":          regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{1,31}$`),
	"drive":          regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{1,31}$`),
	"s3-endpoint-id": regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{2,31}$`),
	"userid":         regexp.MustCompile(`^[^\s:/@[:cntrl:]]{1,64}@[A-Za-z0-9_][A-Za-z0-9._-]{0,31}$`),
	"token-name":     regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9._-]{0,63}$`),
	"iface":          regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._-]{0,20}$`),
	"service":        regexp.MustCompile(`^[a-zA-Z][a-zA-Z0-9._@-]{0,62}$`),
	"uuid":           regexp.MustCompile(`^[0-9a-fA-F]{8}(-?[0-9a-fA-F]{4}){3}-?[0-9a-fA-F]{12}$`),
	"fingerprint":    regexp.MustCompile(`^[0-9a-fA-F]{2}(:[0-9a-fA-F]{2}){31}$`),
	"upid":           regexp.MustCompile(`^UPID:[A-Za-z0-9._:@!=+\\-]{1,500}$`),
}

var pathParamRe = regexp.MustCompile(`\{([a-z0-9-]+)\}`)

func i64(v int64) *int64 { return &v }

var registry = map[string]*Action{}

func reg(a *Action) {
	if _, dup := registry[a.Key]; dup {
		panic("duplicate PBS action " + a.Key)
	}
	for _, m := range pathParamRe.FindAllStringSubmatch(a.Path, -1) {
		if _, ok := pathParamPatterns[m[1]]; !ok {
			panic("no validator for path param " + m[1] + " in " + a.Key)
		}
		a.PathParams = append(a.PathParams, m[1])
	}
	registry[a.Key] = a
}

// Get returns an action by key.
func Get(key string) (*Action, bool) {
	a, ok := registry[key]
	return a, ok
}

// All returns every action sorted by key.
func All() []*Action {
	out := make([]*Action, 0, len(registry))
	for _, a := range registry {
		out = append(out, a)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out
}

// Areas are the RBAC areas of the PBS API: permissions are pbs.<area>.<verb>
// with verb read, write, delete or execute.
var Areas = []string{"datastore", "tape", "access", "config", "node"}

// Area maps a PBS API path to its RBAC area. tools/pbsgen uses the same
// rules; TestAreaMatchesGenerator keeps them in sync.
func Area(path string) string {
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	first, second := segs[0], ""
	if len(segs) > 1 {
		second = segs[1]
	}
	switch first {
	case "access":
		return "access"
	case "tape":
		return "tape"
	case "nodes":
		return "node"
	case "admin", "pull", "push", "status":
		return "datastore"
	case "config":
		switch second {
		case "access":
			return "access"
		case "changer", "drive", "media-pool", "tape-backup-job", "tape-encryption-keys":
			return "tape"
		case "datastore", "prune", "sync", "verify", "s3":
			return "datastore"
		}
	}
	return "config"
}

var secretParts = map[string]bool{
	"password": true, "passwd": true, "secret": true, "secrets": true, "passphrase": true, "token": true,
	"key": true, "keys": true, "totp": true, "hmac": true, "pass": true,
}

// IsSecretKey reports whether a parameter name looks like a credential. Used
// for audit redaction on top of the Secret flag the generator sets.
func IsSecretKey(name string) bool {
	for _, part := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == '-' || r == '_' }) {
		if secretParts[part] {
			return true
		}
	}
	return false
}
