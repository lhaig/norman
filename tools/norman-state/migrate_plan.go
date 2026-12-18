package main

import (
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
)

// Change kinds, in the order the report prints them.
const (
	kindTable    = "table converted"
	kindRows     = "row repaired"
	kindHeading  = "heading renumbered"
	kindStub     = "stub linked"
	kindStatus   = "status mapped"
	kindNeeds    = "needs text kept"
	kindDecision = "needs a decision"
)

var changeKinds = []string{kindTable, kindRows, kindHeading, kindStub, kindStatus, kindNeeds, kindDecision}

// migrateChange is one planned change (or one row needing a decision).
// Line is the 1-based line in the input file.
type migrateChange struct {
	File   string `json:"file"`
	Line   int    `json:"line"`
	Kind   string `json:"kind"`
	ID     string `json:"id,omitempty"`
	Detail string `json:"detail"`
}

// migrateStats feeds the per-project summary.
type migrateStats struct {
	RowsBefore         int `json:"rows_before"`
	RowsAfter          int `json:"rows_after"`
	PhasesAdded        int `json:"phases_added"`
	HeadingsNormalised int `json:"headings_normalised"`
	StubsLinked        int `json:"stubs_linked"`
	StatusesMapped     int `json:"statuses_mapped"`
	Decisions          int `json:"decisions"`
}

// migratePlan is the pure result of planMigrate.
type migratePlan struct {
	Tasks, Archive []byte
	Changes        []migrateChange // everything except decisions
	Decisions      []migrateChange
	Stats          migrateStats
}

// changed reports whether either file differs from its input.
func (p *migratePlan) changed() bool { return len(p.Changes) > 0 }

const canonicalHeader = "| # | Task | PRD | Status | Notes |"
const canonicalSeparator = "|---|------|-----|--------|-------|"

var nearMissRe = regexp.MustCompile(`^Phase ([0-9]+) ?(?:—|-|\.|:) ?(\S.*)$`)

// heldPhaseRe matches "Phase N <words>: Name" where <words> is not a separator,
// for example "Phase 15 follow-up: Name". Such a heading is left as written.
var heldPhaseRe = regexp.MustCompile(`^Phase ([0-9]+) ([^\s—\-.:][^:]*?): ?(\S.*)$`)

// isHeld reports whether h is a "Phase N <words>: Name" heading that migrate
// leaves unchanged and lists under needs a decision.
func (h *mHead) isHeld() bool {
	return heldPhaseRe.MatchString(h.text)
}

type mHead struct {
	line  int    // index of the heading line; -1 before any heading
	level int    // 1 for "# ", 2 for "## "
	text  string // heading text without the hashes
	valid bool   // already "## Phase N: Name"
	num   int    // phase number when valid
	rows  int    // task rows directly under it
	first int    // line index of the first table with rows (pseudo heading)

	newNum  int    // phase number assigned, 0 when untouched
	newText string // heading text to write after "Phase N: "
	stub    bool
	promote bool // level-1 "# Phase N: Name" rewritten in place as "## Phase N: Name"
}

type mRow struct {
	line      int
	cells     []string
	starts    []int
	end       int
	spanPipes bool // a "|" inside a code span was read as text; it is escaped on output
}

type mTable struct {
	head *mHead
	hdr  int
	sep  int // line index of the separator under the header, -1 if none
	lay  *layout
	hdrC []string
	rows []mRow
	rep  []int // repeated header lines
}

type mFile struct {
	name   string
	lines  []string
	final  bool
	heads  []*mHead
	tabs   []*mTable
	pseudo *mHead

	dup   map[int]bool    // 0-based lines of rows whose task id is duplicated (set before rendering)
	keep  map[string]bool // text of decision rows written exactly as in the input
	moved map[int]string  // 0-based line -> decision suffix, for rows of a converted table
}

