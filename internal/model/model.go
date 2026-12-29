// Package model loads and validates domain definitions. A domain (customer,
// supplier, ...) is configuration, not code.
package model

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode/utf8"
)

// Labels gives a label in other languages, such as {"vi": "Khách hàng"}.
type Labels map[string]string

type Attribute struct {
	Name         string `json:"name"`
	Label        string `json:"label"`
	Labels       Labels `json:"labels,omitempty"`
	Normalizer   string `json:"normalizer"`
	Required     bool   `json:"required,omitempty"`
	Survivorship string `json:"survivorship"`

	// Checks. A value that fails one stays on the source record but is not
	// used for matching or for the golden record.
	Format    string   `json:"format,omitempty"` // email, phone or date
	Pattern   string   `json:"pattern,omitempty"`
	MaxLength int      `json:"max_length,omitempty"`
	Allowed   []string `json:"allowed,omitempty"`
	CodeList  string   `json:"code_list,omitempty"`

	// IgnoreWords are dropped before comparing, such as "company limited".
	IgnoreWords []string `json:"ignore_words,omitempty"`

	pattern *regexp.Regexp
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
	// Method is "weighted" (default) or "statistical".
	Method          string   `json:"method,omitempty"`
	Blocking        []string `json:"blocking"`
	TypoBlocking    *Typo    `json:"typo_blocking,omitempty"`
	Rules           []Rule   `json:"rules"`
	AutoThreshold   float64  `json:"auto_threshold"`
	AutoMinWeight   float64  `json:"auto_min_weight"`
	ReviewThreshold float64  `json:"review_threshold"`
	ReviewMinWeight float64  `json:"review_min_weight"`

	Statistical *Statistical `json:"statistical,omitempty"`
}

// Typo finds pairs that share no exact key: same initials in the name plus
// either half of another attribute.
type Typo struct {
	Name string   `json:"name"`
	With []string `json:"with"`
}

// Statistical holds the parameters of a Fellegi-Sunter model.
type Statistical struct {
	// Prior is the chance that two compared records are the same.
	Prior      float64          `json:"prior"`
	Attributes map[string]Level `json:"attributes"`
	Auto       float64          `json:"auto"`   // probability needed to merge
	Review     float64          `json:"review"` // probability needed to ask
}

// Level holds, for exact, close and different values, the chance of seeing that
// outcome for the same thing (M) and for different things (U).
type Level struct {
	M [3]float64 `json:"m"`
	U [3]float64 `json:"u"`
	// Common gives the share of records holding each frequent value, so that
	// agreeing on a common name counts for less.
	Common map[string]float64 `json:"common,omitempty"`
}

type Link struct {
	Name   string `json:"name"`
	Label  string `json:"label"`
	Labels Labels `json:"labels,omitempty"`
	To     string `json:"to"`
}

type Model struct {
	Name           string      `json:"name"`
	Label          string      `json:"label"`
	Labels         Labels      `json:"labels,omitempty"`
	CountryCode    string      `json:"country_code,omitempty"`
	Attributes     []Attribute `json:"attributes"`
	SourcePriority []string    `json:"source_priority"`
	Matching       Matching    `json:"matching"`
	Links          []Link      `json:"links,omitempty"`

	Version int `json:"-"`
}

var (
	namePattern  = regexp.MustCompile(`^[a-z][a-z0-9_]{0,40}$`)
	emailPattern = regexp.MustCompile(`^[^\s@]+@[^\s@]+\.[^\s@]+$`)
)

func (m *Model) Attribute(name string) (*Attribute, bool) {
	i := slices.IndexFunc(m.Attributes, func(a Attribute) bool { return a.Name == name })
	if i < 0 {
		return nil, false
	}
	return &m.Attributes[i], true
}

// Check reports whether attrs may be stored for this model at all.
func (m *Model) Check(attrs map[string]string) error {
	for name, v := range attrs {
		if _, ok := m.Attribute(name); !ok {
			return fmt.Errorf("unknown attribute %q", name)
		}
		if !utf8.ValidString(v) || strings.ContainsRune(v, 0) {
			return fmt.Errorf("attribute %q is not valid text", name)
		}
	}
	for _, a := range m.Attributes {
		if a.Required && strings.TrimSpace(attrs[a.Name]) == "" {
			return fmt.Errorf("attribute %q is required", a.Name)
		}
	}
	return nil
}

// Codes translates a source's code to the standard one.
type Codes interface {
	Translate(list, source, code string) (string, bool)
}

// Clean returns the values fit for matching, and why the others are not.
func (m *Model) Clean(source string, raw map[string]string, codes Codes) (clean, issues map[string]string) {
	clean, issues = make(map[string]string, len(raw)), map[string]string{}
	for i := range m.Attributes {
		a := &m.Attributes[i]
		v := strings.TrimSpace(raw[a.Name])
		if v == "" {
			continue
		}
		if a.CodeList != "" {
			code, ok := codes.Translate(a.CodeList, source, v)
			if !ok {
				issues[a.Name] = "code has no mapping"
				continue
			}
			v = code
		}
		if problem := a.problem(v); problem != "" {
			issues[a.Name] = problem
			continue
		}
		clean[a.Name] = v
	}
	return clean, issues
}

// CheckValue applies an attribute's checks to one value entered by a person.
func (a *Attribute) CheckValue(v string) error {
	if p := a.problem(v); p != "" {
		return errors.New(p)
	}
	return nil
}

