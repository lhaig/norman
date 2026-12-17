package main

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// StatusKind is the state word at the start of a task's Status cell.
type StatusKind int

// Status kinds. StatusUnknown covers any cell that does not start with one of
// the documented words.
const (
	StatusUnknown StatusKind = iota
	StatusTodo
	StatusActive
	StatusDone
	StatusBlocked
	StatusPartial
)

var statusNames = map[StatusKind]string{
	StatusUnknown: "UNKNOWN",
	StatusTodo:    "TODO",
	StatusActive:  "ACTIVE",
	StatusDone:    "DONE",
	StatusBlocked: "BLOCKED",
	StatusPartial: "PARTIAL",
}

func (k StatusKind) String() string { return statusNames[k] }

var (
	phaseHeadingRe     = regexp.MustCompile(`^## Phase ([0-9]+): (.+)$`)
	collapsedHeadingRe = regexp.MustCompile(`^(.+?) — ([0-9]+) tasks? completed ([0-9]{4}-[0-9]{2}-[0-9]{2}) \(see \[TASKS-archive\.md\]\(TASKS-archive\.md\)\)$`)
	separatorCellRe    = regexp.MustCompile(`^:?-+:?$`)
	prdLinkRe          = regexp.MustCompile(`^\[([^\]]*)\]\(([^)]*)\)$`)
	statusDateRe       = regexp.MustCompile(`\(([0-9]{4}-[0-9]{2}-[0-9]{2})\)`)
	needsRe            = regexp.MustCompile(`needs:\s*[0-9]+\.[0-9]+(?:\s*,\s*[0-9]+\.[0-9]+)*`)
	taskIDRe           = regexp.MustCompile(`[0-9]+\.[0-9]+`)
)

// Row is one task row of a phase table. Task and Notes are unescaped ("\|"
// becomes "|"). Status is the verbatim cell, for example "DONE (2026-03-29)".
type Row struct {
	ID         string
	Phase      int // number of the phase the row sits in
	Task       string
	PRD        string // verbatim PRD cell
	PRDText    string // link text, when the PRD cell is a markdown link
	PRDPath    string // link target, when the PRD cell is a markdown link
	Status     string
	Kind       StatusKind
	StatusDate string // YYYY-MM-DD from "DONE (date)", else empty
	Notes      string
	Needs      []string // task ids from "needs: 1.1, 1.4" in Notes

	cells [5]string // raw (still escaped) trimmed cells
	raw   string    // line text as it will be written
}

// SetStatus replaces the Status cell and rewrites this row's line. Only this
// line changes in the output; the row is re-rendered in the canonical
// "| a | b | c | d | e |" spacing.
func (r *Row) SetStatus(status string) {
	r.cells[3] = escapeCell(status)
	r.refresh()
}

// SetNotes replaces the Notes cell and rewrites this row's line.
func (r *Row) SetNotes(notes string) {
	r.cells[4] = escapeCell(notes)
	r.refresh()
}

func (r *Row) refresh() {
	r.raw = "| " + strings.Join(r.cells[:], " | ") + " |"
	r.derive()
}

// derive fills the parsed fields from cells.
func (r *Row) derive() {
	r.ID = unescapeCell(r.cells[0])
	r.Task = unescapeCell(r.cells[1])
	r.PRD = unescapeCell(r.cells[2])
	r.Status = unescapeCell(r.cells[3])
	r.Notes = unescapeCell(r.cells[4])
	r.PRDText, r.PRDPath = "", ""
	if m := prdLinkRe.FindStringSubmatch(r.PRD); m != nil {
		r.PRDText, r.PRDPath = m[1], m[2]
	}
	r.Kind = parseStatusKind(r.Status)
	r.StatusDate = ""
	if m := statusDateRe.FindStringSubmatch(r.Status); m != nil {
		r.StatusDate = m[1]
	}
	r.Needs = nil
	if m := needsRe.FindString(r.Notes); m != "" {
		r.Needs = taskIDRe.FindAllString(m, -1)
	}
}

func parseStatusKind(status string) StatusKind {
	word, _, _ := strings.Cut(strings.TrimSpace(status), " ")
	for k, name := range statusNames {
		if k != StatusUnknown && word == name {
			return k
		}
	}
	return StatusUnknown
}

// Phase is a "## Phase N: Name" section. A collapsed phase has no rows in this
// file; its rows live in TASKS-archive.md.
type Phase struct {
	Number         int
	Name           string
	Collapsed      bool
	CollapsedCount int    // task count from a collapsed heading
	CollapsedDate  string // completion date from a collapsed heading
	Rows           []*Row
}

type taskLine struct {
	text string
	row  *Row // non-nil for task rows; the row's raw text wins over text
}

