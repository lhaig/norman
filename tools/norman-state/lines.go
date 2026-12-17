package main

import "strings"

// splitLines splits data into lines without their "\n" terminators. The
// returned flag is true when data ended with a newline, so joinLines can
// restore the exact original bytes. Several trailing newlines come back as
// trailing empty lines.
func splitLines(data []byte) (lines []string, finalNewline bool) {
	s := string(data)
	if s == "" {
		return nil, false
	}
	finalNewline = strings.HasSuffix(s, "\n")
	s = strings.TrimSuffix(s, "\n")
	return strings.Split(s, "\n"), finalNewline
}

// joinLines is the inverse of splitLines.
func joinLines(lines []string, finalNewline bool) []byte {
	if len(lines) == 0 {
		return nil
	}
	s := strings.Join(lines, "\n")
	if finalNewline {
		s += "\n"
	}
	return []byte(s)
}
