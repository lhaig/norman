package main

import (
	"fmt"
	"strings"
)

const diffContext = 3

// diffMaxCells bounds the line-by-line comparison; a larger change is shown as
// one block of removed then added lines.
const diffMaxCells = 40_000_000

type diffOp struct {
	op   byte // ' ', '-' or '+'
	text string
}

// unifiedDiff renders the difference between old and new as a unified diff
// with the file labelled name, or "" when they are equal.
func unifiedDiff(name string, oldData, newData []byte) string {
	a, _ := splitLines(oldData)
	b, _ := splitLines(newData)
	ops := diffLines(a, b)
	var hunks []string
	for i := 0; i < len(ops); {
		if ops[i].op == ' ' {
			i++
			continue
		}
		start := max(i-diffContext, 0)
		end := i
		for j := i; j < len(ops); j++ {
			if ops[j].op != ' ' {
				end = j + 1
			} else if j-end >= 2*diffContext {
				break
			}
		}
		end = min(end+diffContext, len(ops))
		hunks = append(hunks, renderHunk(ops, start, end))
		i = end
	}
	if len(hunks) == 0 {
		return ""
	}
	return fmt.Sprintf("--- a/prds/%s\n+++ b/prds/%s\n%s", name, name, strings.Join(hunks, ""))
}

// renderHunk renders ops[start:end]; the line numbers are found by counting
// the context and removed (old) and context and added (new) lines before it.
func renderHunk(ops []diffOp, start, end int) string {
	oldLine, newLine := 1, 1
	for _, o := range ops[:start] {
		if o.op != '+' {
			oldLine++
		}
		if o.op != '-' {
			newLine++
		}
	}
	var oldN, newN int
	var body strings.Builder
	for _, o := range ops[start:end] {
		if o.op != '+' {
			oldN++
		}
		if o.op != '-' {
			newN++
		}
		body.WriteString(string(o.op) + o.text + "\n")
	}
	if oldN == 0 {
		oldLine--
	}
	if newN == 0 {
		newLine--
	}
	return fmt.Sprintf("@@ -%d,%d +%d,%d @@\n%s", oldLine, oldN, newLine, newN, body.String())
}

// diffLines returns the edit script turning a into b, from the longest common
// subsequence of the lines left after trimming the common head and tail.
func diffLines(a, b []string) []diffOp {
	pre := 0
	for pre < len(a) && pre < len(b) && a[pre] == b[pre] {
		pre++
	}
	suf := 0
	for suf < len(a)-pre && suf < len(b)-pre && a[len(a)-1-suf] == b[len(b)-1-suf] {
		suf++
	}
	var ops []diffOp
	for _, l := range a[:pre] {
		ops = append(ops, diffOp{' ', l})
	}
	ma, mb := a[pre:len(a)-suf], b[pre:len(b)-suf]
	ops = append(ops, diffMiddle(ma, mb)...)
	for _, l := range a[len(a)-suf:] {
		ops = append(ops, diffOp{' ', l})
	}
	return ops
}

func diffMiddle(a, b []string) []diffOp {
	var ops []diffOp
	if len(a)*len(b) > diffMaxCells {
		for _, l := range a {
			ops = append(ops, diffOp{'-', l})
		}
		for _, l := range b {
			ops = append(ops, diffOp{'+', l})
		}
		return ops
	}
	// lcs[i][j] is the common subsequence length of a[i:] and b[j:].
	w := len(b) + 1
	lcs := make([]uint32, (len(a)+1)*w)
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i*w+j] = lcs[(i+1)*w+j+1] + 1
			} else {
				lcs[i*w+j] = max(lcs[(i+1)*w+j], lcs[i*w+j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case lcs[(i+1)*w+j] >= lcs[i*w+j+1]:
			ops = append(ops, diffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	for ; i < len(a); i++ {
		ops = append(ops, diffOp{'-', a[i]})
	}
	for ; j < len(b); j++ {
		ops = append(ops, diffOp{'+', b[j]})
	}
	return ops
}