func scanMigrate(name string, data []byte) *mFile {
	f := &mFile{name: name, pseudo: &mHead{line: -1, level: 2, text: "Tasks", first: -1},
		dup: map[int]bool{}, keep: map[string]bool{}, moved: map[int]string{}}
	f.lines, f.final = splitLines(data)
	cur := f.pseudo
	var tab *mTable
	var sc tableScan
	for i, text := range f.lines {
		k, cells, starts, end := sc.next(text)
		switch k {
		case scanText:
			tab = nil
			line := strings.TrimSpace(text)
			if lvl := headingLevel(line); lvl > 0 {
				cur = &mHead{line: i, level: lvl, text: strings.TrimSpace(line[lvl:]), first: -1}
				if m := phaseHeadingRe.FindStringSubmatch(line); m != nil {
					cur.valid = true
					cur.num, _ = strconv.Atoi(m[1])
				}
				f.heads = append(f.heads, cur)
			}
		case scanFenced:
			tab = nil
		case scanHeader:
			tab = nil
			if sc.lay != nil {
				tab = &mTable{head: cur, hdr: i, sep: -1, lay: sc.lay, hdrC: cells}
				f.tabs = append(f.tabs, tab)
			}
		case scanMarkup:
			if tab == nil {
				continue
			}
			if isSeparator(cells) {
				if i == tab.hdr+1 {
					tab.sep = i
				}
			} else {
				tab.rep = append(tab.rep, i)
			}
		case scanRow:
			tab.rows = append(tab.rows, mRow{i, cells, starts, end, sc.spanPipes})
			tab.head.rows++
			if tab.head.first < 0 {
				tab.head.first = tab.hdr
			}
		}
	}
	return f
}

// headingLevel returns 1 for "# x", 2 for "## x" and 0 otherwise.
func headingLevel(line string) int {
	switch {
	case strings.HasPrefix(line, "## "):
		return 2
	case strings.HasPrefix(line, "# "):
		return 1
	}
	return 0
}

func (f *mFile) allHeads() []*mHead {
	return append([]*mHead{f.pseudo}, f.heads...)
}

// numberHeadings gives phase numbers to headings that need them. archive is
// numbered first, then tasks, each in file order, starting after the highest
// number found in either file. It returns changes keyed by file.
func numberHeadings(archive, tasks *mFile, plan *migratePlan) {
	used := map[int]bool{}
	// held counts the valid headings per number; stubName is the name of a
	// TASKS.md collapsed stub, so a near-miss archive heading can claim a number
	// held only by its own stub.
	held := map[int]int{}
	stubName := map[int]string{}
	for fi, f := range []*mFile{archive, tasks} {
		for _, h := range f.heads {
			if !h.valid {
				continue
			}
			used[h.num] = true
			held[h.num]++
			if fi == 1 {
				if m := phaseHeadingRe.FindStringSubmatch("## " + h.text); m != nil && phaseName(m[2]) != m[2] {
					stubName[h.num] = strings.TrimSpace(phaseName(m[2]))
				}
			}
		}
	}
	next := 0
	for n := range used {
		next = max(next, n)
	}
	next++
	alloc := func() int {
		for used[next] {
			next++
		}
		n := next
		used[n] = true
		next++
		return n
	}
	names := map[string]int{} // archive heading name -> phase number
	for _, h := range archive.heads {
		if h.valid {
			names[phaseName(h.text)] = h.num
		}
	}
	for fi, f := range []*mFile{archive, tasks} {
		for _, h := range f.allHeads() {
			switch {
			case h.valid:
			case h.isHeld() && (h.rows > 0 || (fi == 1 && h.level == 2 && collapsedHeadingRe.MatchString(h.text))):
				n := heldPhaseRe.FindStringSubmatch(h.text)[1]
				plan.Decisions = append(plan.Decisions, migrateChange{File: f.name, Line: h.line + 1, Kind: kindDecision,
					Detail: fmt.Sprintf("heading %q is not a phase heading and is left unchanged; make it a \"###\" sub-section under \"## Phase %s: ...\" or rename it \"## Phase N: Name\" (its rows stay unphased until then)", h.text, n)})
			case h.rows > 0:
				h.newText = h.text
				if m := nearMissRe.FindStringSubmatch(h.text); m != nil {
					n, _ := strconv.Atoi(m[1])
					name := strings.TrimSpace(m[2])
					stubOnly := held[n] == 1 && stubName[n] != "" && stubName[n] == name
					switch {
					case !used[n]:
						h.newNum, h.newText = n, m[2]
						h.promote = h.level == 1 && h.line >= 0
					case stubOnly && h.line >= 0:
						h.newNum, h.newText = n, m[2]
						h.promote = h.level == 1
						held[n]++ // claimed: a second heading must not reuse it
					}
					if h.newNum != 0 {
						used[n] = true
					}
				}
				if h.newNum == 0 {
					h.newNum = alloc()
				}
				if fi == 0 {
					names[h.newText] = h.newNum
					names[h.text] = h.newNum
				}
			case fi == 1 && h.level == 2 && h.line >= 0:
				c := collapsedHeadingRe.FindStringSubmatch(h.text)
				if c == nil {
					continue
				}
				if n, ok := names[strings.TrimSpace(c[1])]; ok {
					h.newNum, h.newText, h.stub = n, h.text, true
				} else {
					plan.Decisions = append(plan.Decisions, migrateChange{File: f.name, Line: h.line + 1, Kind: kindDecision,
						Detail: fmt.Sprintf("collapsed stub %q has no matching heading in TASKS-archive.md", h.text)})
				}
			}
		}
	}
}