// TaskFile is a parsed prds/TASKS.md or prds/TASKS-archive.md. Both files use
// the same layout. Every source line is kept, so writing an unchanged file
// reproduces it byte for byte and a changed row alters only its own line.
type TaskFile struct {
	Phases []*Phase

	lines        []taskLine
	finalNewline bool
}

// ParseTasks parses the contents of prds/TASKS.md or prds/TASKS-archive.md.
// Table rows without exactly five cells are an error, so a malformed file is
// rejected before anything can be written back.
func ParseTasks(data []byte) (*TaskFile, error) {
	f := &TaskFile{}
	srcLines, final := splitLines(data)
	f.finalNewline = final
	var cur *Phase
	for i, text := range srcLines {
		line := strings.TrimSpace(text)
		tl := taskLine{text: text}
		if m := phaseHeadingRe.FindStringSubmatch(line); m != nil {
			n, err := strconv.Atoi(m[1])
			if err != nil {
				return nil, fmt.Errorf("tasks file line %d: bad phase number: %w", i+1, err)
			}
			cur = &Phase{Number: n, Name: m[2]}
			if c := collapsedHeadingRe.FindStringSubmatch(m[2]); c != nil {
				cur.Name = c[1]
				cur.Collapsed = true
				cur.CollapsedCount, _ = strconv.Atoi(c[2])
				cur.CollapsedDate = c[3]
			}
			f.Phases = append(f.Phases, cur)
		} else if cur != nil && strings.HasPrefix(line, "|") {
			cells := splitRow(line)
			if !isTableMarkup(cells) {
				if len(cells) != 5 {
					return nil, fmt.Errorf("tasks file line %d: expected 5 table cells, got %d", i+1, len(cells))
				}
				r := &Row{Phase: cur.Number, raw: text}
				copy(r.cells[:], cells)
				r.derive()
				cur.Rows = append(cur.Rows, r)
				tl.row = r
			}
		}
		f.lines = append(f.lines, tl)
	}
	return f, nil
}

// Bytes renders the file. Unchanged lines are emitted exactly as read.
func (f *TaskFile) Bytes() []byte {
	out := make([]string, len(f.lines))
	for i, l := range f.lines {
		if l.row != nil {
			out[i] = l.row.raw
		} else {
			out[i] = l.text
		}
	}
	return joinLines(out, f.finalNewline)
}

// Row returns the row with the given id in this file.
func (f *TaskFile) Row(id string) *Row {
	for _, p := range f.Phases {
		for _, r := range p.Rows {
			if r.ID == id {
				return r
			}
		}
	}
	return nil
}

// FindTask looks id up in files in order (normally TASKS.md, then the
// archive). It returns the row and the index of the file that holds it.
func FindTask(id string, files ...*TaskFile) (*Row, int, bool) {
	for i, f := range files {
		if f == nil {
			continue
		}
		if r := f.Row(id); r != nil {
			return r, i, true
		}
	}
	return nil, -1, false
}

// isTableMarkup reports whether cells are the header or separator row of a
// phase table.
func isTableMarkup(cells []string) bool {
	if len(cells) > 0 && cells[0] == "#" {
		return true
	}
	for _, c := range cells {
		if !separatorCellRe.MatchString(c) {
			return false
		}
	}
	return len(cells) > 0
}

// splitRow splits a markdown table row into trimmed cells. A "\|" inside a
// cell is kept as-is (still escaped) and does not end the cell.
func splitRow(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	if strings.HasSuffix(line, "|") && !strings.HasSuffix(line, `\|`) {
		line = line[:len(line)-1]
	}
	var cells []string
	start := 0
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line) && line[i+1] == '|':
			i++
		case line[i] == '|':
			cells = append(cells, strings.TrimSpace(line[start:i]))
			start = i + 1
		}
	}
	return append(cells, strings.TrimSpace(line[start:]))
}

func escapeCell(s string) string   { return strings.ReplaceAll(unescapeCell(s), "|", `\|`) }
func unescapeCell(s string) string { return strings.ReplaceAll(s, `\|`, "|") }

// SetPRD rewrites the PRD cell as a markdown link and rewrites this row's
// line.
func (r *Row) SetPRD(text, path string) {
	r.cells[2] = escapeCell("[" + text + "](" + path + ")")
	r.refresh()
}

// RowsLinking returns every row, in file order, whose PRD link points at path.
// Both sides are compared as slash paths after path.Clean.
func (f *TaskFile) RowsLinking(p string) []*Row {
	want := path.Clean(filepath.ToSlash(p))
	var rows []*Row
	for _, p := range f.Phases {
		for _, r := range p.Rows {
			if r.PRDPath != "" && path.Clean(filepath.ToSlash(r.PRDPath)) == want {
				rows = append(rows, r)
			}
		}
	}
	return rows
}
