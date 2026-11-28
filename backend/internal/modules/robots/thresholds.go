package robots

import (
	"encoding/json"
	"fmt"
	"math"
	"sort"
)

// ThresholdField describes one configurable threshold; the UI builds its form
// from this schema.
type ThresholdField struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Type    string   `json:"type"` // number | integer | boolean
	Unit    string   `json:"unit,omitempty"`
	Min     *float64 `json:"min,omitempty"`
	Max     *float64 `json:"max,omitempty"`
	Default any      `json:"default"`
	Help    string   `json:"help,omitempty"`
	// NotAbove names a field this value must not exceed (warning <= critical).
	NotAbove string `json:"not_above,omitempty"`
}

func f64(v float64) *float64 { return &v }

func num(key, label, unit string, def, min, max float64, notAbove string) ThresholdField {
	return ThresholdField{Key: key, Label: label, Type: "number", Unit: unit, Default: def, Min: f64(min), Max: f64(max), NotAbove: notAbove}
}

func integer(key, label, unit string, def, min, max float64, notAbove string) ThresholdField {
	return ThresholdField{Key: key, Label: label, Type: "integer", Unit: unit, Default: def, Min: f64(min), Max: f64(max), NotAbove: notAbove}
}

func boolean(key, label string, def bool, help string) ThresholdField {
	return ThresholdField{Key: key, Label: label, Type: "boolean", Default: def, Help: help}
}

// Thresholds are the effective (defaults merged) values for one robot.
type Thresholds map[string]any

func (t Thresholds) Num(key string) float64 {
	switch v := t[key].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case json.Number:
		f, _ := v.Float64()
		return f
	}
	return 0
}

func (t Thresholds) Int(key string) int { return int(t.Num(key)) }

func (t Thresholds) Bool(key string) bool {
	b, _ := t[key].(bool)
	return b
}

// DefaultThresholds returns the schema defaults.
func DefaultThresholds(schema []ThresholdField) Thresholds {
	out := Thresholds{}
	for _, f := range schema {
		out[f.Key] = f.Default
	}
	return out
}

// MergeThresholds overlays saved values on the defaults. Unknown keys and
// values of the wrong type are dropped, so a schema change never breaks a
// stored config; use ValidateThresholds to reject bad input on save.
func MergeThresholds(schema []ThresholdField, saved map[string]any) Thresholds {
	out := DefaultThresholds(schema)
	for _, f := range schema {
		v, ok := saved[f.Key]
		if !ok {
			continue
		}
		if cv, err := coerce(f, v); err == nil {
			out[f.Key] = cv
		}
	}
	return out
}

// ValidateThresholds checks user input against the schema and returns the
// merged result. Every problem is reported in pt-BR.
func ValidateThresholds(schema []ThresholdField, input map[string]any) (Thresholds, error) {
	byKey := map[string]ThresholdField{}
	for _, f := range schema {
		byKey[f.Key] = f
	}
	keys := make([]string, 0, len(input))
	for k := range input {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := DefaultThresholds(schema)
	for _, k := range keys {
		f, ok := byKey[k]
		if !ok {
			return nil, fmt.Errorf("limite desconhecido %q", k)
		}
		v, err := coerce(f, input[k])
		if err != nil {
			return nil, err
		}
		out[k] = v
	}
	for _, f := range schema {
		if f.NotAbove == "" {
			continue
		}
		if out.Num(f.Key) > out.Num(f.NotAbove) {
			return nil, fmt.Errorf("%q (%v) não pode ser maior que %q (%v)", f.Label, out[f.Key], byKey[f.NotAbove].Label, out[f.NotAbove])
		}
	}
	return out, nil
}

func coerce(f ThresholdField, v any) (any, error) {
	switch f.Type {
	case "boolean":
		b, ok := v.(bool)
		if !ok {
			return nil, fmt.Errorf("%q deve ser verdadeiro ou falso", f.Label)
		}
		return b, nil
	case "number", "integer":
		var x float64
		switch n := v.(type) {
		case float64:
			x = n
		case int:
			x = float64(n)
		case json.Number:
			var err error
			if x, err = n.Float64(); err != nil {
				return nil, fmt.Errorf("%q deve ser numérico", f.Label)
			}
		default:
			return nil, fmt.Errorf("%q deve ser numérico", f.Label)
		}
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return nil, fmt.Errorf("%q deve ser numérico", f.Label)
		}
		if f.Type == "integer" && x != math.Trunc(x) {
			return nil, fmt.Errorf("%q deve ser um número inteiro", f.Label)
		}
		if f.Min != nil && x < *f.Min {
			return nil, fmt.Errorf("%q deve ser no mínimo %v", f.Label, *f.Min)
		}
		if f.Max != nil && x > *f.Max {
			return nil, fmt.Errorf("%q deve ser no máximo %v", f.Label, *f.Max)
		}
		return x, nil
	}
	return nil, fmt.Errorf("tipo de limite inválido para %q", f.Key)
}
