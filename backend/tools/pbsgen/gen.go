package main

import (
	"bytes"
	"fmt"
	"go/format"
	"regexp"
	"sort"
	"strings"
)

// exclusion removes endpoints that cannot work through a JSON
// request/response or that Astronomican must not drive. Method "*" matches all
// methods; a Path ending in "*" is a prefix.
type exclusion struct {
	Method, Path, Reason string
}

var exclusions = []exclusion{
	{"*", "/backup", "protocolo de backup do cliente (upgrade HTTP/2), não é REST"},
	{"*", "/backup/_upgrade_*", "protocolo de backup do cliente (upgrade HTTP/2), não é REST"},
	{"*", "/reader", "protocolo de leitura do cliente (upgrade HTTP/2), não é REST"},
	{"*", "/reader/_upgrade_*", "protocolo de leitura do cliente (upgrade HTTP/2), não é REST"},
	{"POST", "/access/ticket", "login por ticket/cookie; o Astronomican autentica com API token"},
	{"DELETE", "/access/ticket", "logout de ticket/cookie; o Astronomican autentica com API token"},
	{"POST", "/access/vncticket", "ticket de console interativo"},
	{"POST", "/access/openid/auth-url", "fluxo de login OpenID no navegador"},
	{"POST", "/access/openid/login", "fluxo de login OpenID no navegador"},
	{"POST", "/nodes/{node}/termproxy", "console interativo (termproxy)"},
	{"GET", "/nodes/{node}/vncwebsocket", "console interativo (websocket)"},
	{"POST", "/admin/datastore/{store}/upload-backup-log", "upload de arquivo bruto (corpo binário, não JSON)"},
	{"GET", "/admin/datastore/{store}/download", "download de arquivo binário"},
	{"GET", "/admin/datastore/{store}/download-decoded", "download de arquivo binário"},
	{"GET", "/admin/datastore/{store}/pxar-file-download", "download de arquivo binário"},
}

func excluded(e Endpoint) (string, bool) {
	for _, x := range exclusions {
		if x.Method != "*" && x.Method != e.Method {
			continue
		}
		if strings.HasSuffix(x.Path, "*") {
			if strings.HasPrefix(e.Path, strings.TrimSuffix(x.Path, "*")) {
				return x.Reason, true
			}
		} else if x.Path == e.Path {
			return x.Reason, true
		}
	}
	return "", false
}

// GETs with side effects: registered as (destructive) actions, never served
// by the generic read endpoint.
var getActions = map[string]bool{
	"/tape/media/destroy": true,
}

var keyOverrides = map[string]string{
	"PUT /nodes/{node}/network":                        "nodes.network.reload",
	"DELETE /nodes/{node}/network":                     "nodes.network.revert",
	"POST /nodes/{node}/status":                        "nodes.power",
	"POST /nodes/{node}/subscription":                  "nodes.subscription.check",
	"POST /tape/backup":                                "tape.backup.run",
	"POST /tape/backup/{id}":                           "tape.backup.run-job",
	"POST /config/encryption-keys/{id}":                "config.encryption-keys.archive",
	"POST /nodes/{node}/apt/repositories":              "nodes.apt.repositories.change",
	"PUT /nodes/{node}/apt/repositories":               "nodes.apt.repositories.add",
	"POST /nodes/{node}/certificates/custom":           "nodes.certificates.custom.upload",
	"POST /nodes/{node}/certificates/acme/certificate": "nodes.certificates.acme.order",
	"PUT /nodes/{node}/certificates/acme/certificate":  "nodes.certificates.acme.renew",
	"POST /admin/datastore/{store}/namespace":          "admin.datastore.namespace.create",
}

// Static last segments of operations that run something rather than edit
// configuration (permission verb "execute").
var execSegments = map[string]bool{
	"run": true, "start": true, "stop": true, "restart": true, "reload": true, "test": true, "check": true,
	"mount": true, "unmount": true, "gc": true, "verify": true, "prune": true, "prune-datastore": true,
	"update": true, "rewind": true, "eject-media": true, "load-media": true, "load-slot": true, "unload": true,
	"clean": true, "transfer": true, "catalog": true, "inventory": true, "export-media": true,
	"format-media": true, "label-media": true, "barcode-label-media": true, "restore-key": true,
	"s3-refresh": true, "reset-counters": true, "pull": true, "push": true, "restore": true, "sync": true,
	"status": true, "move": true, "initgpt": true, "wipedisk": true,
}