// phaseName strips the collapsed suffix from "Name — N tasks completed ...".
func phaseName(name string) string {
	if c := collapsedHeadingRe.FindStringSubmatch(name); c != nil {
		return strings.TrimSpace(c[1])
	}
	return name
}

// planMigrate computes the migrated TASKS.md and archive. It is a pure
// function of its input. archive may be nil. It returns an error when a row
// cannot be migrated safely or the result would not re-parse cleanly.
//
// A row listed under needs a decision (unrecognised status, duplicate task id)
// is never repaired in the same run. The duplicates are found before any row
// is rendered so migrateTable can tell.
func planMigrate(tasksIn, archiveIn []byte) (*migratePlan, error) {
	plan := &migratePlan{}
	archive := scanMigrate("TASKS-archive.md", archiveIn)
	tasks := scanMigrate("TASKS.md", tasksIn)
	numberHeadings(archive, tasks, plan)
	dups := findDuplicates([]*mFile{tasks, archive})
	var err error
	if plan.Archive, err = renderMigrated(archive, archiveIn, plan); err != nil {
		return nil, err
	}
	if plan.Tasks, err = renderMigrated(tasks, tasksIn, plan); err != nil {
		return nil, err
	}
	plan.reportDuplicates(dups)
	plan.Stats.Decisions = len(plan.Decisions)
	if err := verifyMigrated(plan, tasksIn, archiveIn, map[string]map[string]bool{"TASKS.md": tasks.keep, "TASKS-archive.md": archive.keep}); err != nil {
		return nil, err
	}
	sortChanges(plan.Changes)
	sortChanges(plan.Decisions)
	return plan, nil
}

func sortChanges(c []migrateChange) {
	slices.SortStableFunc(c, func(a, b migrateChange) int {
		if a.File != b.File {
			return strings.Compare(b.File, a.File) // TASKS.md before TASKS-archive.md
		}
		return a.Line - b.Line
	})
}

// dupLoc is one row carrying a task id.
type dupLoc struct {
	file *mFile
	line int // 0-based
	done bool
}

// dupEntry is a task id that appears on more than one row.
type dupEntry struct {
	id   string
	locs []dupLoc
}

// findDuplicates lists the task ids that occur on more than one row, in order
// of first appearance, and marks every such row in its file's dup set. The
// empty id is not a duplicate.
func findDuplicates(files []*mFile) []dupEntry {
	seen := map[string][]dupLoc{}
	var order []string
	for _, f := range files {
		for _, t := range f.tabs {
			for _, r := range t.rows {
				id := unescapeCell(cellAt(r.cells, t.lay.id))
				if _, ok := seen[id]; !ok {
					order = append(order, id)
				}
				// Reads the Status column as written. In a row with extra cells the
				// status may sit elsewhere; that can only add or drop the stale hint.
				done := parseStatusKind(mappedStatus(unescapeCell(cellAt(r.cells, t.lay.status)))) == StatusDone
				seen[id] = append(seen[id], dupLoc{f, r.line, done})
			}
		}
	}
	var out []dupEntry
	for _, id := range order {
		if l := seen[id]; len(l) > 1 && id != "" {
			out = append(out, dupEntry{id, l})
			for _, x := range l {
				x.file.dup[x.line] = true
			}
		}
	}
	return out
}

