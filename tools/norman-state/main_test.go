package main

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestDispatch(t *testing.T) {
	register("test-echo", command{summary: "echo args", run: func(args []string, _ io.Reader, stdout, _ io.Writer) int {
		stdout.Write([]byte(strings.Join(args, ",")))
		return 7
	}})
	defer delete(commands, "test-echo")

	tests := []struct {
		name     string
		args     []string
		wantCode int
		wantOut  string
		wantErr  string
	}{
		{"no args", nil, 2, "", "usage: norman-state"},
		{"help", []string{"help"}, 2, "", "test-echo"},
		{"unknown", []string{"nope"}, 2, "", `unknown command "nope"`},
		{"runs command", []string{"test-echo", "a", "b"}, 7, "a,b", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errb bytes.Buffer
			if got := dispatch(tt.args, nil, &out, &errb); got != tt.wantCode {
				t.Fatalf("code = %d, want %d", got, tt.wantCode)
			}
			if out.String() != tt.wantOut {
				t.Errorf("stdout = %q, want %q", out.String(), tt.wantOut)
			}
			if tt.wantErr != "" && !strings.Contains(errb.String(), tt.wantErr) {
				t.Errorf("stderr = %q, want it to contain %q", errb.String(), tt.wantErr)
			}
		})
	}
}

func TestRegisterDuplicatePanics(t *testing.T) {
	register("test-dup", command{})
	defer delete(commands, "test-dup")
	defer func() {
		if recover() == nil {
			t.Fatal("expected panic on duplicate register")
		}
	}()
	register("test-dup", command{})
}
