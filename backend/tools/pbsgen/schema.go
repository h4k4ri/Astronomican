package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
	"strings"
)

// Snapshot is the trimmed, committed copy of the PBS API schema the registry
// is generated from. It keeps only what the generator and the tests need, so
// regenerating never depends on the network.
type Snapshot struct {
	Source    string     `json:"source"`
	Endpoints []Endpoint `json:"endpoints"`
}

type Endpoint struct {
	Method      string       `json:"method"`
	Path        string       `json:"path"`
	Summary     string       `json:"summary"` // first line of the description
	Description string       `json:"description"`
	ReturnsUPID bool         `json:"returns_upid,omitempty"`
	Params      []SchemaParm `json:"params,omitempty"`
}

type SchemaParm struct {
	Name        string   `json:"name"`
	Type        string   `json:"type"` // string, boolean, integer, number, array
	Optional    bool     `json:"optional,omitempty"`
	Enum        []string `json:"enum,omitempty"`
	Items       string   `json:"items,omitempty"` // element type for arrays
	Description string   `json:"description,omitempty"`
	MaxLength   int      `json:"max_length,omitempty"`
	Minimum     *int64   `json:"minimum,omitempty"`
	Maximum     *int64   `json:"maximum,omitempty"`
}

type rawNode struct {
	Path     string             `json:"path"`
	Info     map[string]rawInfo `json:"info"`
	Children []rawNode          `json:"children"`
}

type rawInfo struct {
	Description string          `json:"description"`
	Parameters  rawObject       `json:"parameters"`
	Returns     json.RawMessage `json:"returns"`
}

type rawObject struct {
	Properties map[string]rawProp `json:"properties"`
	AllOf      []rawObject        `json:"allOf"`
}

type rawProp struct {
	Type        string    `json:"type"`
	Description string    `json:"description"`
	Optional    any       `json:"optional"`
	Enum        []any     `json:"enum"`
	MaxLength   *int      `json:"maxLength"`
	Minimum     *float64  `json:"minimum"`
	Maximum     *float64  `json:"maximum"`
	Items       *rawProp  `json:"items"`
	Format      any       `json:"format"`
	Default     any       `json:"default"`
	Properties  any       `json:"properties"`
	AllOf       []rawProp `json:"allOf"`
}

// importAPIDoc reads apidoc.js as published by the PBS api-viewer
// ("var apiSchema = [...]" followed by viewer code) and trims it.
func importAPIDoc(path string) (*Snapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	start := bytes.IndexByte(raw, '[')
	if start < 0 {
		return nil, errors.New("apidoc: no JSON array found")
	}
	var roots []rawNode
	// json.Decoder stops after the first value, ignoring the trailing JS.
	if err := json.NewDecoder(bytes.NewReader(raw[start:])).Decode(&roots); err != nil {
		return nil, fmt.Errorf("apidoc: %w", err)
	}
	snap := &Snapshot{Source: "https://pbs.proxmox.com/docs/api-viewer/apidoc.js"}
	var walk func(n rawNode)
	walk = func(n rawNode) {
		methods := make([]string, 0, len(n.Info))
		for m := range n.Info {
			methods = append(methods, m)
		}
		sort.Strings(methods)
		for _, m := range methods {
			info := n.Info[m]
			snap.Endpoints = append(snap.Endpoints, Endpoint{
				Method:      m,
				Path:        n.Path,
				Summary:     summary(info.Description),
				Description: oneLine(info.Description, 300),
				ReturnsUPID: returnsUPID(info.Returns),
				Params:      flattenParams(info.Parameters),
			})
		}
		for _, c := range n.Children {
			walk(c)
		}
	}
	for _, r := range roots {
		walk(r)
	}
	return snap, nil
}

func returnsUPID(raw json.RawMessage) bool {
	var r struct {
		Type    string `json:"type"`
		Pattern string `json:"pattern"`
	}
	_ = json.Unmarshal(raw, &r)
	return r.Type == "string" && strings.Contains(r.Pattern, "UPID")
}

func flattenParams(o rawObject) []SchemaParm {
	props := map[string]rawProp{}
	var collect func(o rawObject)
	collect = func(o rawObject) {
		for k, v := range o.Properties {
			props[k] = v
		}
		for _, sub := range o.AllOf {
			collect(sub)
		}
	}
	collect(o)
	names := make([]string, 0, len(props))
	for k := range props {
		names = append(names, k)
	}
	sort.Strings(names)
	out := make([]SchemaParm, 0, len(names))
	for _, name := range names {
		p := props[name]
		sp := SchemaParm{
			Name:        name,
			Type:        p.Type,
			Optional:    truthy(p.Optional),
			Description: oneLine(p.Description, 200),
		}
		if sp.Type == "" {
			sp.Type = "string"
		}
		for _, e := range p.Enum {
			sp.Enum = append(sp.Enum, fmt.Sprint(e))
		}
		if p.MaxLength != nil {
			sp.MaxLength = *p.MaxLength
		}
		if p.Minimum != nil && *p.Minimum == float64(int64(*p.Minimum)) {
			v := int64(*p.Minimum)
			sp.Minimum = &v
		}
		if p.Maximum != nil && *p.Maximum == float64(int64(*p.Maximum)) && *p.Maximum < 1e15 {
			v := int64(*p.Maximum)
			sp.Maximum = &v
		}
		if p.Type == "array" {
			sp.Items = "string"
			if p.Items != nil && p.Items.Type != "" {
				sp.Items = p.Items.Type
			}
			if p.Items != nil && len(p.Items.Enum) > 0 {
				for _, e := range p.Items.Enum {
					sp.Enum = append(sp.Enum, fmt.Sprint(e))
				}
			}
		}
		out = append(out, sp)
	}
	return out
}

func truthy(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case float64:
		return t != 0
	case string:
		return t == "1" || t == "true"
	}
	return false
}

func oneLine(s string, max int) string {
	s = strings.Join(strings.Fields(s), " ")
	if len(s) > max {
		s = s[:max]
		// Do not cut a UTF-8 sequence in half.
		for len(s) > 0 && s[len(s)-1]&0xC0 == 0x80 {
			s = s[:len(s)-1]
		}
		if len(s) > 0 && s[len(s)-1] >= 0xC0 {
			s = s[:len(s)-1]
		}
	}
	return s
}

func summary(desc string) string {
	for _, line := range strings.Split(desc, "\n") {
		if l := strings.TrimSpace(line); l != "" {
			return oneLine(l, 120)
		}
	}
	return ""
}

func loadSnapshot(path string) (*Snapshot, error) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var s Snapshot
	if err := json.Unmarshal(raw, &s); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return &s, nil
}

func writeSnapshot(path string, s *Snapshot) error {
	var buf bytes.Buffer
	enc := json.NewEncoder(&buf)
	enc.SetEscapeHTML(false)
	enc.SetIndent("", " ")
	if err := enc.Encode(s); err != nil {
		return err
	}
	return os.WriteFile(path, buf.Bytes(), 0o644)
}