// reportDuplicates lists each duplicate id as a decision. It runs after
// rendering so the decision order does not change.
func (p *migratePlan) reportDuplicates(dups []dupEntry) {
	for _, d := range dups {
		l := d.locs
		var parts []string
		suffix := ""
		for _, x := range l {
			parts = append(parts, fmt.Sprintf("%s:%d", x.file.name, x.line+1))
			if suffix == "" {
				suffix = x.file.moved[x.line]
			}
		}
		detail := "duplicate task id at " + strings.Join(parts, ", ")
		if len(l) == 2 && l[0].file.name == "TASKS.md" && l[1].file.name == "TASKS-archive.md" && !l[0].done {
			detail += "; the archive copy at " + parts[1] + " is likely stale"
		}
		detail += suffix
		p.Decisions = append(p.Decisions, migrateChange{File: l[0].file.name, Line: l[0].line + 1, Kind: kindDecision, ID: d.id, Detail: detail})
	}
}

// convertedNote is appended to the decision of a row whose table was converted
// to the canonical columns: the row was moved, not repaired.
func convertedNote(needsMoved bool) string {
	s := "; the table conversion only moved its cells into the canonical columns"
	if needsMoved {
		s += " (needs moved into Notes)"
	}
	return s + "; the row was not repaired"
}

// mappedStatus is the status migrate writes for raw: the mapped value, or the
// trimmed original when mapStatus does not recognise it.
func mappedStatus(raw string) string {
	if next, _, ok := mapStatus(raw); ok {
		return next
	}
	return strings.TrimSpace(raw)
}

func cellAt(cells []string, i int) string {
	if i < 0 || i >= len(cells) {
		return ""
	}
	return cells[i]
}

// tableNeedsRewrite reports whether t's header must change to the canonical
// five columns.
func tableNeedsRewrite(t *mTable) bool {
	l := t.lay
	return l.width != 5 || l.id != 0 || l.task != 1 || l.prd != 2 || l.status != 3 || l.notes != 4 ||
		strings.EqualFold(strings.TrimSpace(t.hdrC[l.status]), "state")
}

// renderMigrated builds the output for one file and records its changes.
func renderMigrated(f *mFile, orig []byte, plan *migratePlan) ([]byte, error) {
	if len(f.lines) == 0 {
		return orig, nil
	}
	repl := map[int]string{}
	before := map[int][]string{}
	after := map[int][]string{}
	add := func(line int, kind, id, detail string) {
		plan.Changes = append(plan.Changes, migrateChange{File: f.name, Line: line + 1, Kind: kind, ID: id, Detail: detail})
	}
	for _, h := range f.allHeads() {
		if h.newNum == 0 {
			continue
		}
		heading := fmt.Sprintf("## Phase %d: %s", h.newNum, h.newText)
		switch {
		case h.stub:
			repl[h.line] = heading
			plan.Stats.StubsLinked++
			add(h.line, kindStub, "", fmt.Sprintf("%q -> %q (same number as the archive heading)", "## "+h.text, heading))
		case h.line < 0:
			before[h.first] = append(before[h.first], heading, "")
			plan.Stats.PhasesAdded++
			add(h.first, kindHeading, "", fmt.Sprintf("task rows before any heading: insert %q above the table", heading))
		case h.promote:
			repl[h.line] = heading
			plan.Stats.HeadingsNormalised++
			add(h.line, kindHeading, "", fmt.Sprintf("%q -> %q (promoted in place)", "# "+h.text, heading))
		case h.level == 1:
			after[h.line] = append(after[h.line], heading)
			plan.Stats.PhasesAdded++
			add(h.line, kindHeading, "", fmt.Sprintf("task rows under %q: insert %q below it", "# "+h.text, heading))
		default:
			repl[h.line] = heading
			plan.Stats.HeadingsNormalised++
			add(h.line, kindHeading, "", fmt.Sprintf("%q -> %q", "## "+h.text, heading))
		}
	}
	for _, t := range f.tabs {
		if len(t.rows) == 0 {
			continue
		}
		plan.Stats.RowsBefore += len(t.rows)
		if err := migrateTable(f, t, repl, add, plan); err != nil {
			return nil, err
		}
	}
	if len(repl) == 0 && len(before) == 0 && len(after) == 0 {
		return orig, nil
	}
	out := make([]string, 0, len(f.lines)+len(before)+len(after))
	for i, l := range f.lines {
		out = append(out, before[i]...)
		if r, ok := repl[i]; ok {
			l = r
		}
		out = append(out, l)
		out = append(out, after[i]...)
	}
	return joinLines(out, f.final), nil
}

