package pbsactions

import (
	"errors"
	"net/http"
	"net/url"
	"strings"
)

func isReadSegmentChar(r rune) bool {
	switch {
	case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		return true
	}
	// PBS UPIDs carry systemd-escaped worker ids ("\x2d"), hence the backslash.
	return strings.ContainsRune("._:@!=+-\\", r)
}

func validSegment(seg string) bool {
	if seg == "" || len(seg) > 500 || seg == "." || seg == ".." {
		return false
	}
	for _, r := range seg {
		if !isReadSegmentChar(r) {
			return false
		}
	}
	return true
}

// ValidateReadPath normalises a PBS API path for a generic read. Each segment
// must be a plain identifier (no "..", query string or encoded bytes) and the
// path must not be one of the excluded or side-effecting GETs.
func ValidateReadPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || len(p) > 1024 || !strings.HasPrefix(p, "/") {
		return "", invalid("o caminho deve começar com / e ter até 1024 caracteres")
	}
	p = strings.TrimSuffix(strings.TrimPrefix(p, "/api2/json"), "/")
	if p == "" {
		return "/", nil
	}
	for _, seg := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if !validSegment(seg) {
			return "", invalid("segmento de caminho inválido %q", seg)
		}
	}
	if reason, blocked := blockedRead(p); blocked {
		return "", invalid("leitura não permitida em %s: %s", p, reason)
	}
	return p, nil
}

// blockedRead reports whether a concrete path matches an excluded GET or a
// GET registered as an action (it has side effects).
func blockedRead(p string) (string, bool) {
	for _, x := range Excluded {
		if x.Method != http.MethodGet && x.Method != "*" {
			continue
		}
		if strings.HasSuffix(x.Path, "*") {
			prefix := strings.TrimSuffix(x.Path, "*")
			if strings.HasPrefix(p+"/", prefix) || strings.HasPrefix(p, prefix) {
				return x.Reason, true
			}
			continue
		}
		if templateMatch(x.Path, p) {
			return x.Reason, true
		}
	}
	for _, a := range registry {
		if a.Method == http.MethodGet && templateMatch(a.Path, p) {
			return "use a ação " + a.Key, true
		}
	}
	return "", false
}

// templateMatch matches "/a/{x}/b" against "/a/foo/b".
func templateMatch(tmpl, p string) bool {
	ts := strings.Split(strings.Trim(tmpl, "/"), "/")
	ps := strings.Split(strings.Trim(p, "/"), "/")
	if len(ts) != len(ps) {
		return false
	}
	for i := range ts {
		if strings.HasPrefix(ts[i], "{") {
			continue
		}
		if !strings.EqualFold(ts[i], ps[i]) {
			return false
		}
	}
	return true
}

// EscapePath URL-escapes each segment of a validated read path.
func EscapePath(p string) string {
	if p == "/" {
		return p
	}
	segs := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, s := range segs {
		segs[i] = url.PathEscape(s)
	}
	return "/" + strings.Join(segs, "/")
}

func isReadParamChar(r rune) bool {
	return r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '-' || r == '_'
}

func ValidateReadParams(params map[string]string) error {
	if len(params) > 20 {
		return errors.New("no máximo 20 parâmetros")
	}
	for k, v := range params {
		if k == "" || len(k) > 40 || len(v) > 500 || !(k[0] >= 'a' && k[0] <= 'z') {
			return invalid("parâmetro inválido %q", k)
		}
		for _, r := range k {
			if !isReadParamChar(r) {
				return invalid("parâmetro inválido %q", k)
			}
		}
	}
	return nil
}

// ReadPermission maps a PBS API path to the read permission it needs, on top
// of pbs.connections.read which every read requires.
func ReadPermission(path string) string {
	return "pbs." + Area(path) + ".read"
}