var execKeys = map[string]bool{
	"nodes.network.reload": true, "nodes.network.revert": true, "nodes.subscription.check": true,
	"tape.backup.run": true, "tape.backup.run-job": true,
}

var destructiveRe = regexp.MustCompile(`(?i)\b(destroy|destroys|wipe|wipes|format|formats|remove|removes|prune|prunes|forget|erase|erases|purge|unmount|wipedisk)\b`)

var destructiveKeys = map[string]bool{
	"nodes.power":                    true, // reboot / shutdown
	"nodes.services.stop":            true,
	"nodes.services.restart":         true,
	"nodes.network.reload":           true, // can cut the management network
	"access.password.update":         true,
	"nodes.subscription.update":      true,
	"admin.datastore.move-group":     true,
	"admin.datastore.move-namespace": true,
}

// Parameter names (split on - and _) that carry credentials.
var secretParts = map[string]bool{
	"password": true, "passwd": true, "secret": true, "secrets": true, "passphrase": true, "token": true,
	"key": true, "keys": true, "totp": true, "hmac": true, "pass": true,
}

// Extra secrets that a name alone does not reveal.
var secretOverrides = map[string]map[string]bool{
	"/config/acme/plugins":      {"data": true}, // DNS provider API credentials
	"/config/acme/plugins/{id}": {"data": true},
	"/access/tfa/{userid}":      {"value": true},
}

// Names that contain "key" but hold the ID of a stored key, not key material.
var notSecret = map[string]bool{
	"encryption-key": true, "decryption-keys": true, "active-encryption-key": true, "associated-key": true,
}

func isSecretParam(path, name string) bool {
	if secretOverrides[path][name] {
		return true
	}
	if notSecret[name] {
		return false
	}
	for _, part := range strings.FieldsFunc(strings.ToLower(name), func(r rune) bool { return r == '-' || r == '_' }) {
		if secretParts[part] {
			return true
		}
	}
	return false
}