// migrateTable rewrites the header and rows of one task table.
//
// A decision row (duplicate id or unrecognised status) is never repaired. In
// a table that is not converted its line is kept as written and recorded in
// f.keep, so verifyMigrated accepts it even if it does not have five cells. In
// a converted table the row is rebuilt by moving its cells into the canonical
// columns only: status and Notes as written, no mapping, no escaping, a Needs
// value moved into Notes. A row with extra cells in such a table cannot be
// moved without folding, which is a repair, so migrate refuses.
func migrateTable(f *mFile, t *mTable, repl map[int]string, add func(int, string, string, string), plan *migratePlan) error {
	l := t.lay
	rewrite := tableNeedsRewrite(t)
	if rewrite {
		repl[t.hdr] = canonicalHeader
		for _, i := range t.rep {
			repl[i] = canonicalHeader
		}
		if t.sep >= 0 {
			repl[t.sep] = canonicalSeparator
		} else {
			repl[t.hdr] = canonicalHeader + "\n" + canonicalSeparator
		}
		add(t.hdr, kindTable, "", describeTable(t))
	}
	for _, r := range t.rows {
		cells := slices.Clone(r.cells)
		var repair []string
		var extra *string // text after the last column of a table that has no Notes column
		if r.spanPipes {
			repair = append(repair, `escaped "|" inside a code span`)
		}
		if len(cells) > l.width {
			line := strings.TrimSpace(f.lines[r.line])
			if l.notes < 0 {
				// Every extra cell sits after the last column, so it can only
				// be notes: they go into the Notes column the rewrite adds.
				folded := strings.TrimSpace(line[r.starts[l.width]:r.end])
				extra = &folded
				cells = cells[:l.width]
				repair = append(repair, "folded extra cells into the new Notes column")
			} else {
				after := l.width - 1 - l.notes // columns after Notes, taken from the right
				firstAfter := len(cells) - after
				folded := strings.TrimSpace(line[r.starts[l.notes]:rowCellEnd(r, firstAfter, line)])
				cells = append(append(slices.Clone(cells[:l.notes:l.notes]), folded), cells[firstAfter:]...)
				repair = append(repair, "folded extra cells into Notes")
			}
		}
		if len(cells) < l.width {
			cells = append(cells, make([]string, l.width-len(cells))...)
			repair = append(repair, "padded short row")
		}
		id := unescapeCell(cells[l.id])
		status := unescapeCell(cells[l.status])
		notes := unescapeCell(cellAt(cells, l.notes))
		if extra != nil {
			notes = unescapeCell(*extra)
		}
		var was string
		next, changed, ok := mapStatus(status)
		needsIDs, needsText := parseNeeds(cells, l)
		if len(needsText) > 0 {
			add(r.line, kindNeeds, id, fmt.Sprintf("non-id Needs value kept in Notes as needs-text: %s", strings.Join(needsText, " ")))
		}
		if f.dup[r.line] || !ok {
			detail := ""
			if !ok {
				detail = fmt.Sprintf("status %q is not recognised; left as is", status)
			}
			if !rewrite {
				f.keep[f.lines[r.line]] = true
			} else {
				// One extra cell in a table without Notes can only be the note, so
				// it moves into the new Notes column as written. More extra cells,
				// or extra cells beside a Notes column, would have to be folded.
				rawNotes := rawCell(f, r, cells, l.notes)
				switch {
				case len(r.cells) == l.width+1 && l.notes < 0:
					rawNotes = *extra
				case len(r.cells) > l.width:
					return fmt.Errorf("%s:%d: row %s needs a decision and its table cannot be converted without repairing it (its extra cells would be folded); fix the row, then run migrate again", f.name, r.line+1, id)
				}
				rawNotes, moved := composeNotes(rawNotes, "", needsIDs, escapeCell(strings.Join(needsText, " ")))
				f.moved[r.line] = convertedNote(moved)
				repl[r.line] = renderRow([]string{rawCell(f, r, cells, l.id), rawCell(f, r, cells, l.task), rawCell(f, r, cells, l.prd), rawCell(f, r, cells, l.status), rawNotes})
			}
			if !ok {
				plan.Decisions = append(plan.Decisions, migrateChange{File: f.name, Line: r.line + 1, Kind: kindDecision, ID: id,
					Detail: detail + f.moved[r.line]})
			}
			continue
		}
		switch {
		case changed:
			was = "was: " + strings.TrimSpace(status)
			plan.Stats.StatusesMapped++
			add(r.line, kindStatus, id, fmt.Sprintf("%q -> %q", strings.TrimSpace(status), next))
		default:
			next = strings.TrimSpace(status)
		}
		notes, noteChanged := composeNotes(notes, was, needsIDs, strings.Join(needsText, " "))
		if !rewrite && len(repair) == 0 && !changed && !noteChanged {
			continue
		}
		if len(repair) > 0 {
			add(r.line, kindRows, id, strings.Join(repair, ", "))
		}
		out := []string{cells[l.id], cells[l.task], cellAt(cells, l.prd), escapeCell(next), escapeCell(notes)}
		if !noteChanged && l.notes >= 0 && len(repair) == 0 {
			out[4] = cells[l.notes]
		}
		repl[r.line] = renderRow(out)
	}
	return nil
}

