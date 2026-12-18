package main

import (
	"encoding/json"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// migrateCases lists the golden cases under testdata/migrate.
func migrateCases(t *testing.T) []string {
	t.Helper()
	ents, err := os.ReadDir(filepath.Join("testdata", "migrate"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range ents {
		if e.IsDir() {
			names = append(names, e.Name())
		}
	}
	return names
}

func readCase(t *testing.T, name, side, file string) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", "migrate", name, side, file))
	if err != nil {
		return nil
	}
	return b
}

func TestMigrateGolden(t *testing.T) {
	for _, name := range migrateCases(t) {
		t.Run(name, func(t *testing.T) {
			tasksIn, archiveIn := readCase(t, name, "in", "TASKS.md"), readCase(t, name, "in", "TASKS-archive.md")
			plan, err := planMigrate(tasksIn, archiveIn)
			if err != nil {
				t.Fatal(err)
			}
			checkGolden(t, "migrate/"+name+"/want/TASKS.md", string(plan.Tasks))
			if archiveIn != nil {
				checkGolden(t, "migrate/"+name+"/want/TASKS-archive.md", string(plan.Archive))
			}
			// The task rows and their ids are the same before and after.
			for _, c := range []struct {
				file    string
				in, out []byte
			}{{"TASKS.md", tasksIn, plan.Tasks}, {"TASKS-archive.md", archiveIn, plan.Archive}} {
				if a, b := taskIDs(c.file, c.in), taskIDs(c.file, c.out); !slices.Equal(a, b) {
					t.Errorf("%s ids changed: %v -> %v", c.file, a, b)
				}
			}
			// A second run has nothing to change and leaves the bytes alone.
			again, err := planMigrate(plan.Tasks, plan.Archive)
			if err != nil {
				t.Fatal(err)
			}
			if again.changed() || string(again.Tasks) != string(plan.Tasks) || string(again.Archive) != string(plan.Archive) {
				t.Errorf("second run is not a no-op: %+v", again.Changes)
			}
			// Same decisions before and after: migrate never hides a row.
			if len(again.Decisions) != len(plan.Decisions) {
				t.Errorf("decisions %d then %d", len(plan.Decisions), len(again.Decisions))
			}
			collapsedStubsLink(t, plan.Tasks, plan.Archive)
			for _, o := range [][]byte{plan.Tasks, plan.Archive} {
				tf, err := ParseTasks(o)
				if err != nil || tf.UnphasedWarning() != "" {
					t.Errorf("output does not re-parse cleanly: %v %q", err, tf.UnphasedWarning())
				}
			}
		})
	}
}

func TestMigrateKeepsUntouchedLinesByteForByte(t *testing.T) {
	in := readCase(t, "four-col", "in", "TASKS.md")
	plan, err := planMigrate(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"| 3.1 | Keep me | [p.md](backlog/p.md) | TODO | untouched |",
		"## Phase 3: Already current",
		"| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 3.1",
	} {
		if !strings.Contains(string(plan.Tasks), want) {
			t.Errorf("missing %q in\n%s", want, plan.Tasks)
		}
	}
}

func TestMigrateNonTaskTablesUntouched(t *testing.T) {
	in := readCase(t, "non-task-table", "in", "TASKS.md")
	plan, err := planMigrate(in, nil)
	if err != nil {
		t.Fatal(err)
	}
	if plan.changed() || string(plan.Tasks) != string(in) {
		t.Errorf("non-task tables, fenced rows or empty headings changed: %+v", plan.Changes)
	}
}

// headingLines returns the lines of doc that start with "#".
func headingLines(doc []byte) []string {
	var out []string
	for _, l := range strings.Split(string(doc), "\n") {
		if strings.HasPrefix(l, "#") {
			out = append(out, l)
		}
	}
	return out
}

func TestMigratePhaseNumbering(t *testing.T) {
	plan, err := planMigrate(readCase(t, "phases", "in", "TASKS.md"), readCase(t, "phases", "in", "TASKS-archive.md"))
	if err != nil {
		t.Fatal(err)
	}
	// Archive headings that need numbers are numbered in file order, after
	// the highest number in either file (7); 13 and 2 are near misses whose
	// numbers are free; the level-1 Phase 13 is promoted in place.
	got := headingLines(plan.Archive)
	for _, w := range []string{"## Phase 8: Tasks Archive", "## Phase 9: Account data and deletion",
		"## Phase 13: Hardening", "## Phase 2: Foundations", "## Phase 5: Ordinary"} {
		if !slices.Contains(got, w) {
			t.Errorf("archive headings %q lack %q", got, w)
		}
	}
	gotTasks := headingLines(plan.Tasks)
	for _, w := range []string{
		"## Phase 9: Account data and deletion — 1 task completed 2026-02-01 (see [TASKS-archive.md](TASKS-archive.md))",
		"## Lost stub — 3 tasks completed 2026-03-01",
	} {
		if !slices.Contains(gotTasks, w) {
			t.Errorf("tasks headings %q lack %q", gotTasks, w)
		}
	}
	for _, w := range []string{"## Phase 10: Phase 5 - Dup of an archive number", "## Phase 11: Phase A: Lettered"} {
		if !slices.Contains(gotTasks, w) {
			t.Errorf("tasks headings %q lack %q", gotTasks, w)
		}
	}
	var lost bool
	for _, d := range plan.Decisions {
		lost = lost || strings.Contains(d.Detail, "Lost stub")
	}
	if !lost {
		t.Errorf("unmatched stub not listed: %+v", plan.Decisions)
	}
	// Every phase number is used once across both files.
	seen := map[int]string{}
	for name, b := range map[string][]byte{"TASKS.md": plan.Tasks, "TASKS-archive.md": plan.Archive} {
		tf, _ := ParseTasks(b)
		for _, p := range tf.Phases {
			if p.Collapsed {
				continue
			}
			if o, ok := seen[p.Number]; ok {
				t.Errorf("phase %d in %s and %s", p.Number, o, name)
			}
			seen[p.Number] = name
		}
	}
}

func TestMigrateRowsBeforeAnyHeading(t *testing.T) {
	plan, err := planMigrate(readCase(t, "no-heading", "in", "TASKS.md"), nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(string(plan.Tasks), "## Phase 4: Tasks\n\n| # | Task | PRD | Status | Notes |\n") {
		t.Errorf("tasks:\n%s", plan.Tasks)
	}
}

func TestMigrateDecisions(t *testing.T) {
	plan, err := planMigrate(readCase(t, "decisions", "in", "TASKS.md"), readCase(t, "decisions", "in", "TASKS-archive.md"))
	if err != nil {
		t.Fatal(err)
	}
	var dup, status bool
	for _, d := range plan.Decisions {
		dup = dup || d.ID == "1.1" && strings.Contains(d.Detail, "TASKS.md:7, TASKS.md:8, TASKS-archive.md:7")
		status = status || d.ID == "B.7" && d.File == "TASKS.md" && d.Line == 9 && strings.Contains(d.Detail, `"maybe"`)
	}
	if !dup || !status || len(plan.Decisions) != 2 || plan.changed() {
		t.Errorf("decisions %+v changes %+v", plan.Decisions, plan.Changes)
	}
}

func TestMapStatus(t *testing.T) {
	tests := []struct {
		in      string
		want    string
		changed bool
		ok      bool
	}{
		{"SUPERSEDED", "DONE", true, true},
		{"superseded by 65.11", "DONE", true, true},
		{"CLOSED, CORRECTED 2026-09-11", "DONE (2026-09-11)", true, true},
		{"WON'T DO", "DONE", true, true},
		{"Won’t fix", "DONE", true, true},
		{"WONTFIX", "DONE", true, true},
		{"MOVED to 22.4, 22.7", "DONE", true, true},
		{"CODE DONE, DEVICE UNVERIFIED", "PARTIAL", true, true},
		{"PARTLY DONE", "PARTIAL", true, true},
		{"APP SIDE DONE (api)", "PARTIAL", true, true},
		{"PARTIAL: app side", "PARTIAL", true, true},
		{"PARKED", "BLOCKED", true, true},
		{"TODO-CONDITIONAL", "BLOCKED", true, true},
		{"NOT PLANNED FOR THE APP - cost", "BLOCKED", true, true},
		{"DONE, **HARDWARE VERIFIED 2026-09-27** - x", "DONE (2026-09-27)", true, true},
		{"DONE, extra", "DONE", true, true},
		{"DONE: extra", "DONE", true, true},
		{"Done 2026-10-05", "DONE (2026-10-05)", true, true},
		{"Done", "DONE", true, true},
		{"todo", "TODO", true, true},
		{"DONE", "DONE", false, true},
		{"DONE (2026-01-02)", "DONE (2026-01-02)", false, true},
		{"DONE foo", "DONE foo", false, true},
		{"TODO", "TODO", false, true},
		{"ACTIVE (since friday)", "ACTIVE (since friday)", false, true},
		{"SPLITTING", "SPLITTING", false, false},
		{"RECOMMENDATION READY - OWNER DECISION PENDING", "RECOMMENDATION READY - OWNER DECISION PENDING", false, false},
		{"", "", false, false},
		{"maybe", "maybe", false, false},
	}
	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			got, changed, ok := mapStatus(tt.in)
			if got != tt.want || changed != tt.changed || ok != tt.ok {
				t.Errorf("mapStatus(%q) = %q, %v, %v; want %q, %v, %v", tt.in, got, changed, ok, tt.want, tt.changed, tt.ok)
			}
		})
	}
}

