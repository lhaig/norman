package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// keyKind says how a config value is validated.
type keyKind int

const (
	kindFree    keyKind = iota // any non-empty value
	kindPosInt                 // positive integer
	kindEnum                   // one of Allowed
	kindProject                // project-specific: required, no default
)

// keySpec is one row of the "Canonical config schema" table in
// norman/references/maintenance.md, which is the source of truth.
type keySpec struct {
	Section string
	Key     string
	Default string
	Kind    keyKind
	Allowed []string
	Comment string // one-line description written next to an added key
}

// schema lists every known key in file order. Project keys have no default.
var schema = []keySpec{
	{"Session Limits", "max_tasks_per_session", "15", kindPosInt, nil, "positive integer - tasks per session before stopping"},
	{"Session Limits", "warn_at_tasks", "12", kindPosInt, nil, "positive integer below max_tasks_per_session - warn at this count"},
	{"Project", "name", "", kindProject, nil, ""},
	{"Project", "repo", "", kindProject, nil, ""},
	{"Project", "created", "", kindProject, nil, ""},
	{"Commands (auto-detect from project)", "build", "", kindProject, nil, ""},
	{"Commands (auto-detect from project)", "test", "", kindProject, nil, ""},
	{"Commands (auto-detect from project)", "lint", "", kindProject, nil, ""},
	{"Subagent Defaults", "default_subagent", "general-purpose", kindFree, nil, "any valid subagent type"},
	{"Model Strategy", "advisor_mode", "always", kindEnum, []string{"always", "auto", "never"}, "always | auto | never - controls advisory review"},
	{"Model Strategy", "advisor_model", "opus", kindFree, nil, "any valid model"},
	{"Model Strategy", "default_model", "sonnet", kindFree, nil, "any valid model"},
	{"Model Strategy", "quick_model", "haiku", kindFree, nil, "any valid model"},
	{"Model Strategy", "progress_compress_after", "10", kindPosInt, nil, "positive integer - compress progress.md after this many entries"},
	{"Model Strategy", "verify_rigor", "single", kindEnum, []string{"single", "adversarial"}, "single | adversarial - Mode 5 verification depth"},
	{"Model Strategy", "security_max_reqs_per_prd", "8", kindPosInt, nil, "positive integer - Mode 10 requirements verified per PRD; extras are logged"},
	{"Cleanup", "sweep_mode", "offer", kindEnum, []string{"off", "offer", "auto"}, "off | offer | auto - post-phase sweep (Mode 9)"},
}

func specFor(key string) (keySpec, bool) {
	for _, s := range schema {
		if s.Key == key {
			return s, true
		}
	}
	return keySpec{}, false
}

// ConfigEntry is one "key: value" line of prds/config.md.
type ConfigEntry struct {
	Section string
	Key     string
	Value   string
	Comment string // text after "#", without the marker; informational

	marker string // "- " or "* " when written as a list item, else ""
	tail   string // original text from the whitespace before "#" to end of line
	raw    string // line text as it will be written
}

type configLine struct {
	text     string
	entry    *ConfigEntry // non-nil for key: value lines
	freeText bool         // note, prose or code block kept as written
}

// Config is the parsed prds/config.md. Every source line is kept (title,
// section headings, comment lines, blank lines), so an unchanged config
// writes back byte for byte and Set rewrites only the line it changes.
type Config struct {
	lines        []configLine
	finalNewline bool
}

// configKeyRe is the shape of a config key. A line whose text before the
// first colon is anything else (prose such as "Run make check before pushing:")
// is free text.
var configKeyRe = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_.-]*$`)

// ParseConfig parses the contents of prds/config.md. A line is a section
// heading ("## Name"), a comment or title (starts with "#"), blank, a
// "key: value" entry, or free text. An entry starts at the beginning of the
// line, optionally as a list item ("- key: value"), and may carry a trailing
// " # comment"; the comment starts at the first " #" after the colon, so a
// value that itself contains " #" is cut there, and "a#b" is left whole.
// Free text is every other line: notes, indented lines and code blocks
// (between ``` or ~~~ fences). It is kept as written and never read as keys,
// so older configs with notes still parse and upgrade.
func ParseConfig(data []byte) *Config {
	c := &Config{}
	srcLines, final := splitLines(data)
	c.finalNewline = final
	section := ""
	fenced := false
	for _, text := range srcLines {
		line := strings.TrimSpace(text)
		cl := configLine{text: text}
		switch {
		case strings.HasPrefix(line, "```"), strings.HasPrefix(line, "~~~"):
			fenced = !fenced
			cl.freeText = true
		case fenced:
			cl.freeText = true
		case strings.HasPrefix(line, "## "):
			section = strings.TrimSpace(strings.TrimPrefix(line, "## "))
		case line == "", strings.HasPrefix(line, "#"):
			// Title, comment or blank line: kept verbatim.
		default:
			cl.entry = parseConfigEntry(text, section)
			cl.freeText = cl.entry == nil
		}
		c.lines = append(c.lines, cl)
	}
	return c
}

