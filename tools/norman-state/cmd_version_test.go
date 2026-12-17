package main

import "testing"

func TestVersion(t *testing.T) {
	orig := version
	t.Cleanup(func() { version = orig })

	tests := []struct {
		name     string
		set      string
		args     []string
		wantCode int
		wantOut  string
	}{
		{"default", "dev", nil, 0, "norman-state dev\n"},
		{"overridden", "abc123-dirty", nil, 0, "norman-state abc123-dirty\n"},
		{"extra arg", "dev", []string{"x"}, 2, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			version = tt.set
			code, out, _ := runCmd(append([]string{"version"}, tt.args...)...)
			if code != tt.wantCode || out != tt.wantOut {
				t.Errorf("got (%d, %q), want (%d, %q)", code, out, tt.wantCode, tt.wantOut)
			}
		})
	}
}
