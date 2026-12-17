package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode"
)

func init() {
	register("add-phase", command{
		summary: "append a phase and its task rows (JSON on stdin) to prds/TASKS.md",
		run:     runAddPhase,
	})
}

const maxPhaseInput = 1 << 20

// prdFolders are the folders under prds/ a task row may link into.
var prdFolders = []string{"research", "backlog", "active", "done"}

type newPhaseInput struct {
	Name  string        `json:"name"`
	Tasks []newTaskItem `json:"tasks"`
}

type newTaskItem struct {
	Task  string `json:"task"`
	PRD   string `json:"prd"`
	Notes string `json:"notes"`
}

// phaseRepoDir parses the --dir flag shared by add-phase and import-prd and
// resolves the repository root. It prints the problem and returns ok false on
// failure.
func phaseRepoDir(name string, args []string, stderr io.Writer) (root string, rest []string, ok bool) {
	dir, fset, err := parseDirFlags(name, args, stderr, nil)
	if err != nil {
		return "", nil, false
	}
	root, _, err = resolveRepo(dir)
	if err != nil {
		failer(name, stderr)(err)
		return "", nil, false
	}
	return root, fset.Args(), true
}

func hasControl(s string) bool {
	return strings.IndexFunc(s, unicode.IsControl) >= 0
}

// validatePhaseInput checks the decoded input and trims names and tasks.
func validatePhaseInput(in *newPhaseInput, prdsDir string) error {
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return errors.New("name is required")
	}
	if hasControl(in.Name) {
		return errors.New("name must not contain control characters")
	}
	if collapsedHeadingRe.MatchString(in.Name) || strings.Contains(in.Name, " tasks completed ") {
		return errors.New("name must not look like a collapsed phase heading")
	}
	if len(in.Tasks) == 0 {
		return errors.New("tasks must not be empty")
	}
	for i := range in.Tasks {
		t := &in.Tasks[i]
		t.Task = strings.TrimSpace(t.Task)
		t.Notes = strings.TrimSpace(t.Notes)
		if t.Task == "" {
			return fmt.Errorf("task %d: task text is required", i+1)
		}
		if hasControl(t.Task) || hasControl(t.Notes) {
			return fmt.Errorf("task %d: task and notes must not contain control characters", i+1)
		}
		if t.PRD != "" {
			if err := validatePRDPath(t.PRD, prdsDir); err != nil {
				return fmt.Errorf("task %d: %w", i+1, err)
			}
		}
	}
	return nil
}

// validatePRDPath requires a clean relative path of the form folder/file
// under prds/, naming an existing regular file.
func validatePRDPath(p, prdsDir string) error {
	if filepath.IsAbs(p) || filepath.Clean(p) != p || strings.Contains(p, "..") {
		return fmt.Errorf("prd %q must be a clean relative path such as backlog/x.md", p)
	}
	if strings.ContainsAny(p, "()[]|\\") || strings.IndexFunc(p, func(r rune) bool { return unicode.IsSpace(r) || unicode.IsControl(r) }) >= 0 {
		return fmt.Errorf("prd %q contains characters that cannot be linked", p)
	}
	first, _, _ := strings.Cut(p, "/")
	known := false
	for _, f := range prdFolders {
		if first == f {
			known = true
		}
	}
	if !known || !strings.Contains(p, "/") {
		return fmt.Errorf("prd %q must start with research/, backlog/, active/ or done/ (relative to prds/)", p)
	}
	info, err := os.Stat(filepath.Join(prdsDir, filepath.FromSlash(p)))
	if err != nil || !info.Mode().IsRegular() {
		return fmt.Errorf("prd %q does not exist under prds/", p)
	}
	return nil
}