// rawCell is cell i of r as written in the input. The scanner returns a code
// span "|" escaped; a decision row is not repaired, so it gets the original
// text back. A column the row lacks is empty.
func rawCell(f *mFile, r mRow, cells []string, i int) string {
	if i < 0 || i >= len(cells) {
		return ""
	}
	if !r.spanPipes || i >= len(r.starts) {
		return cells[i]
	}
	line := strings.TrimSpace(f.lines[r.line])
	end := r.end
	if i+1 < len(r.starts) {
		end = r.starts[i+1] - 1
	}
	return strings.TrimSpace(line[r.starts[i]:end])
}

// parseNeeds splits the Needs cell of a row into task ids and other words. A
// table without a Needs column has neither.
func parseNeeds(cells []string, l *layout) (ids, text []string) {
	if l.needs < 0 {
		return nil, nil
	}
	for _, tok := range strings.FieldsFunc(unescapeCell(cellAt(cells, l.needs)), func(c rune) bool { return c == ',' || c == ' ' || c == '\t' }) {
		switch {
		case tok == "-" || tok == "—":
		case taskIDRe.FindString(tok) == tok:
			ids = append(ids, tok)
		default:
			text = append(text, tok)
		}
	}
	return ids, text
}

// rowCellEnd returns the offset in line where the text before cell i ends:
// the start of cell i minus its separator and the spaces before it. A slice up
// to it holds the Notes text and everything folded into it. i past the last
// cell means the end of the row.
func rowCellEnd(r mRow, i int, line string) int {
	if i >= len(r.starts) {
		return r.end
	}
	end := r.starts[i] - 1
	for end > 0 && line[end-1] == ' ' {
		end--
	}
	return end
}

// composeNotes builds the new Notes text: was, the old notes with ids merged
// into an existing "needs:" list, then needs and needs-text for a Needs
// column. changed is false when the notes need no edit.
func composeNotes(notes, was string, ids []string, needsText string) (string, bool) {
	out := notes
	var tail []string
	if len(ids) > 0 {
		if loc := needsRe.FindStringIndex(out); loc != nil {
			have := taskIDRe.FindAllString(strings.TrimPrefix(out[loc[0]:loc[1]], "needs:"), -1)
			merged := slices.Clone(have)
			for _, id := range ids {
				if !slices.Contains(merged, id) {
					merged = append(merged, id)
				}
			}
			if len(merged) != len(have) {
				out = out[:loc[0]] + "needs: " + strings.Join(merged, ", ") + out[loc[1]:]
			}
		} else {
			tail = append(tail, "needs: "+strings.Join(slices.Compact(slices.Clone(ids)), ", "))
		}
	}
	if needsText != "" {
		tail = append(tail, "needs-text: "+needsText)
	}
	var parts []string
	if was != "" {
		parts = append(parts, was)
	}
	if out != "" {
		parts = append(parts, out)
	}
	parts = append(parts, tail...)
	res := strings.Join(parts, "; ")
	return res, res != notes
}