// parseConfigEntry reads text as "key: value" or "- key: value", or returns
// nil when it is free text.
func parseConfigEntry(text, section string) *ConfigEntry {
	marker := ""
	body := text
	if strings.HasPrefix(body, "- ") || strings.HasPrefix(body, "* ") {
		marker, body = body[:2], body[2:]
	}
	key, rest, ok := strings.Cut(body, ":")
	key = strings.TrimRight(key, " \t") // "key : value" is still a key
	if !ok || !configKeyRe.MatchString(key) {
		return nil
	}
	e := &ConfigEntry{Section: section, Key: key, marker: marker, raw: text}
	e.Value, e.Comment, e.tail = splitComment(rest)
	return e
}

// TextLines returns the 1-based line numbers of free-text lines as ranges
// ("3", "11-16"), for reporting. It is never nil.
func (c *Config) TextLines() []string {
	out := []string{}
	for i := 0; i < len(c.lines); i++ {
		if !c.lines[i].freeText {
			continue
		}
		j := i
		for j+1 < len(c.lines) && c.lines[j+1].freeText {
			j++
		}
		if j == i {
			out = append(out, strconv.Itoa(i+1))
		} else {
			out = append(out, fmt.Sprintf("%d-%d", i+1, j+1))
		}
		i = j
	}
	return out
}

// splitComment separates a trailing " # comment" from the text after a colon.
// tail is the original bytes from the end of the value to the end of the line.
func splitComment(rest string) (value, comment, tail string) {
	i := strings.Index(rest, " #")
	if i < 0 {
		return strings.TrimSpace(rest), "", ""
	}
	value = strings.TrimSpace(rest[:i])
	tail = rest[len(strings.TrimRight(rest[:i], " \t")):]
	return value, strings.TrimSpace(rest[i+2:]), tail
}

// Entries returns the key: value entries in file order.
func (c *Config) Entries() []*ConfigEntry {
	var out []*ConfigEntry
	for _, l := range c.lines {
		if l.entry != nil {
			out = append(out, l.entry)
		}
	}
	return out
}

// Get returns the value written for key (the first one if repeated) and
// whether the key is present. It does not apply defaults.
func (c *Config) Get(key string) (string, bool) {
	for _, e := range c.Entries() {
		if e.Key == key {
			return e.Value, true
		}
	}
	return "", false
}

// String returns the value for key, or the canonical default when the key is
// missing. Keys with no default (project keys) return "".
func (c *Config) String(key string) string {
	if v, ok := c.Get(key); ok {
		return v
	}
	s, _ := specFor(key)
	return s.Default
}

// Int returns key as an integer. A missing or non-numeric value falls back to
// the canonical default.
func (c *Config) Int(key string) int {
	if n, err := strconv.Atoi(c.String(key)); err == nil {
		return n
	}
	s, _ := specFor(key)
	n, _ := strconv.Atoi(s.Default)
	return n
}

// Set updates key in place when it exists, rewriting only that line and
// keeping its trailing comment. Otherwise it adds "key: value" after the last
// line of section, or at the end of the file under a new "## section".
func (c *Config) Set(section, key, value string) {
	c.set(section, key, value, "")
}

// AddWithComment is Set for a key that may be new: when the key is absent it
// is added as "key: value  # comment". An existing key is updated exactly as
// Set does and its own trailing comment is kept.
func (c *Config) AddWithComment(section, key, value, comment string) {
	c.set(section, key, value, comment)
}