// area maps an API path to its RBAC area (pbs.<area>.<verb>). It must match
// pbsactions.Area; a test checks both agree on every endpoint.
func area(path string) string {
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	first := segs[0]
	second := ""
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

var groupPrefixes = []struct{ prefix, group string }{
	{"/access/tfa", "Acesso: TFA"},
	{"/access/users", "Acesso: usuários e tokens"},
	{"/access", "Acesso (PBS)"},
	{"/config/access", "Acesso: realms"},
	{"/admin/datastore", "Datastore"},
	{"/admin/gc", "Datastore"},
	{"/config/datastore", "Datastore: configuração"},
	{"/admin/prune", "Jobs de poda"},
	{"/config/prune", "Jobs de poda"},
	{"/admin/sync", "Jobs de sincronização"},
	{"/config/sync", "Jobs de sincronização"},
	{"/pull", "Jobs de sincronização"},
	{"/push", "Jobs de sincronização"},
	{"/admin/verify", "Jobs de verificação"},
	{"/config/verify", "Jobs de verificação"},
	{"/admin/s3", "Endpoints S3"},
	{"/config/s3", "Endpoints S3"},
	{"/admin", "Administração"},
	{"/config/acme", "ACME"},
	{"/config/changer", "Fita: configuração"},
	{"/config/drive", "Fita: configuração"},
	{"/config/media-pool", "Fita: configuração"},
	{"/config/tape-backup-job", "Fita: configuração"},
	{"/config/tape-encryption-keys", "Fita: configuração"},
	{"/config/encryption-keys", "Chaves de criptografia"},
	{"/config/metrics", "Servidores de métricas"},
	{"/config/notifications", "Notificações"},
	{"/config/remote", "Remotos"},
	{"/config/traffic-control", "Controle de tráfego"},
	{"/config", "Configuração"},
	{"/tape/drive", "Fita: drives"},
	{"/tape/changer", "Fita: trocadores"},
	{"/tape/media", "Fita: mídias"},
	{"/tape", "Fita"},
	{"/nodes/{node}/disks", "Nó: discos"},
	{"/nodes/{node}/network", "Nó: rede"},
	{"/nodes/{node}/apt", "Nó: APT"},
	{"/nodes/{node}/certificates", "Nó: certificados"},
	{"/nodes/{node}/services", "Nó: serviços"},
	{"/nodes/{node}/tasks", "Nó: tarefas"},
	{"/nodes/{node}/subscription", "Nó: assinatura"},
	{"/nodes", "Nó"},
	{"/status", "Status"},
}

func group(path string) string {
	for _, g := range groupPrefixes {
		if path == g.prefix || strings.HasPrefix(path, g.prefix+"/") {
			return g.group
		}
	}
	return "Geral"
}

var pathParamRe = regexp.MustCompile(`\{([a-z0-9-]+)\}`)

func pathParams(path string) map[string]bool {
	out := map[string]bool{}
	for _, m := range pathParamRe.FindAllStringSubmatch(path, -1) {
		out[m[1]] = true
	}
	return out
}

type genAction struct {
	Key, Group, Label, Method, Path, Permission string
	Destructive, UPID                           bool
	Params                                      []SchemaParm
	Secrets                                     map[string]bool
}

type genRead struct {
	Path, Permission, Description string
	Params                        []SchemaParm
}

type genExcluded struct {
	Method, Path, Reason string
}

type model struct {
	Actions  []genAction
	Reads    []genRead
	Excluded []genExcluded
}

func actionKey(e Endpoint, collections map[string]bool) string {
	if k, ok := keyOverrides[e.Method+" "+e.Path]; ok {
		return k
	}
	segs := strings.Split(strings.TrimPrefix(e.Path, "/"), "/")
	var static []string
	for _, s := range segs {
		if !strings.HasPrefix(s, "{") {
			static = append(static, s)
		}
	}
	base := strings.Join(static, ".")
	lastIsParam := strings.HasPrefix(segs[len(segs)-1], "{")
	switch e.Method {
	case "DELETE":
		return base + ".delete"
	case "PUT":
		return base + ".update"
	case "POST":
		if lastIsParam || collections[e.Path] {
			return base + ".create"
		}
	}
	return base
}

func label(desc, key string) string {
	d := strings.TrimSpace(desc)
	if i := strings.Index(d, ". "); i > 0 {
		d = d[:i]
	}
	d = strings.TrimSuffix(d, ".")
	if len(d) > 0 {
		d = strings.ToUpper(d[:1]) + d[1:]
	}
	if d == "" {
		return key
	}
	return d
}

func buildModel(s *Snapshot) (*model, error) {
	collections := map[string]bool{}
	for _, e := range s.Endpoints {
		if i := strings.LastIndex(e.Path, "/{"); i > 0 && strings.HasSuffix(e.Path, "}") {
			collections[e.Path[:i]] = true
		}
	}
	m := &model{}
	seen := map[string]string{}
	for _, e := range s.Endpoints {
		if reason, ok := excluded(e); ok {
			m.Excluded = append(m.Excluded, genExcluded{e.Method, e.Path, reason})
			continue
		}
		pp := pathParams(e.Path)
		var params []SchemaParm
		for _, p := range e.Params {
			if !pp[p.Name] {
				params = append(params, p)
			}
		}
		ar := area(e.Path)
		if e.Method == "GET" && !getActions[e.Path] {
			m.Reads = append(m.Reads, genRead{Path: e.Path, Permission: "pbs." + ar + ".read", Description: e.Summary, Params: params})
			continue
		}
		key := actionKey(e, collections)
		if prev, dup := seen[key]; dup {
			return nil, fmt.Errorf("duplicate action key %q for %s %s and %s", key, e.Method, e.Path, prev)
		}
		seen[key] = e.Method + " " + e.Path

		segs := strings.Split(e.Path, "/")
		last := segs[len(segs)-1]
		verb := "write"
		switch {
		case e.Method == "DELETE" || e.Method == "GET":
			verb = "delete"
		case e.ReturnsUPID || execKeys[key] || (!strings.HasPrefix(last, "{") && execSegments[last] && !collections[e.Path]):
			verb = "execute"
		}
		// Creating or editing a configuration entry (e.g. a prune job) is not
		// itself destructive; running an operation whose name or summary says
		// it destroys data is.
		configCRUD := strings.HasPrefix(e.Path, "/config/") && (strings.HasSuffix(key, ".create") || strings.HasSuffix(key, ".update"))
		destructive := e.Method == "DELETE" || e.Method == "GET" || destructiveKeys[key] ||
			(!configCRUD && (destructiveRe.MatchString(last) || destructiveRe.MatchString(e.Summary)))

		secrets := map[string]bool{}
		for _, p := range params {
			if isSecretParam(e.Path, p.Name) {
				secrets[p.Name] = true
			}
		}
		m.Actions = append(m.Actions, genAction{
			Key: key, Group: group(e.Path), Label: label(e.Summary, key), Method: e.Method, Path: e.Path,
			Permission: "pbs." + ar + "." + verb, Destructive: destructive, UPID: e.ReturnsUPID,
			Params: params, Secrets: secrets,
		})
	}
	sort.Slice(m.Actions, func(i, j int) bool { return m.Actions[i].Key < m.Actions[j].Key })
	sort.Slice(m.Reads, func(i, j int) bool { return m.Reads[i].Path < m.Reads[j].Path })
	return m, nil
}

func goParamType(p SchemaParm) string {
	switch {
	case p.Type == "array":
		return "TList"
	case len(p.Enum) > 0:
		return "TEnum"
	case p.Type == "boolean":
		return "TBool"
	case p.Type == "integer":
		return "TInt"
	case p.Type == "number":
		return "TNumber"
	}
	return "TString"
}

func writeParams(b *bytes.Buffer, params []SchemaParm, secrets map[string]bool) {
	if len(params) == 0 {
		return
	}
	b.WriteString("Params: []Param{\n")
	for _, p := range params {
		fmt.Fprintf(b, "{Name: %q, Type: %s", p.Name, goParamType(p))
		if !p.Optional {
			b.WriteString(", Required: true")
		}
		if secrets[p.Name] {
			b.WriteString(", Secret: true")
		}
		if len(p.Enum) > 0 {
			fmt.Fprintf(b, ", Enum: %#v", p.Enum)
		}
		if p.MaxLength > 0 {
			fmt.Fprintf(b, ", MaxLen: %d", p.MaxLength)
		}
		if p.Minimum != nil {
			fmt.Fprintf(b, ", Min: i64(%d)", *p.Minimum)
		}
		if p.Maximum != nil {
			fmt.Fprintf(b, ", Max: i64(%d)", *p.Maximum)
		}
		if p.Description != "" {
			fmt.Fprintf(b, ", Help: %q", p.Description)
		}
		b.WriteString("},\n")
	}
	b.WriteString("},\n")
}

func render(m *model, schemaName string) ([]byte, error) {
	var b bytes.Buffer
	fmt.Fprintf(&b, "// Code generated by tools/pbsgen from %s; DO NOT EDIT.\n//\n", schemaName)
	fmt.Fprintf(&b, "// Proxmox Backup Server API coverage: %d actions, %d generic reads, %d excluded.\n//\n",
		len(m.Actions), len(m.Reads), len(m.Excluded))
	b.WriteString("// Deliberately NOT exposed, because they are not JSON request/response\n")
	b.WriteString("// management operations (see tools/pbsgen/gen.go):\n")
	for _, x := range m.Excluded {
		fmt.Fprintf(&b, "//   - %s %s: %s\n", x.Method, x.Path, x.Reason)
	}
	b.WriteString("\npackage pbsactions\n\n")

	b.WriteString("// Excluded lists the PBS endpoints left out on purpose, with the reason.\n")
	b.WriteString("var Excluded = []Exclusion{\n")
	for _, x := range m.Excluded {
		fmt.Fprintf(&b, "{Method: %q, Path: %q, Reason: %q},\n", x.Method, x.Path, x.Reason)
	}
	b.WriteString("}\n\n")

	b.WriteString("// ReadEndpoints lists every PBS GET served by the generic read endpoint.\n")
	b.WriteString("var ReadEndpoints = []ReadEndpoint{\n")
	for _, r := range m.Reads {
		fmt.Fprintf(&b, "{Path: %q, Permission: %q, Description: %q,\n", r.Path, r.Permission, r.Description)
		writeParams(&b, r.Params, nil)
		b.WriteString("},\n")
	}
	b.WriteString("}\n\n")

	b.WriteString("func init() {\n")
	for _, a := range m.Actions {
		fmt.Fprintf(&b, "reg(&Action{Key: %q, Group: %q, Label: %q, Method: %q, Path: %q, Permission: %q,\n",
			a.Key, a.Group, a.Label, a.Method, a.Path, a.Permission)
		if a.Destructive {
			b.WriteString("Destructive: true,\n")
		}
		if a.UPID {
			b.WriteString("ReturnsUPID: true,\n")
		}
		writeParams(&b, a.Params, a.Secrets)
		b.WriteString("})\n")
	}
	b.WriteString("}\n")
	out, err := format.Source(b.Bytes())
	if err != nil {
		return b.Bytes(), fmt.Errorf("gofmt: %w", err)
	}
	return out, nil
}