func renderRow(cells []string) string {
	var b strings.Builder
	b.WriteString("|")
	for _, c := range cells {
		if c == "" {
			b.WriteString(" |")
		} else {
			b.WriteString(" " + c + " |")
		}
	}
	return b.String()
}

func describeTable(t *mTable) string {
	var names []string
	for _, h := range t.hdrC {
		names = append(names, strings.TrimSpace(h))
	}
	var how []string
	if t.lay.prd < 0 {
		how = append(how, "added an empty PRD column")
	}
	if t.lay.needs >= 0 {
		how = append(how, "moved Needs into Notes")
	}
	if t.lay.notes < 0 {
		how = append(how, "added a Notes column")
	}
	if strings.EqualFold(strings.TrimSpace(t.hdrC[t.lay.status]), "state") {
		how = append(how, "State renamed Status")
	}
	d := fmt.Sprintf("columns [%s] -> [# | Task | PRD | Status | Notes]", strings.Join(names, " | "))
	if len(how) > 0 {
		d += ": " + strings.Join(how, ", ")
	}
	return d
}

// verifyMigrated re-reads the output the way every other command does. It
// refuses a result that does not parse, still has task rows outside a phase,
// has other than five cells in a row, or whose task ids differ from the input.
// A decision row kept as written (keep, by file and exact line text) is exempt
// from the five-cell check; every other row is held to it.
func verifyMigrated(p *migratePlan, tasksIn, archiveIn []byte, keep map[string]map[string]bool) error {
	for _, c := range []struct {
		name    string
		in, out []byte
	}{{"TASKS.md", tasksIn, p.Tasks}, {"TASKS-archive.md", archiveIn, p.Archive}} {
		if len(c.in) == 0 && len(c.out) == 0 {
			continue
		}
		tf, err := ParseTasks(c.out)
		if err != nil {
			return fmt.Errorf("%s: migrated file does not parse: %w", c.name, err)
		}
		out := scanMigrate(c.name, c.out)
		heldRows := map[int]bool{} // 1-based lines of rows under a held heading
		for _, t := range out.tabs {
			if t.head.isHeld() {
				for _, r := range t.rows {
					heldRows[r.line+1] = true
				}
			}
		}
		var stray []int
		for _, l := range tf.UnphasedLines() {
			if !heldRows[l] {
				stray = append(stray, l)
			}
		}
		if len(stray) > 0 {
			return fmt.Errorf("%s: migrated file still has unphased rows: lines %s", c.name, lineRanges(stray))
		}
		idsIn, idsOut := taskIDs(c.name, c.in), taskIDs(c.name, c.out)
		if !slices.Equal(idsIn, idsOut) {
			return fmt.Errorf("%s: task ids changed by migration (%d before, %d after)", c.name, len(idsIn), len(idsOut))
		}
		p.Stats.RowsAfter += len(idsOut)
		for _, t := range out.tabs {
			if len(t.rows) == 0 {
				continue
			}
			if tableNeedsRewrite(t) {
				return fmt.Errorf("%s:%d: migrated table is not in the canonical layout", c.name, t.hdr+1)
			}
			for _, r := range t.rows {
				if len(r.cells) != 5 && !keep[c.name][out.lines[r.line]] {
					return fmt.Errorf("%s:%d: migrated row has %d cells, want 5", c.name, r.line+1, len(r.cells))
				}
			}
		}
	}
	return nil
}

// taskIDs lists the id of every task row in data, in file order.
func taskIDs(name string, data []byte) []string {
	var ids []string
	for _, t := range scanMigrate(name, data).tabs {
		for _, r := range t.rows {
			ids = append(ids, unescapeCell(cellAt(r.cells, t.lay.id)))
		}
	}
	return ids
}