func TestUnifiedDiff(t *testing.T) {
	a := "1\n2\n3\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n"
	b := "1\n2\nX\n4\n5\n6\n7\n8\n9\n10\n11\n12\n13\n14\n15\n16\n"
	want := "--- a/prds/F.md\n+++ b/prds/F.md\n@@ -1,6 +1,6 @@\n 1\n 2\n-3\n+X\n 4\n 5\n 6\n@@ -13,3 +13,4 @@\n 13\n 14\n 15\n+16\n"
	if got := unifiedDiff("F.md", []byte(a), []byte(b)); got != want {
		t.Errorf("diff:\n%s\nwant:\n%s", got, want)
	}
	if unifiedDiff("F.md", []byte(a), []byte(a)) != "" {
		t.Error("equal inputs gave a diff")
	}
}

// migrateFixture is a repo with older state: a 4-column table, a stray
// heading, no folders and a config.md missing keys.
func migrateFixture(t *testing.T) string {
	t.Helper()
	return maintRepo(t, map[string]string{
		"TASKS.md":         string(readCase(t, "needs", "in", "TASKS.md")) + "\n## Loose\n\n| # | Task | Status |\n|---|------|--------|\n| 9.1 | Loose | PARKED |\n",
		"TASKS-archive.md": string(readCase(t, "phases", "in", "TASKS-archive.md")),
		"config.md":        "## Session Limits\nmax_tasks_per_session: 15\n",
	})
}