func (a *Attribute) problem(v string) string {
	if a.MaxLength > 0 && utf8.RuneCountInString(v) > a.MaxLength {
		return fmt.Sprintf("longer than %d characters", a.MaxLength)
	}
	switch a.Format {
	case "email":
		if !emailPattern.MatchString(v) {
			return "not an email address"
		}
	case "phone":
		digits := 0
		for _, r := range v {
			switch {
			case r >= '0' && r <= '9':
				digits++
			case !strings.ContainsRune("+-(). /", r):
				return "not a phone number"
			}
		}
		if digits < 8 || digits > 17 {
			return "not a phone number"
		}
	case "date":
		if _, err := time.Parse(time.DateOnly, v); err != nil {
			return "not a date such as 2026-01-31"
		}
	}
	if a.pattern != nil && !a.pattern.MatchString(v) {
		return "does not have the expected form"
	}
	if len(a.Allowed) > 0 && !slices.Contains(a.Allowed, v) {
		return "not an allowed value"
	}
	return ""
}

// Parse reads and validates a definition.
func Parse(raw []byte) (*Model, error) {
	var m Model
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	if err := m.Validate(); err != nil {
		return nil, err
	}
	return &m, nil
}

// Validate checks the definition and prepares it for use.
func (m *Model) Validate() error {
	if !namePattern.MatchString(m.Name) || m.Label == "" || len(m.Attributes) == 0 {
		return errors.New("a model needs a name (lowercase letters, digits, _), a label and attributes")
	}
	seen := map[string]bool{}
	for i := range m.Attributes {
		a := &m.Attributes[i]
		if !namePattern.MatchString(a.Name) || a.Label == "" || seen[a.Name] {
			return fmt.Errorf("attribute %q: needs a unique lowercase name and a label", a.Name)
		}
		seen[a.Name] = true
		if !slices.Contains([]string{"text", "name", "email", "phone", "code"}, a.Normalizer) {
			return fmt.Errorf("attribute %q: unknown normalizer %q", a.Name, a.Normalizer)
		}
		if a.Survivorship != "most_recent" && a.Survivorship != "source_priority" {
			return fmt.Errorf("attribute %q: unknown survivorship %q", a.Name, a.Survivorship)
		}
		if !slices.Contains([]string{"", "email", "phone", "date"}, a.Format) {
			return fmt.Errorf("attribute %q: unknown format %q", a.Name, a.Format)
		}
		if a.Pattern != "" {
			p, err := regexp.Compile("^(?:" + a.Pattern + ")$")
			if err != nil {
				return fmt.Errorf("attribute %q: %w", a.Name, err)
			}
			a.pattern = p
		}
	}
	if err := m.Matching.validate(m); err != nil {
		return err
	}
	links := map[string]bool{}
	for _, l := range m.Links {
		if !namePattern.MatchString(l.Name) || l.Label == "" || !namePattern.MatchString(l.To) || links[l.Name] {
			return fmt.Errorf("link %q: needs a unique lowercase name, a label and a target domain", l.Name)
		}
		links[l.Name] = true
	}
	return nil
}

func (g *Matching) validate(m *Model) error {
	known := func(names ...string) error {
		for _, n := range names {
			if _, ok := m.Attribute(n); !ok {
				return fmt.Errorf("matching: unknown attribute %q", n)
			}
		}
		return nil
	}
	if err := known(g.Blocking...); err != nil {
		return err
	}
	if g.TypoBlocking != nil {
		if err := known(append(slices.Clone(g.TypoBlocking.With), g.TypoBlocking.Name)...); err != nil {
			return err
		}
	}
	total := 0.0
	seen := map[string]bool{}
	for _, r := range g.Rules {
		if err := known(r.Attribute); err != nil {
			return err
		}
		if seen[r.Attribute] {
			return fmt.Errorf("matching: two rules for %q", r.Attribute)
		}
		seen[r.Attribute] = true
		if !slices.Contains([]string{"exact", "typo", "jaro_winkler"}, r.Comparator) {
			return fmt.Errorf("rule %q: unknown comparator %q", r.Attribute, r.Comparator)
		}
		if !(r.Weight > 0) {
			return fmt.Errorf("rule %q: weight must be positive", r.Attribute)
		}
		total += r.Weight
	}
	if len(g.Rules) > 0 && (g.AutoThreshold <= 0 || g.ReviewThreshold <= 0) {
		return errors.New("matching: thresholds must be above 0")
	}
	if g.ReviewThreshold > g.AutoThreshold {
		return errors.New("matching: review_threshold must not exceed auto_threshold")
	}
	if g.AutoMinWeight > total+1e-9 {
		return errors.New("matching: auto_min_weight is more than all rules together")
	}
	switch g.Method {
	case "", "weighted":
	case "statistical":
		st := g.Statistical
		if st == nil || st.Prior <= 0 || st.Prior >= 1 || st.Review <= 0 || st.Review > st.Auto || st.Auto > 1 {
			return errors.New("matching: the statistical method needs trained parameters")
		}
		for name, l := range st.Attributes {
			if err := known(name); err != nil {
				return err
			}
			for i := range 3 {
				if !(l.M[i] > 0 && l.M[i] < 1 && l.U[i] > 0 && l.U[i] < 1) {
					return fmt.Errorf("matching: %q has a probability outside 0 to 1", name)
				}
			}
		}
	default:
		return fmt.Errorf("matching: unknown method %q", g.Method)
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
		m, err := Parse(raw)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", f, err)
		}
		if _, dup := out[m.Name]; dup {
			return nil, fmt.Errorf("%s: duplicate model %q", f, m.Name)
		}
		out[m.Name] = m
	}
	if len(out) == 0 {
		return nil, errors.New("no models found")
	}
	return out, nil
}
