package pveactions

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
)

var (
	readSegmentRe = regexp.MustCompile(`^[A-Za-z0-9._:@!=+-]{1,200}$`)
	readParamRe   = regexp.MustCompile(`^[a-z][a-z0-9_-]{0,40}$`)
)

// Segments reachable with GET that open interactive channels.
var blockedReadSegments = map[string]bool{
	"vncwebsocket": true, "vncproxy": true, "termproxy": true, "spiceproxy": true, "mtunnelwebsocket": true,
}

// ValidateReadPath normalises an API path for a generic read. Each segment
// must be a plain identifier: no "..", no query string, no encoded bytes.
func ValidateReadPath(p string) (string, error) {
	p = strings.TrimSpace(p)
	if p == "" || len(p) > 512 || !strings.HasPrefix(p, "/") {
		return "", invalid("o caminho deve começar com / e ter até 512 caracteres")
	}
	p = strings.TrimSuffix(strings.TrimPrefix(p, "/api2/json"), "/")
	if p == "" {
		return "/", nil
	}
	for _, seg := range strings.Split(strings.TrimPrefix(p, "/"), "/") {
		if seg == "." || seg == ".." || !readSegmentRe.MatchString(seg) {
			return "", invalid("segmento de caminho inválido %q", seg)
		}
		if blockedReadSegments[strings.ToLower(seg)] {
			return "", invalid("o segmento %q abre um canal interativo e não é permitido", seg)
		}
	}
	return p, nil
}

func ValidateReadParams(params map[string]string) error {
	if len(params) > 20 {
		return errors.New("no máximo 20 parâmetros")
	}
	for k, v := range params {
		if !readParamRe.MatchString(k) || len(v) > 200 {
			return invalid("parâmetro inválido %q", k)
		}
	}
	return nil
}

// ReadPermission maps an API path to the domain read permission it needs, on
// top of connections.read which every read requires.
func ReadPermission(path string) string {
	segs := strings.Split(strings.TrimPrefix(path, "/"), "/")
	has := func(s string) bool {
		for _, x := range segs {
			if x == s {
				return true
			}
		}
		return false
	}
	switch {
	case has("firewall"):
		return "firewall.read"
	case segs[0] == "access":
		return "pve.access.read"
	case segs[0] == "storage", has("storage"):
		return "storage.read"
	case has("vzdump"), len(segs) > 1 && segs[0] == "cluster" && strings.HasPrefix(segs[1], "backup"):
		return "backup.read"
	case has("qemu"):
		return "vms.read"
	case has("lxc"):
		return "containers.read"
	case has("ha"):
		return "ha.read"
	case has("sdn"):
		return "sdn.read"
	case has("ceph"):
		return "ceph.read"
	case has("replication"):
		return "replication.read"
	case has("acme"), has("certificates"):
		return "acme.read"
	}
	return "connections.read"
}

// NodePath prefixes a node-relative path with /nodes/{node}.
func NodePath(node, rel string) (string, error) {
	if !pathParamPatterns["node"].MatchString(node) {
		return "", fmt.Errorf("invalid node %q", node)
	}
	rel = strings.TrimSpace(rel)
	if rel == "" || rel == "/" {
		return "/nodes/" + node, nil
	}
	if !strings.HasPrefix(rel, "/") {
		rel = "/" + rel
	}
	return "/nodes/" + node + rel, nil
}