func TestMigrateDryRunChangesNothing(t *testing.T) {
	dir := migrateFixture(t)
	before := snap(t, dir)
	code, out, errOut := maintRun(t, "migrate", "--dir", dir, "--diff")
	if code != 0 {
		t.Fatalf("code %d: %s", code, errOut)
	}
	for _, want := range []string{"table converted", "heading renumbered", "status mapped", "needs text kept", "folder: would create prds/research/",
		"config: would add warn_at_tasks", "dry run: re-run with --apply", "--- a/prds/TASKS.md", "+++ b/prds/TASKS-archive.md"} {
		if !strings.Contains(out, want) {
			t.Errorf("output lacks %q:\n%s", want, out)
		}
	}
	if after := snap(t, dir); !after.equal(before) {
		t.Errorf("dry run changed files")
	}
}

func TestMigrateApplyAndSecondRun(t *testing.T) {
	requireGit(t)
	dir := migrateFixture(t)
	rows := func() int {
		tf, err := ParseTasks([]byte(readPrds(t, dir, "TASKS.md")))
		if err != nil {
			t.Fatal(err)
		}
		n := 0
		for _, p := range tf.Phases {
			n += len(p.Rows)
		}
		return n
	}
	code, out, errOut := maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 0 {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	tf, err := ParseTasks([]byte(readPrds(t, dir, "TASKS.md")))
	if err != nil || tf.UnphasedWarning() != "" {
		t.Fatalf("not clean: %v %q", err, tf.UnphasedWarning())
	}
	if n := rows(); n != 7 {
		t.Errorf("rows = %d, want 7", n)
	}
	for _, d := range migrateFolders {
		if st, err := os.Stat(filepath.Join(dir, "prds", d)); err != nil || !st.IsDir() {
			t.Errorf("folder %s not created", d)
		}
	}
	if !strings.Contains(readPrds(t, dir, "config.md"), "warn_at_tasks") {
		t.Error("config not upgraded")
	}
	// status shows no unknown row (the Loose PARKED row became BLOCKED)
	_, sout, _ := maintRun(t, "status", "--dir", dir, "--json")
	var sr statusReport
	if err := json.Unmarshal([]byte(sout), &sr); err != nil || sr.Counts["UNKNOWN"] != 0 || len(sr.Warnings) != 0 {
		t.Errorf("status after migrate: %v %+v", err, sr)
	}
	after := snap(t, dir)
	code, out, _ = maintRun(t, "migrate", "--dir", dir)
	if code != 0 || !strings.Contains(out, "nothing to do") {
		t.Errorf("dry run after apply: code %d out %q", code, out)
	}
	code, out, _ = maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 0 || !strings.Contains(out, "nothing to do") {
		t.Errorf("second run: code %d out %q", code, out)
	}
	if again := snap(t, dir); !again.equal(after) {
		t.Error("second run changed files")
	}
	// never commits
	if n := git(t, dir, "rev-list", "--all", "--count"); n != "0" {
		t.Errorf("unexpected commits: %s", n)
	}
}

func TestMigrateMissingConfigIsSkipped(t *testing.T) {
	dir := maintRepo(t, map[string]string{"TASKS.md": string(readCase(t, "four-col", "in", "TASKS.md"))})
	code, out, errOut := maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 0 || !strings.Contains(out, "config.md not found") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(dir, "prds", "config.md")); err == nil {
		t.Error("config.md was created")
	}
}

func TestMigrateInvalidConfigValueIsNotWork(t *testing.T) {
	dir := maintRepo(t, map[string]string{"TASKS.md": string(readCase(t, "four-col", "in", "TASKS.md")),
		"config.md": string(readFixture(t, "real-config.md")) + ""})
	cfg := strings.Replace(readPrds(t, dir, "config.md"), "advisor_mode: always", "advisor_mode: sometimes", 1)
	writeConcurrent(t, dir, "config.md", cfg)
	if code, _, e := maintRun(t, "migrate", "--dir", dir, "--apply"); code != 0 {
		t.Fatal(e)
	}
	code, out, _ := maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 0 || !strings.Contains(out, "nothing to do") || !strings.Contains(out, "invalid value left alone") {
		t.Errorf("second run: %d %q", code, out)
	}
	if readPrds(t, dir, "config.md") != cfg {
		t.Error("invalid value was rewritten")
	}
}