func (c *Config) set(section, key, value, comment string) {
	for _, e := range c.Entries() {
		if e.Key == key {
			e.Value = value
			e.raw = e.marker + key + ": " + value + e.tail
			return
		}
	}
	e := &ConfigEntry{Section: section, Key: key, Value: value, Comment: comment}
	e.raw = key + ": " + value
	if comment != "" {
		e.tail = "  # " + comment
		e.raw += e.tail
	}
	nl := configLine{text: e.raw, entry: e}

	if at := c.insertPoint(section); at >= 0 {
		c.lines = slices.Insert(c.lines, at, nl)
		return
	}
	if len(c.lines) > 0 && c.lines[len(c.lines)-1].text != "" {
		c.lines = append(c.lines, configLine{})
	}
	c.lines = append(c.lines, configLine{text: "## " + section}, nl)
	c.finalNewline = true
}

// insertPoint returns the line index at which a new key of section goes, or -1
// when the section heading does not exist. A section with entries takes the
// key after its last entry; a section with a heading but no entries takes it
// after the last non-blank line of that section. Section names match exactly.
func (c *Config) insertPoint(section string) int {
	last := -1 // index of the last entry line in section
	for i, l := range c.lines {
		if l.entry != nil && l.entry.Section == section {
			last = i
		}
	}
	if last >= 0 {
		return last + 1
	}
	head := -1
	for i, l := range c.lines {
		t := strings.TrimSpace(l.text)
		if l.entry == nil && !l.freeText && strings.HasPrefix(t, "## ") && strings.TrimSpace(strings.TrimPrefix(t, "## ")) == section {
			head = i
			break
		}
	}
	if head < 0 {
		return -1
	}
	at := head + 1
	for i := head + 1; i < len(c.lines); i++ {
		t := strings.TrimSpace(c.lines[i].text)
		if !c.lines[i].freeText && strings.HasPrefix(t, "## ") {
			break
		}
		if t != "" {
			at = i + 1
		}
	}
	return at
}

// Bytes renders the config. Unchanged lines are emitted exactly as read.
func (c *Config) Bytes() []byte {
	out := make([]string, len(c.lines))
	for i, l := range c.lines {
		if l.entry != nil {
			out[i] = l.entry.raw
		} else {
			out[i] = l.text
		}
	}
	return joinLines(out, c.finalNewline)
}

// Issue is one problem found by Validate.
type Issue struct {
	Key    string
	Value  string
	Reason string
}

// Report is the result of checking a config against the canonical schema.
type Report struct {
	Missing []string // schema keys absent (project keys included)
	Invalid []Issue  // present but outside the allowed values
	Unknown []string // present but not in the schema
}

// OK reports whether the config has nothing to fix.
func (r Report) OK() bool {
	return len(r.Missing) == 0 && len(r.Invalid) == 0 && len(r.Unknown) == 0
}

// Validate checks c against the schema in maintenance.md. warn_at_tasks must
// be lower than max_tasks_per_session (using defaults for absent keys).
func (c *Config) Validate() Report {
	var r Report
	known := make(map[string]bool, len(schema))
	for _, s := range schema {
		known[s.Key] = true
		v, ok := c.Get(s.Key)
		if !ok || (s.Kind == kindProject && v == "") {
			r.Missing = append(r.Missing, s.Key)
			continue
		}
		if reason := checkValue(s, v); reason != "" {
			r.Invalid = append(r.Invalid, Issue{s.Key, v, reason})
		}
	}
	if v, ok := c.Get("warn_at_tasks"); ok && isPosInt(v) && c.Int("warn_at_tasks") >= c.Int("max_tasks_per_session") {
		r.Invalid = append(r.Invalid, Issue{"warn_at_tasks", v, "must be less than max_tasks_per_session"})
	}
	for _, e := range c.Entries() {
		if !known[e.Key] && !slices.Contains(r.Unknown, e.Key) {
			r.Unknown = append(r.Unknown, e.Key)
		}
	}
	return r
}

func isPosInt(v string) bool {
	n, err := strconv.Atoi(v)
	return err == nil && n > 0
}

func checkValue(s keySpec, v string) string {
	switch s.Kind {
	case kindPosInt:
		if !isPosInt(v) {
			return "must be a positive integer"
		}
	case kindEnum:
		if !slices.Contains(s.Allowed, v) {
			return "must be one of " + strings.Join(s.Allowed, " | ")
		}
	case kindFree:
		if v == "" {
			return "must not be empty"
		}
	}
	return ""
}

// DefaultConfig returns the canonical default for every schema key that has
// one. Project keys (name, repo, created, build, test, lint) have none.
func DefaultConfig() map[string]string {
	out := make(map[string]string)
	for _, s := range schema {
		if s.Kind != kindProject {
			out[s.Key] = s.Default
		}
	}
	return out
}
