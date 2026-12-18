package main

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"slices"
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

// idPattern matches a task id inside a needs list: "1.4", "P.6", "B.47" or
// "NAP-03a". Plain words are not ids, so prose after "needs:" is not read as
// one.
const idPattern = `(?:[A-Za-z]+[.-][0-9]+[a-z]?(?:\.[0-9]+)*|[0-9]+\.[0-9]+)`

var (
	phaseHeadingRe     = regexp.MustCompile(`^## Phase ([0-9]+): (.+)$`)
	collapsedHeadingRe = regexp.MustCompile(`^(.+?) — ([0-9]+) tasks? completed ([0-9]{4}-[0-9]{2}-[0-9]{2})(?:[^0-9].*)?$`)
	separatorCellRe    = regexp.MustCompile(`^:?-+:?$`)
	prdLinkRe          = regexp.MustCompile(`^\[([^\]]*)\]\(([^)]*)\)$`)
	statusDateRe       = regexp.MustCompile(`\(([0-9]{4}-[0-9]{2}-[0-9]{2})\)`)
	needsRe            = regexp.MustCompile(`needs:\s*` + idPattern + `(?:\s*,\s*` + idPattern + `)*`)
	taskIDRe           = regexp.MustCompile(idPattern)
)

// layout maps the columns of one task table, found from its header row.
// An index is -1 when the table has no such column.
type layout struct {
	id, task, prd, needs, status, notes int
	width                               int // number of header columns
}

// newLayout builds a layout from header cells, matching names case
// insensitively. ok is false unless the table has id, task and status
// columns, so any other table is not a task table.
func newLayout(header []string) (l *layout, ok bool) {
	l = &layout{id: -1, task: -1, prd: -1, needs: -1, status: -1, notes: -1, width: len(header)}
	set := func(p *int, i int) {
		if *p < 0 {
			*p = i
		}
	}
	for i, h := range header {
		switch strings.ToLower(strings.TrimSpace(h)) {
		case "#", "id":
			set(&l.id, i)
		case "task":
			set(&l.task, i)
		case "prd":
			set(&l.prd, i)
		case "needs":
			set(&l.needs, i)
		case "status", "state":
			set(&l.status, i)
		case "notes":
			set(&l.notes, i)
		}
	}
	return l, l.id >= 0 && l.task >= 0 && l.status >= 0
}

// Row is one task row of a phase table. Task and Notes are unescaped ("\|"
// becomes "|"). Status is the verbatim cell, for example "DONE (2026-03-29)".
// PRD is empty when the table has no PRD column.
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
	Needs      []string // task ids from the Needs column and "needs: 1.1, 1.4" in Notes

	lay   *layout
	cells []string // raw (still escaped) trimmed cells, one per header column
	raw   string   // line text as it will be written
}

func (r *Row) cell(i int) string {
	if i < 0 || i >= len(r.cells) {
		return ""
	}
	return r.cells[i]
}

func (r *Row) setCell(i int, v string) {
	if i >= 0 && i < len(r.cells) {
		r.cells[i] = v
	}
}

// SetStatus replaces the Status cell and rewrites this row's line. Only this
// line changes in the output; the row is re-rendered in its table's column
// order with "| a | b |" spacing.
func (r *Row) SetStatus(status string) {
	r.setCell(r.lay.status, escapeCell(status))
	r.refresh()
}

// SetNotes replaces the Notes cell and rewrites this row's line. It does
// nothing when the table has no Notes column.
func (r *Row) SetNotes(notes string) {
	if r.lay.notes < 0 {
		return
	}
	r.setCell(r.lay.notes, escapeCell(notes))
	r.refresh()
}

// MarkStarted prepends "Started date; " to the raw Notes cell, replacing an
// earlier leading "Started" segment. The rest of the cell is kept byte for
// byte, so folded pipes are not re-escaped. It does nothing when the table
// has no Notes column.
func (r *Row) MarkStarted(date string) {
	if r.lay.notes < 0 {
		return
	}
	r.setCell(r.lay.notes, startNotes(r.cell(r.lay.notes), date))
	r.refresh()
}

func (r *Row) refresh() {
	for len(r.cells) < r.lay.width {
		r.cells = append(r.cells, "")
	}
	r.raw = "| " + strings.Join(r.cells, " | ") + " |"
	r.derive()
}