// Free text in config.md does not stop the config step: the missing keys are
// added around it and the text is kept.
func TestMigrateConfigWithFreeText(t *testing.T) {
	dir := maintRepo(t, map[string]string{"TASKS.md": string(readCase(t, "four-col", "in", "TASKS.md")),
		"config.md": "## Notes\nfree text without a colon\n"})
	code, out, errOut := maintRun(t, "migrate", "--dir", dir, "--apply")
	if code != 0 || !strings.Contains(out, "config: kept as text (not key: value): config.md line 2\n") ||
		!strings.Contains(out, "config: did add advisor_mode: always") {
		t.Fatalf("code %d out %q err %q", code, out, errOut)
	}
	cfg := readPrds(t, dir, "config.md")
	if !strings.HasPrefix(cfg, "## Notes\nfree text without a colon\n") || !strings.Contains(cfg, "\nadvisor_mode: always") {
		t.Errorf("config.md = %q", cfg)
	}
	if !strings.Contains(readPrds(t, dir, "TASKS.md"), "| # | Task | PRD | Status | Notes |") {
		t.Error("TASKS.md not migrated")
	}
}

// TestMigrateConcurrentChangeRefuses races a writer at migrate.before-recheck,
// once per file, and checks migrate refuses and writes nothing.
func TestMigrateConcurrentChangeRefuses(t *testing.T) {
	for _, file := range []string{"TASKS.md", "TASKS-archive.md", "config.md"} {
		t.Run(file, func(t *testing.T) {
			dir := migrateFixture(t)
			before := snap(t, dir)
			orig := readPrds(t, dir, file)
			concurrent := orig + "\nconcurrent edit\n"
			setTestHook(t, "migrate.before-recheck", func() { writeConcurrent(t, dir, file, concurrent) })
			code, _, errOut := maintRun(t, "migrate", "--dir", dir, "--apply")
			if code != 1 || !strings.Contains(errOut, "changed while migrating") {
				t.Fatalf("code %d err %q", code, errOut)
			}
			requireRolledBack(t, dir, before, file, concurrent, orig, true)
		})
	}
}

func TestMigrateJSON(t *testing.T) {
	dir := migrateFixture(t)
	code, out, errOut := maintRun(t, "migrate", "--dir", dir, "--json")
	if code != 0 {
		t.Fatal(errOut)
	}
	var res migrateResult
	if err := json.Unmarshal([]byte(out), &res); err != nil {
		t.Fatal(err)
	}
	if res.NothingToDo || res.Applied || len(res.Changes) == 0 || len(res.Folders) != 4 || res.Stats.StatusesMapped == 0 {
		t.Errorf("%+v", res)
	}
	if code, _, _ := maintRun(t, "migrate", "--dir", dir, "extra"); code != 2 {
		t.Errorf("stray argument: code %d", code)
	}
}

// The code-span repair is reported on the rows it applies to and no others,
// and a backtick run that is never closed, or closed by a run of another
// length, does not hide a cell boundary.
func TestMigrateCodeSpanRepairIsReportedPerRow(t *testing.T) {
	plan, err := planMigrate(readCase(t, "code-span", "in", "TASKS.md"), nil)
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, c := range plan.Changes {
		if strings.Contains(c.Detail, `escaped "|" inside a code span`) {
			got[c.ID] = true
		}
	}
	want := map[string]bool{"1.1": true, "1.2": true, "1.5": true, "2.1": true}
	if !maps.Equal(got, want) {
		t.Errorf("rows reported as escaped = %v, want %v", got, want)
	}
	for _, tc := range []struct{ line, task, status string }{
		{"| 9.1 | t `` x | | TODO ` | n | x |", "t `` x", "TODO `"},   // runs of 2 and 1 do not pair
		{"| 9.2 | t ` | | TODO ` | n | x |", "t `", "TODO `"},         // span would leave too few cells
		{"| 9.3 | t ` a | b `` c | | TODO | n |", "t ` a", ""},        // a run of 1 is not closed by a run of 2
		{"| 9.4 | a `` b | `c|d` | TODO | n | x |", "a `` b", "TODO"}, // a lone run stays whole; `c|d` is still a span
	} {
		tf, err := ParseTasks([]byte("## Phase 9: X\n\n| # | Task | PRD | Status | Notes |\n|---|---|---|---|---|\n" + tc.line + "\n"))
		if err != nil {
			t.Fatal(err)
		}
		id := strings.Fields(tc.line)[1]
		if r := tf.Row(id); r == nil || r.Task != tc.task || r.Status != tc.status {
			t.Errorf("%s = %+v, want task %q status %q", id, r, tc.task, tc.status)
		}
	}
}

// migrateTwice plans a migration and plans it again on the output; it fails
// the test if either run errors, the second run still changes anything, or
// the two runs list a different number of decisions.
func migrateTwice(t *testing.T, tasks, archive string) (plan, again *migratePlan) {
	t.Helper()
	plan, err := planMigrate([]byte(tasks), []byte(archive))
	if err != nil {
		t.Fatal(err)
	}
	again, err = planMigrate(plan.Tasks, plan.Archive)
	if err != nil {
		t.Fatal(err)
	}
	if again.changed() {
		t.Errorf("second run still changes: %+v", again.Changes)
	}
	if len(again.Decisions) != len(plan.Decisions) {
		t.Errorf("decisions %d then %d", len(plan.Decisions), len(again.Decisions))
	}
	return plan, again
}

