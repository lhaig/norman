package main

import (
	"regexp"
	"strings"
)

// statusMapping sends a family of older status words to a canonical one.
// prefix is matched case-insensitively at the start of the status text and
// must end at a word boundary, so "SPLIT" matches "SPLIT into 3.1" but not
// "SPLITTING".
type statusMapping struct {
	prefix string
	to     string
}

var statusMappings = []statusMapping{
	// closed without doing the work
	{"SUPERSEDED", "DONE"}, {"CLOSED", "DONE"}, {"CANCELLED", "DONE"}, {"CANCELED", "DONE"},
	{"WONTFIX", "DONE"}, {"WON'T FIX", "DONE"}, {"WONT FIX", "DONE"}, {"WON'T DO", "DONE"},
	{"FOLDED", "DONE"}, {"MOVED", "DONE"}, {"SPLIT", "DONE"}, {"RESOLVED", "DONE"},
	// partly done
	{"CODE DONE", "PARTIAL"}, {"SERVER DONE", "PARTIAL"}, {"PARTLY DONE", "PARTIAL"}, {"APP SIDE DONE", "PARTIAL"},
	// on hold
	{"PARKED", "BLOCKED"}, {"DEFERRED", "BLOCKED"}, {"BACKLOG", "BLOCKED"}, {"TODO-CONDITIONAL", "BLOCKED"},
	{"DRAFTED", "BLOCKED"}, {"NOT PLANNED", "BLOCKED"},
}

var (
	bareDateRe      = regexp.MustCompile(`[0-9]{4}-[0-9]{2}-[0-9]{2}`)
	leadingBareDate = regexp.MustCompile(`^([0-9]{4}-[0-9]{2}-[0-9]{2})(?:[^0-9-]|$)`)
	canonicalWords  = map[string]bool{"TODO": true, "ACTIVE": true, "BLOCKED": true, "PARTIAL": true, "DONE": true}
)

// mapStatus maps one Status cell (unescaped) to the canonical form. ok is
// false when the value is neither canonical nor in statusMappings; the caller
// then lists it for a decision. changed is false when the cell is left as it
// is (and then next equals the trimmed input).
func mapStatus(orig string) (next string, changed, ok bool) {
	s := strings.TrimSpace(orig)
	if s == "" {
		return "", false, false
	}
	n := 0
	for n < len(s) && (s[n]|0x20 >= 'a' && s[n]|0x20 <= 'z') {
		n++
	}
	word, rest := s[:n], s[n:]
	up := strings.ToUpper(word)
	if canonicalWords[up] && (rest == "" || rest[0] == ' ' || strings.ContainsRune(",.:", rune(rest[0]))) {
		next = canonicalForm(up, rest)
		return next, next != s, true
	}
	norm := strings.NewReplacer("\u2019", "'", "\u2018", "'").Replace(strings.ToUpper(s))
	for _, m := range statusMappings {
		if !strings.HasPrefix(norm, m.prefix) {
			continue
		}
		if tail := norm[len(m.prefix):]; tail != "" && isWordByte(tail[0]) {
			continue
		}
		next = m.to
		if m.to == "DONE" {
			next = doneWithDate(s)
		}
		return next, next != s, true
	}
	return s, false, false
}

// canonicalForm normalises a status that starts with a canonical word. rest is
// what follows the word.
func canonicalForm(up, rest string) string {
	punct := rest != "" && rest[0] != ' '
	if punct {
		// "DONE, extra", "PARTIAL: extra": the word alone; the original text
		// is kept in Notes by the caller.
		if up == "DONE" {
			return doneWithDate(rest)
		}
		return up
	}
	if up == "DONE" {
		if m := leadingBareDate.FindStringSubmatch(strings.TrimSpace(rest)); m != nil {
			tail := strings.TrimSpace(rest)[len(m[1]):]
			return "DONE (" + m[1] + ")" + tail
		}
	}
	return up + rest
}

// doneWithDate returns "DONE (date)" when text holds a YYYY-MM-DD date, else
// "DONE".
func doneWithDate(text string) string {
	if d := bareDateRe.FindString(text); d != "" {
		return "DONE (" + d + ")"
	}
	return "DONE"
}

func isWordByte(c byte) bool {
	return c >= '0' && c <= '9' || c|0x20 >= 'a' && c|0x20 <= 'z'
}