// derive fills the parsed fields from cells.
func (r *Row) derive() {
	l := r.lay
	r.ID = unescapeCell(r.cell(l.id))
	r.Task = unescapeCell(r.cell(l.task))
	r.PRD = unescapeCell(r.cell(l.prd))
	r.Status = unescapeCell(r.cell(l.status))
	r.Notes = unescapeCell(r.cell(l.notes))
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
	add := func(id string) {
		if !slices.Contains(r.Needs, id) {
			r.Needs = append(r.Needs, id)
		}
	}
	for _, f := range strings.FieldsFunc(unescapeCell(r.cell(l.needs)), func(c rune) bool {
		return c == ',' || c == ' ' || c == '\t'
	}) {
		// Only real task ids count; "none", "n/a" or "TBD" would otherwise
		// leave the task waiting forever.
		if taskIDRe.FindString(f) == f {
			add(f)
		}
	}
	if m := needsRe.FindString(r.Notes); m != "" {
		for _, id := range taskIDRe.FindAllString(strings.TrimPrefix(m, "needs:"), -1) {
			add(id)
		}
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
	text   string
	row    *Row // non-nil for task rows; the row's raw text wins over text
	fenced bool // inside a ``` or ~~~ code block: never a heading or a row
}

// TaskFile is a parsed prds/TASKS.md or prds/TASKS-archive.md. Both files use
// the same layout. Every source line is kept, so writing an unchanged file
// reproduces it byte for byte and a changed row alters only its own line.
type TaskFile struct {
	Phases []*Phase

	lines        []taskLine
	finalNewline bool

	// Task rows that sit outside any "## Phase N:" heading. They are kept
	// verbatim, are not part of Phases, and no command rewrites them.
	unphasedLines []int // 1-based line numbers
	unphasedIDs   map[string]bool
}

// UnphasedLines returns the 1-based line numbers of task rows that are not
// under a "## Phase N:" heading.
func (f *TaskFile) UnphasedLines() []int { return f.unphasedLines }

// IsUnphased reports whether id names a task row outside any phase.
func (f *TaskFile) IsUnphased(id string) bool { return f.unphasedIDs[id] }

// UnphasedWarning returns a warning for task rows outside any phase, or ""
// when there are none.
func (f *TaskFile) UnphasedWarning() string {
	if len(f.unphasedLines) == 0 {
		return ""
	}
	return fmt.Sprintf("%d task row(s) are outside a '## Phase N:' heading and are ignored (lines %s); run norman-state migrate",
		len(f.unphasedLines), lineRanges(f.unphasedLines))
}

// lineRanges renders ascending line numbers as "21-24, 30".
func lineRanges(lines []int) string {
	var parts []string
	for i := 0; i < len(lines); {
		j := i
		for j+1 < len(lines) && lines[j+1] == lines[j]+1 {
			j++
		}
		if j > i {
			parts = append(parts, fmt.Sprintf("%d-%d", lines[i], lines[j]))
		} else {
			parts = append(parts, strconv.Itoa(lines[i]))
		}
		i = j + 1
	}
	return strings.Join(parts, ", ")
}

// ParseTasks parses the contents of prds/TASKS.md or prds/TASKS-archive.md.
//
// A table is a run of "|" lines whose first line is the header. Columns are
// found by header name (see newLayout); a table without id, task and status
// columns is kept verbatim and ignored. A task row under a "## Phase N:"
// heading with more cells than header columns is accepted when Notes is the
// last column (the extra cells are folded into Notes); otherwise it is an
// error naming the line. Fewer cells leave the trailing cells empty. Task
// rows outside a phase are recorded for a warning and never edited.
func ParseTasks(data []byte) (*TaskFile, error) {
	f := &TaskFile{unphasedIDs: map[string]bool{}}
	srcLines, final := splitLines(data)
	f.finalNewline = final
	var (
		cur    *Phase
		sc     tableScan
		fullNm = map[*Phase]string{}
	)
	for i, text := range srcLines {
		line := strings.TrimSpace(text)
		kind, cells, starts, end := sc.next(text)
		tl := taskLine{text: text, fenced: kind == scanFenced}
		switch kind {
		case scanRow:
			if n := sc.lay.notes; sc.spanPipes && n == sc.lay.width-1 {
				// A last-column Notes cell keeps its pipes as written, as a
				// folded one does; only the cells before it are re-read.
				cells[n] = strings.TrimSpace(line[starts[n]:end])
			}
			row, err := f.taskRow(i+1, text, line, cells, starts, end, sc.lay, cur)
			if err != nil {
				return nil, err
			}
			if row != nil {
				tl.row = row
				cur.Rows = append(cur.Rows, row)
			}
		case scanText:
			switch {
			case phaseHeadingRe.MatchString(line):
				m := phaseHeadingRe.FindStringSubmatch(line)
				n, err := strconv.Atoi(m[1])
				if err != nil {
					return nil, fmt.Errorf("tasks file line %d: bad phase number: %w", i+1, err)
				}
				cur = &Phase{Number: n, Name: m[2]}
				fullNm[cur] = m[2]
				if c := collapsedHeadingRe.FindStringSubmatch(m[2]); c != nil {
					cur.Name = c[1]
					cur.Collapsed = true
					cur.CollapsedCount, _ = strconv.Atoi(c[2])
					cur.CollapsedDate = c[3]
				}
				f.Phases = append(f.Phases, cur)
			case strings.HasPrefix(line, "# ") || strings.HasPrefix(line, "## "):
				cur = nil
			}
		}
		f.lines = append(f.lines, tl)
	}
	// A heading that says "completed" but still has rows under it (an
	// archive) is an ordinary phase.
	for _, p := range f.Phases {
		if p.Collapsed && len(p.Rows) > 0 {
			p.Collapsed, p.CollapsedCount, p.CollapsedDate = false, 0, ""
			p.Name = fullNm[p]
		}
	}
	return f, nil
}

// scanKind classifies one source line of a tasks file.
type scanKind int

const (
	scanText   scanKind = iota // outside a table and a code fence
	scanFenced                 // inside (or opening or closing) a code fence
	scanHeader                 // first line of a table
	scanMarkup                 // any other line of a non-task table, or a separator or repeated header
	scanRow                    // a candidate row of a task table
)

// tableScan walks the lines of a tasks file and tracks code fences and
// tables, the state ParseTasks and migrate share. After next returns scanHeader
// or scanRow, lay is the layout of that line's table (nil for scanMarkup of a
// non-task table).
type tableScan struct {
	fence, inTable bool
	lay            *layout
	spanPipes      bool // the last row read a "|" inside a code span as text
}

// next classifies text and, for a table line, returns its cells. Any line that
// is not a table line ends the current table.
func (s *tableScan) next(text string) (k scanKind, cells []string, starts []int, end int) {
	line := strings.TrimSpace(text)
	fenced := false
	if strings.HasPrefix(line, "```") || strings.HasPrefix(line, "~~~") {
		s.fence = !s.fence
		fenced = true
	} else if s.fence {
		fenced = true
	}
	switch {
	case fenced:
		s.inTable, s.lay = false, nil
		return scanFenced, nil, nil, 0
	case strings.HasPrefix(line, "|"):
		cells, starts, end = splitRowPos(line, false)
		s.spanPipes = false
		if s.inTable && s.lay != nil && len(cells) > s.lay.width {
			// Too many cells: a "|" inside a `code span` is the likely cause.
			// Read those as text when that gets closer to the header without
			// going under it.
			if c, st, e := splitRowPos(line, true); len(c) >= s.lay.width && len(c) < len(cells) {
				cells, starts, end, s.spanPipes = c, st, e, true
			}
		}
		if !s.inTable {
			s.inTable = true
			s.lay = nil
			if l, ok := newLayout(cells); ok {
				s.lay = l
			}
			return scanHeader, cells, starts, end
		}
		if s.lay == nil || isSeparator(cells) || isHeaderLike(cells, s.lay) {
			return scanMarkup, cells, starts, end
		}
		return scanRow, cells, starts, end
	}
	s.inTable, s.lay = false, nil
	return scanText, nil, nil, 0
}

// isHeaderLike reports whether cells repeat the header (every cell names the
// column it would sit in), which makes the line markup, not a task.
func isHeaderLike(cells []string, l *layout) bool {
	nl, ok := newLayout(cells)
	return ok && *nl == *l
}

func isSeparator(cells []string) bool {
	for _, c := range cells {
		if !separatorCellRe.MatchString(c) {
			return false
		}
	}
	return len(cells) > 0
}

// taskRow builds the row for one table line. It returns nil for a row outside
// a phase (recorded in f.unphased*). lineNo is 1-based; line is trimmed.
func (f *TaskFile) taskRow(lineNo int, text, line string, cells []string, starts []int, end int, lay *layout, cur *Phase) (*Row, error) {
	if len(cells) > lay.width {
		if lay.notes == lay.width-1 {
			raw := strings.TrimSpace(line[starts[lay.notes]:end])
			cells = append(cells[:lay.notes:lay.notes], raw)
		} else if cur != nil {
			return nil, fmt.Errorf("tasks file line %d: expected at most %d table cells, got %d (Notes is not the last column, so extra cells cannot be folded into it)", lineNo, lay.width, len(cells))
		}
	}
	if cur == nil {
		f.unphasedLines = append(f.unphasedLines, lineNo)
		if lay.id < len(cells) {
			f.unphasedIDs[unescapeCell(cells[lay.id])] = true
		}
		return nil, nil
	}
	r := &Row{Phase: cur.Number, lay: lay, raw: text}
	r.cells = slices.Clone(cells)
	for len(r.cells) < lay.width {
		r.cells = append(r.cells, "")
	}
	r.derive()
	return r, nil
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

// Row returns the phased row with the given id in this file. Rows outside any
// phase are never returned; see IsUnphased.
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

// splitRowPos splits a trimmed markdown table row into trimmed cells. A "\|"
// inside a cell is kept as-is (still escaped) and does not end the cell. With
// spans, an unescaped "|" inside a backtick code span does not end the cell
// either, and is returned escaped as "\|". starts[i] is the offset in line
// where cell i begins (before its leading space) and end is the offset of the
// closing "|", or len(line) when the row has none.
func splitRowPos(line string, spans bool) (cells []string, starts []int, end int) {
	body := strings.TrimPrefix(line, "|")
	off := len(line) - len(body)
	end = len(line)
	if strings.HasSuffix(body, "|") && !strings.HasSuffix(body, `\|`) {
		body = body[:len(body)-1]
		end--
	}
	var cell strings.Builder
	flush := func(start int) {
		cells = append(cells, strings.TrimSpace(cell.String()))
		starts = append(starts, off+start)
		cell.Reset()
	}
	start := 0
	for i := 0; i < len(body); i++ {
		switch {
		case body[i] == '\\' && i+1 < len(body) && body[i+1] == '|':
			cell.WriteString(`\|`)
			i++
		case spans && body[i] == '`':
			close := codeSpanEnd(body, i)
			if close < 0 { // a lone backtick run: plain text
				n := len(body[i:]) - len(strings.TrimLeft(body[i:], "`"))
				cell.WriteString(body[i : i+n])
				i += n - 1
				continue
			}
			span := body[i:close]
			cell.WriteString(strings.ReplaceAll(unescapeCell(span), "|", `\|`))
			i = close - 1
		case body[i] == '|':
			flush(start)
			start = i + 1
		default:
			cell.WriteByte(body[i])
		}
	}
	flush(start)
	return cells, starts, end
}

// codeSpanEnd returns the offset just past the code span that opens with the
// backtick run at s[i], or -1 when no closing run of the same length follows.
func codeSpanEnd(s string, i int) int {
	n := 0
	for i+n < len(s) && s[i+n] == '`' {
		n++
	}
	for j := i + n; j < len(s); {
		if s[j] != '`' {
			j++
			continue
		}
		k := j
		for k < len(s) && s[k] == '`' {
			k++
		}
		if k-j == n {
			return k
		}
		j = k
	}
	return -1
}

func escapeCell(s string) string   { return strings.ReplaceAll(unescapeCell(s), "|", `\|`) }
func unescapeCell(s string) string { return strings.ReplaceAll(s, `\|`, "|") }

// SetPRD rewrites the PRD cell as a markdown link and rewrites this row's
// line.
func (r *Row) SetPRD(text, path string) {
	if r.lay.prd < 0 {
		return
	}
	r.setCell(r.lay.prd, escapeCell("["+text+"]("+path+")"))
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