func TestMigratePromotesH1PhaseHeadings(t *testing.T) {
	arch := func(heads ...string) string {
		var b strings.Builder
		b.WriteString("# Tasks Archive\n")
		for _, h := range heads {
			n := strings.TrimSuffix(strings.Fields(h)[2], ":")
			b.WriteString("\n" + h + "\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n")
			b.WriteString("| " + n + ".1 | T | | DONE (2026-03-01) | |\n")
		}
		return b.String()
	}
	stub := func(n, name string) string {
		return "## Phase " + n + ": " + name + " — 1 task completed 2026-03-01 (see [TASKS-archive.md](TASKS-archive.md))\n"
	}
	cur := "# Tasks\n\n## Phase 20: Current\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 20.1 | A | | TODO | |\n\n"
	tests := []struct {
		name, tasks, archive string
		want, wantNot        []string // archive headings
		wantTasks            []string // TASKS.md headings
		linked               bool     // every collapsed stub names an archive phase
		detail               string   // a change reported with exactly this text
	}{
		{"matching stub", cur + stub("13", "A"), arch("# Phase 13: A"),
			[]string{"## Phase 13: A"}, []string{"# Phase 13: A", "## Phase 21: Phase 13: A"}, nil, true,
			`"# Phase 13: A" -> "## Phase 13: A" (promoted in place)`},
		{"free number", cur, arch("# Phase 15: C"),
			[]string{"## Phase 15: C"}, []string{"# Phase 15: C", "## Phase 21: Phase 15: C"}, nil, true, ""},
		{"stub with another name", cur + stub("13", "Other"), arch("# Phase 13: A"),
			[]string{"# Phase 13: A", "## Phase 21: Phase 13: A"}, []string{"## Phase 13: A"}, nil, false, ""},
		{"used by a different heading", cur + "## Phase 13: Other\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 13.1 | X | | TODO | |\n",
			arch("# Phase 13: A"),
			[]string{"# Phase 13: A", "## Phase 21: Phase 13: A"}, []string{"## Phase 13: A"}, nil, true, ""},
		{"level-2 near miss with matching stub", cur + stub("13", "A"), "# Tasks Archive\n\n## Phase 13 — A\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 13.1 | T | | DONE (2026-03-01) | |\n",
			[]string{"## Phase 13: A"}, []string{"## Phase 13 — A", "## Phase 21: Phase 13 — A"}, nil, true,
			`"## Phase 13 — A" -> "## Phase 13: A"`},
		{"stub claimed once", cur + stub("13", "A"), arch("# Phase 13: A", "# Phase 13: A"),
			[]string{"## Phase 13: A", "# Phase 13: A", "## Phase 21: Phase 13: A"}, nil, nil, true, ""},
		{"level-1 heading in TASKS.md", cur + "# Phase 3: Foo\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n| 3.1 | X | | TODO | |\n",
			arch(), nil, nil, []string{"## Phase 3: Foo"}, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, _ := migrateTwice(t, tt.tasks, tt.archive)
			got, gotTasks := headingLines(plan.Archive), headingLines(plan.Tasks)
			for _, w := range tt.want {
				if !slices.Contains(got, w) {
					t.Errorf("archive headings %q lack %q", got, w)
				}
			}
			for _, w := range tt.wantNot {
				if slices.Contains(got, w) {
					t.Errorf("archive headings %q contain unwanted %q", got, w)
				}
			}
			for _, w := range tt.wantTasks {
				if !slices.Contains(gotTasks, w) {
					t.Errorf("TASKS.md headings %q lack %q", gotTasks, w)
				}
				if h1 := "#" + strings.TrimPrefix(w, "##"); slices.Contains(gotTasks, h1) {
					t.Errorf("TASKS.md headings %q keep %q", gotTasks, h1)
				}
			}
			if tt.detail != "" && !slices.ContainsFunc(plan.Changes, func(c migrateChange) bool { return c.Detail == tt.detail }) {
				t.Errorf("no change reported as %q: %+v", tt.detail, plan.Changes)
			}
			if tt.linked {
				collapsedStubsLink(t, plan.Tasks, plan.Archive)
			}
		})
	}
}