// loadOptionalTasks parses a task file; a missing file yields nil data.
func loadOptionalTasks(prdsDir, name string) (data []byte, tf *TaskFile, err error) {
	root, err := os.OpenRoot(prdsDir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	data, err = root.ReadFile(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil, &TaskFile{}, nil
	}
	if err != nil {
		return nil, nil, err
	}
	tf, err = ParseTasks(data)
	if err != nil {
		return nil, nil, fmt.Errorf("%s: %w", name, err)
	}
	return data, tf, nil
}

// RenderPhase renders "## Phase N: name" and its table, ending in a newline.
func RenderPhase(n int, name string, items []newTaskItem) string {
	var b strings.Builder
	fmt.Fprintf(&b, "## Phase %d: %s\n\n", n, name)
	b.WriteString("| # | Task | PRD | Status | Notes |\n|---|------|-----|--------|-------|\n")
	for i, it := range items {
		prd := ""
		if it.PRD != "" {
			prd = "[" + filepath.Base(it.PRD) + "](" + it.PRD + ")"
		}
		fmt.Fprintf(&b, "| %d.%d | %s | %s | TODO | %s |\n", n, i+1, escapeCell(it.Task), prd, escapeCell(it.Notes))
	}
	return b.String()
}

func runAddPhase(args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fail := failer("add-phase", stderr)
	dir, rest, ok := phaseRepoDir("add-phase", args, stderr)
	if !ok {
		return 1
	}
	if len(rest) != 0 {
		return fail(errors.New("unexpected arguments; the phase is read as JSON on stdin"))
	}
	dec := json.NewDecoder(io.LimitReader(stdin, maxPhaseInput))
	dec.DisallowUnknownFields()
	var in newPhaseInput
	if err := dec.Decode(&in); err != nil {
		return fail(fmt.Errorf("invalid JSON input: %w", err))
	}
	if err := dec.Decode(&struct{}{}); err != io.EOF {
		return fail(errors.New("invalid JSON input: trailing data after the object"))
	}
	prdsDir := filepath.Join(dir, "prds")
	if err := validatePhaseInput(&in, prdsDir); err != nil {
		return fail(err)
	}

	tasksPath := filepath.Join(prdsDir, "TASKS.md")
	existing, tf, err := loadOptionalTasks(prdsDir, "TASKS.md")
	if err != nil {
		return fail(err)
	}
	_, archive, err := loadOptionalTasks(prdsDir, "TASKS-archive.md")
	if err != nil {
		return fail(err)
	}
	n := 1
	for _, f := range []*TaskFile{tf, archive} {
		for _, p := range f.Phases {
			n = max(n, p.Number+1)
		}
	}

	var out bytes.Buffer
	if len(bytes.TrimSpace(existing)) == 0 {
		out.WriteString("# Tasks\n\n")
	} else {
		out.Write(bytes.TrimRight(existing, "\n"))
		out.WriteString("\n\n")
	}
	out.WriteString(RenderPhase(n, in.Name, in.Tasks))

	ids, err := checkRenderedPhase(out.Bytes(), n, in)
	if err != nil {
		return fail(err)
	}
	if err := WriteFileAtomic(tasksPath, out.Bytes(), 0o644); err != nil {
		return fail(err)
	}
	res, err := json.Marshal(struct {
		Phase int      `json:"phase"`
		IDs   []string `json:"ids"`
	}{n, ids})
	if err != nil {
		return fail(err)
	}
	fmt.Fprintf(stdout, "%s\n", res)
	return 0
}

// checkRenderedPhase re-parses the new file and confirms the new phase reads
// back as intended, returning the row ids.
func checkRenderedPhase(data []byte, n int, in newPhaseInput) ([]string, error) {
	tf, err := ParseTasks(data)
	if err != nil {
		return nil, fmt.Errorf("rendered TASKS.md does not parse: %w", err)
	}
	if len(tf.Phases) == 0 {
		return nil, errors.New("rendered TASKS.md has no phases")
	}
	p := tf.Phases[len(tf.Phases)-1]
	if p.Number != n || p.Name != in.Name || p.Collapsed || len(p.Rows) != len(in.Tasks) {
		return nil, errors.New("rendered phase does not read back as written")
	}
	ids := make([]string, len(p.Rows))
	for i, r := range p.Rows {
		want := fmt.Sprintf("%d.%d", n, i+1)
		if r.ID != want || r.Task != unescapeCell(in.Tasks[i].Task) || r.Notes != unescapeCell(in.Tasks[i].Notes) || r.PRDPath != in.Tasks[i].PRD {
			return nil, fmt.Errorf("rendered row %s does not read back as written", want)
		}
		ids[i] = r.ID
	}
	return ids, nil
}
