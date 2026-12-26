// Package model loads and validates domain definitions. A domain (customer,
// supplier, ...) is configuration, not code.
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"slices"
)

type Attribute struct {
	Name         string `json:"name"`
	Label        string `json:"label"`
	Normalizer   string `json:"normalizer"`
	Required     bool   `json:"required,omitempty"`
	Survivorship string `json:"survivorship"`
}

type Rule struct {
	Attribute  string  `json:"attribute"`
	Comparator string  `json:"comparator"`
	Weight     float64 `json:"weight"`
}

// Matching holds the match policy. A pair needs both a high enough score and
// enough evidence: the min weights say how much total rule weight must be
// present on both records before the score counts.
type Matching struct {
	Blocking        []string `json:"blocking"`
	Rules           []Rule   `json:"rules"`
	AutoThreshold   float64  `json:"auto_threshold"`
	AutoMinWeight   float64  `json:"auto_min_weight"`
	ReviewThreshold float64  `json:"review_threshold"`
	ReviewMinWeight float64  `json:"review_min_weight"`
}

type Model struct {
	Name           string      `json:"name"`
	Label          string      `json:"label"`
	CountryCode    string      `json:"country_code"`
	Attributes     []Attribute `json:"attributes"`
	SourcePriority []string    `json:"source_priority"`
	Matching       Matching    `json:"matching"`
}

func (m *Model) Attribute(name string) (Attribute, bool) {
	i := slices.IndexFunc(m.Attributes, func(a Attribute) bool { return a.Name == name })
	if i < 0 {
		return Attribute{}, false
	}
	return m.Attributes[i], true
}

// Check reports whether attrs is a valid record for this model.
func (m *Model) Check(attrs map[string]string) error {
	for name := range attrs {
		if _, ok := m.Attribute(name); !ok {
			return fmt.Errorf("unknown attribute %q", name)
		}
	}
	for _, a := range m.Attributes {
		if a.Required && attrs[a.Name] == "" {
			return fmt.Errorf("attribute %q is required", a.Name)
		}
	}
	return nil
}

func (m *Model) validate() error {
	if m.Name == "" || len(m.Attributes) == 0 {
		return errors.New("name and attributes are required")
	}
	for _, a := range m.Attributes {
		if !slices.Contains([]string{"text", "name", "email", "phone"}, a.Normalizer) {
			return fmt.Errorf("attribute %q: unknown normalizer %q", a.Name, a.Normalizer)
		}
		if a.Survivorship != "most_recent" && a.Survivorship != "source_priority" {
			return fmt.Errorf("attribute %q: unknown survivorship %q", a.Name, a.Survivorship)
		}
	}
	for _, b := range m.Matching.Blocking {
		if _, ok := m.Attribute(b); !ok {
			return fmt.Errorf("blocking: unknown attribute %q", b)
		}
	}
	for _, r := range m.Matching.Rules {
		if _, ok := m.Attribute(r.Attribute); !ok {
			return fmt.Errorf("rule: unknown attribute %q", r.Attribute)
		}
		if r.Comparator != "exact" && r.Comparator != "jaro_winkler" {
			return fmt.Errorf("rule %q: unknown comparator %q", r.Attribute, r.Comparator)
		}
		if r.Weight <= 0 {
			return fmt.Errorf("rule %q: weight must be positive", r.Attribute)
		}
	}
	if m.Matching.ReviewThreshold > m.Matching.AutoThreshold {
		return errors.New("review_threshold must not exceed auto_threshold")
	}
	return nil
}

// Load reads every *.json model in fsys, keyed by model name.
func Load(fsys fs.FS) (map[string]*Model, error) {
	files, err := fs.Glob(fsys, "*.json")
	if err != nil {
		return nil, err
	}
	out := make(map[string]*Model, len(files))
	for _, f := range files {
		raw, err := fs.ReadFile(fsys, f)
		if err != nil {
			return nil, err
		}
		var m Model
		if err := json.Unmarshal(raw, &m); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if err := m.validate(); err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if _, dup := out[m.Name]; dup {
			return nil, fmt.Errorf("%s: duplicate model %q", f, m.Name)
		}
		out[m.Name] = &m
	}
	if len(out) == 0 {
		return nil, errors.New("no models found")
	}
	return out, nil
}