func TestMigrateHeldPhaseSuffixHeadings(t *testing.T) {
	const hdr = "| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n"
	cur := "# Tasks\n\n## Phase 20: Current\n\n" + hdr + "| 20.1 | A | | TODO | |\n\n"
	stub := func(h string) string {
		return h + " — 1 task completed 2026-03-01 (see [TASKS-archive.md](TASKS-archive.md))\n"
	}
	sect := func(h, rows string) string {
		return "# Tasks Archive\n\n" + h + "\n\n" + hdr + rows
	}
	rows := "| 15.1 | T | | DONE (2026-03-01) | |\n"
	tests := []struct {
		name, tasks, archive string
		heads                []string // heading lines that must survive byte-identical
		decisions            int      // decisions mentioning "###" and "Phase 15"
		normalised           string   // text that must appear in the archive output, if set
		same                 bool     // every heading line of both files is unchanged
	}{
		{"level-2 stub and section", cur + stub("## Phase 15 follow-up: N"), sect("## Phase 15 follow-up: N", rows),
			[]string{"## Phase 15 follow-up: N — 1 task completed 2026-03-01 (see [TASKS-archive.md](TASKS-archive.md))", "## Phase 15 follow-up: N"}, 2, "", true},
		{"level-1 section", cur, sect("# Phase 15 follow-up: N", rows),
			[]string{"# Phase 15 follow-up: N"}, 1, "", true},
		{"rows are still normalised", cur,
			sect("## Phase 15 follow-up: N", "| 15.1 | T | | DONE (2026-03-01) | |\n| 15.2 | U | | DEFERRED | |\n"),
			[]string{"## Phase 15 follow-up: N"}, 1, "| 15.2 | U | | BLOCKED", true},
		{"no rows and not a stub", cur + "## Phase 15 follow-up: notes\n", "# Tasks Archive\n",
			[]string{"## Phase 15 follow-up: notes"}, 0, "", true},
		{"colon form is untouched", cur, sect("## Phase 15: N", rows), []string{"## Phase 15: N"}, 0, "", true},
		{"em dash form is renumbered", cur, sect("## Phase 15 — N", rows), []string{"## Phase 15: N"}, 0, "", false},
		{"separator form with a colon in the name", cur, sect("## Phase 15 — N: part two", rows), []string{"## Phase 15: N: part two"}, 0, "", false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, _ := migrateTwice(t, tt.tasks, tt.archive)
			got := append(headingLines(plan.Tasks), headingLines(plan.Archive)...)
			if in := append(headingLines([]byte(tt.tasks)), headingLines([]byte(tt.archive))...); tt.same && !slices.Equal(got, in) {
				t.Errorf("headings changed:\n got %q\nwant %q", got, in)
			}
			for _, h := range tt.heads {
				if !slices.Contains(got, h) {
					t.Errorf("headings %q lack %q", got, h)
				}
			}
			for _, h := range got {
				if strings.Contains(h, ": Phase 15 follow-up") {
					t.Errorf("heading %q was renumbered", h)
				}
			}
			var n int
			for _, d := range plan.Decisions {
				if strings.Contains(d.Detail, "###") && strings.Contains(d.Detail, "Phase 15") {
					n++
				}
				if strings.Contains(d.Detail, "has no matching heading") {
					t.Errorf("extra stub decision: %+v", d)
				}
			}
			if n != tt.decisions {
				t.Errorf("held decisions = %d, want %d: %+v", n, tt.decisions, plan.Decisions)
			}
			if plan.Stats.Decisions != len(plan.Decisions) {
				t.Errorf("Stats.Decisions = %d, want %d", plan.Stats.Decisions, len(plan.Decisions))
			}
			if tt.normalised != "" && !strings.Contains(string(plan.Archive), tt.normalised) {
				t.Errorf("archive lacks %q:\n%s", tt.normalised, plan.Archive)
			}
		})
	}

	t.Run("unrelated unphased row still fails", func(t *testing.T) {
		// planMigrate numbers a leading table itself, so call the check directly.
		held := "## Phase 15 follow-up: N\n\n" + hdr + rows
		stray := "# Tasks Archive\n\n" + hdr + "| 9.1 | Stray | | DONE (2026-03-01) | |\n\n" + held
		if err := verifyMigrated(&migratePlan{Archive: []byte(held)}, nil, []byte(held), nil); err != nil {
			t.Errorf("held rows rejected: %v", err)
		}
		if err := verifyMigrated(&migratePlan{Archive: []byte(stray)}, nil, []byte(stray), nil); err == nil {
			t.Error("unphased row outside a held heading accepted")
		}
	})
}

func TestMigrateDuplicateStaleHint(t *testing.T) {
	doc := func(title string, statuses ...string) string {
		var b strings.Builder
		b.WriteString("# " + title + "\n\n## Phase 33: Dupes\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n")
		for _, s := range statuses {
			b.WriteString("| 33.7 | Task | | " + s + " | |\n")
		}
		return b.String()
	}
	const base = "duplicate task id at "
	tests := []struct {
		name    string
		tasks   string
		archive string
		want    string
	}{
		{"tasks TODO archive DONE", doc("Tasks", "TODO"), doc("Tasks Archive", "DONE (2026-03-01)"),
			base + "TASKS.md:7, TASKS-archive.md:7; the archive copy at TASKS-archive.md:7 is likely stale"},
		{"tasks PARTIAL archive DONE", doc("Tasks", "PARTIAL"), doc("Tasks Archive", "DONE"),
			base + "TASKS.md:7, TASKS-archive.md:7; the archive copy at TASKS-archive.md:7 is likely stale"},
		{"tasks unrecognised status", doc("Tasks", "maybe"), doc("Tasks Archive", "DONE"),
			base + "TASKS.md:7, TASKS-archive.md:7; the archive copy at TASKS-archive.md:7 is likely stale"},
		{"tasks DONE with date", doc("Tasks", "DONE (2026-03-01)"), doc("Tasks Archive", "DONE"),
			base + "TASKS.md:7, TASKS-archive.md:7"},
		{"tasks SUPERSEDED maps to DONE", doc("Tasks", "SUPERSEDED"), doc("Tasks Archive", "DONE"),
			base + "TASKS.md:7, TASKS-archive.md:7"},
		{"both copies in tasks", doc("Tasks", "TODO", "TODO"), doc("Tasks Archive"),
			base + "TASKS.md:7, TASKS.md:8"},
		{"both copies in archive", doc("Tasks"), doc("Tasks Archive", "TODO", "DONE"),
			base + "TASKS-archive.md:7, TASKS-archive.md:8"},
		{"three copies", doc("Tasks", "TODO", "TODO"), doc("Tasks Archive", "DONE"),
			base + "TASKS.md:7, TASKS.md:8, TASKS-archive.md:7"},
		{"three copies, two in archive", doc("Tasks", "TODO"), doc("Tasks Archive", "DONE", "DONE"),
			base + "TASKS.md:7, TASKS-archive.md:7, TASKS-archive.md:8"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			plan, err := planMigrate([]byte(tt.tasks), []byte(tt.archive))
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			for _, d := range plan.Decisions {
				if d.ID == "33.7" && strings.HasPrefix(d.Detail, base) {
					got = append(got, d.Detail)
				}
			}
			if len(got) != 1 || got[0] != tt.want {
				t.Errorf("decisions %q, want [%q]", got, tt.want)
			}
		})
	}
}

