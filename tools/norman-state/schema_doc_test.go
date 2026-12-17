package main

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

// TestSchemaMatchesMaintenanceDoc keeps the schema slice and the "Canonical
// config schema" table in norman/references/maintenance.md in step: same
// keys, sections and defaults, and the same allowed values for enum keys.
func TestSchemaMatchesMaintenanceDoc(t *testing.T) {
	data, err := os.ReadFile("../../norman/references/maintenance.md")
	if err != nil {
		t.Fatal(err)
	}
	doc := string(data)
	i := strings.Index(doc, "### Canonical config schema")
	if i < 0 {
		t.Fatal("maintenance.md has no Canonical config schema section")
	}
	tick := regexp.MustCompile("`([^`]*)`")
	rows := map[string][]string{} // key -> section, default, allowed cell
	for _, line := range strings.Split(doc[i:], "\n") {
		cells := strings.Split(strings.Trim(line, "| "), " | ")
		if !strings.HasPrefix(line, "| ") || len(cells) != 4 || !strings.HasPrefix(cells[1], "`") {
			continue
		}
		rows[strings.Trim(cells[1], "`")] = []string{cells[0], strings.Trim(cells[2], "`"), cells[3]}
	}
	if len(rows) == 0 {
		t.Fatal("no schema rows parsed from maintenance.md")
	}
	seen := 0
	for _, s := range schema {
		if s.Kind == kindProject {
			continue
		}
		seen++
		row, ok := rows[s.Key]
		if !ok {
			t.Errorf("%s is in config.go but not in the maintenance.md table", s.Key)
			continue
		}
		if row[0] != s.Section || row[1] != s.Default {
			t.Errorf("%s: doc has section %q default %q, config.go has %q %q", s.Key, row[0], row[1], s.Section, s.Default)
		}
		if s.Kind == kindEnum {
			var doc []string
			for _, m := range tick.FindAllStringSubmatch(row[2], -1) {
				doc = append(doc, m[1])
			}
			if strings.Join(doc, ",") != strings.Join(s.Allowed, ",") {
				t.Errorf("%s: doc allows %v, config.go allows %v", s.Key, doc, s.Allowed)
			}
		}
	}
	if seen != len(rows) {
		t.Errorf("maintenance.md table has %d keys, config.go has %d non-project keys", len(rows), seen)
	}
}