// TestMigrateDecisionRowsNotRepaired checks that a row listed under needs a
// decision is not also repaired in the same run.
func TestMigrateDecisionRowsNotRepaired(t *testing.T) {
	const canon = "## Phase 1: P\n\n| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n"
	const four = "## Phase 1: P\n\n| # | Task | Status | Notes |\n|---|------|--------|-------|\n"
	const needs = "## Phase 1: P\n\n| # | Task | Status | Needs | Notes |\n|---|------|--------|-------|-------|\n"
	const notesFirst = "## Phase 1: P\n\n| # | Task | Notes | Status |\n|---|------|-------|--------|\n"
	const movedSuffix = "; the table conversion only moved its cells into the canonical columns"
	tests := []struct {
		name          string
		tasks         string
		archive       string
		wantTasks     []string // exact lines present in the migrated TASKS.md
		wantArchive   []string
		absent        []string // exact lines that must not appear in TASKS.md
		decisionID    string   // "" for no decision
		decisionLine  int      // 1-based line in TASKS.md, 0 to skip
		decisionHas   string
		decisionLacks string
		wantErr       string
	}{
		{name: "unrecognised status with a code-span pipe",
			tasks:     canon + "| 1.1 | Add `a|b` | | maybe | |\n",
			wantTasks: []string{"| 1.1 | Add `a|b` | | maybe | |"}, absent: []string{"| 1.1 | Add `a\\|b` | | maybe | |"},
			decisionID: "1.1", decisionLine: 5, decisionHas: `status "maybe" is not recognised`, decisionLacks: movedSuffix},
		{name: "duplicate id in both files",
			tasks:       canon + "| 1.1 | Add `a|b` | | todo | |\n",
			archive:     canon + "| 1.1 | Add `a|b` | | todo | |\n",
			wantTasks:   []string{"| 1.1 | Add `a|b` | | todo | |"},
			wantArchive: []string{"| 1.1 | Add `a|b` | | todo | |"},
			decisionID:  "1.1", decisionLine: 5, decisionHas: "duplicate task id at TASKS.md:5, TASKS-archive.md:5", decisionLacks: movedSuffix},
		{name: "short row with an empty status stays short",
			tasks:     canon + "| 1.2 | Two cells | |\n",
			wantTasks: []string{"| 1.2 | Two cells | |"}, decisionID: "1.2", decisionLine: 5, decisionHas: "is not recognised"},
		{name: "overflow after Notes with an unrecognised status",
			tasks:     canon + "| 1.3 | T | | maybe | n | extra |\n",
			wantTasks: []string{"| 1.3 | T | | maybe | n | extra |"}, decisionID: "1.3", decisionLine: 5, decisionHas: `status "maybe"`},
		{name: "four-column table moves cells only",
			tasks:      four + "| 1.1 | Add `a|b` | maybe | n |\n",
			wantTasks:  []string{canonicalHeader, "| 1.1 | Add `a|b` | | maybe | n |"},
			decisionID: "1.1", decisionLine: 5, decisionHas: `status "maybe" is not recognised; left as is` + movedSuffix + "; the row was not repaired", decisionLacks: "needs moved"},
		{name: "four-column duplicate keeps its status text",
			tasks:       four + "| 1.1 | T | todo | n |\n",
			archive:     canon + "| 1.1 | T | | DONE | |\n",
			wantTasks:   []string{"| 1.1 | T | | todo | n |"},
			wantArchive: []string{"| 1.1 | T | | DONE | |"},
			decisionID:  "1.1", decisionLine: 5, decisionHas: "duplicate task id at TASKS.md:5, TASKS-archive.md:5; the archive copy at TASKS-archive.md:5 is likely stale" + movedSuffix},
		{name: "needs table moves Needs into Notes",
			tasks:      needs + "| 1.1 | T | maybe | 1.0, foo | n |\n",
			wantTasks:  []string{"| 1.1 | T | | maybe | n; needs: 1.0; needs-text: foo |"},
			decisionID: "1.1", decisionLine: 5, decisionHas: movedSuffix + " (needs moved into Notes); the row was not repaired"},
		{name: "one extra cell becomes the new Notes column",
			tasks:      "## Phase 1: P\n\n| # | Task | Status |\n|---|------|--------|\n| 1.1 | T | maybe | see `a|b` |\n",
			wantTasks:  []string{"| 1.1 | T | | maybe | see `a|b` |"},
			decisionID: "1.1", decisionLine: 5, decisionHas: movedSuffix + "; the row was not repaired"},
		{name: "two extra cells in a table without Notes",
			tasks:   "## Phase 1: P\n\n| # | Task | Status |\n|---|------|--------|\n| 1.1 | T | maybe | x | y |\n",
			wantErr: "TASKS.md:5"},
		{name: "needs moved beside a code-span pipe in Notes",
			tasks:      needs + "| 1.1 | T | maybe | 1.0 | see `a|b` |\n",
			wantTasks:  []string{"| 1.1 | T | | maybe | see `a|b`; needs: 1.0 |"},
			decisionID: "1.1", decisionLine: 5, decisionHas: " (needs moved into Notes)"},
		{name: "needs text with an escaped pipe stays escaped",
			tasks:      needs + "| 1.1 | T | maybe | a\\|b | n |\n",
			wantTasks:  []string{"| 1.1 | T | | maybe | n; needs-text: a\\|b |"},
			decisionID: "1.1", decisionLine: 5, decisionHas: " (needs moved into Notes)"},
		{name: "overflow in a table that must be converted",
			tasks:   notesFirst + "| 1.1 | T | n | maybe | x |\n",
			wantErr: "TASKS.md:5"},
		{name: "repairable row without a decision is still repaired",
			tasks:     canon + "| 1.1 | Add `a|b` | | TODO | |\n| 1.2 | T | | todo | |\n",
			wantTasks: []string{"| 1.1 | Add `a\\|b` | | TODO | |", "| 1.2 | T | | TODO | was: todo |"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.wantErr != "" {
				_, err := planMigrate([]byte(tt.tasks), []byte(tt.archive))
				if err == nil || !strings.Contains(err.Error(), tt.wantErr) || !strings.Contains(err.Error(), "needs a decision") {
					t.Fatalf("err = %v, want one naming %q and the decision", err, tt.wantErr)
				}
				return
			}
			plan, _ := migrateTwice(t, tt.tasks, tt.archive)
			for _, c := range []struct {
				doc  []byte
				want []string
			}{{plan.Tasks, tt.wantTasks}, {plan.Archive, tt.wantArchive}} {
				lines := strings.Split(string(c.doc), "\n")
				for _, w := range c.want {
					if !slices.Contains(lines, w) {
						t.Errorf("line %q missing from\n%s", w, c.doc)
					}
				}
			}
			for _, a := range tt.absent {
				if slices.Contains(strings.Split(string(plan.Tasks), "\n"), a) {
					t.Errorf("line %q must not appear", a)
				}
			}
			var got []migrateChange
			for _, d := range plan.Decisions {
				if d.ID == tt.decisionID {
					got = append(got, d)
				}
			}
			if tt.decisionID == "" {
				if len(plan.Decisions) != 0 {
					t.Errorf("decisions = %+v, want none", plan.Decisions)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("decisions for %s = %+v", tt.decisionID, got)
			}
			if tt.decisionLine != 0 && got[0].Line != tt.decisionLine {
				t.Errorf("decision line %d, want %d", got[0].Line, tt.decisionLine)
			}
			if !strings.Contains(got[0].Detail, tt.decisionHas) {
				t.Errorf("detail %q lacks %q", got[0].Detail, tt.decisionHas)
			}
			if tt.decisionLacks != "" && strings.Contains(got[0].Detail, tt.decisionLacks) {
				t.Errorf("detail %q must not contain %q", got[0].Detail, tt.decisionLacks)
			}
			for _, c := range plan.Changes {
				if c.ID == tt.decisionID && (c.Kind == kindRows || c.Kind == kindStatus) {
					t.Errorf("decision row also changed: %+v", c)
				}
			}
			if plan.Stats.StatusesMapped != 0 {
				t.Errorf("StatusesMapped = %d, want 0", plan.Stats.StatusesMapped)
			}
		})
	}
}

// collapsedStubsLink fails the test for a collapsed stub in tasks that has no
// archive phase with the same number and name.
func collapsedStubsLink(t *testing.T, tasks, archive []byte) {
	t.Helper()
	tf, err := ParseTasks(tasks)
	if err != nil {
		t.Fatal(err)
	}
	af, err := ParseTasks(archive)
	if err != nil {
		t.Fatal(err)
	}
	for _, p := range tf.Phases {
		if !p.Collapsed {
			continue
		}
		found := false
		for _, a := range af.Phases {
			found = found || (a.Number == p.Number && a.Name == p.Name)
		}
		if !found {
			t.Errorf("collapsed stub Phase %d: %s has no archive heading with that number and name", p.Number, p.Name)
		}
	}
}
