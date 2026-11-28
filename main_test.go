package main

import (
	"bytes"
	"errors"
	"testing"
)

func TestRun(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		err    error
		code   int
		stderr string
	}{
		{name: "no arguments", code: 2, stderr: "usage: im-alter {ALIAS|INPUT_SOURCE_ID}\n"},
		{name: "multiple arguments", args: []string{"abc", "us"}, code: 2, stderr: "usage: im-alter {ALIAS|INPUT_SOURCE_ID}\n"},
		{name: "alias", args: []string{"abc"}},
		{name: "full ID", args: []string{"com.apple.keylayout.ABC"}},
		{name: "empty ID", args: []string{""}},
		{name: "selection failed", args: []string{"missing"}, err: errors.New("selection failed"), code: 1, stderr: "selection failed\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var stderr bytes.Buffer
			calls := 0
			code := run(tt.args, &stderr, func(id string) error {
				calls++
				if len(tt.args) != 1 || id != tt.args[0] {
					t.Fatalf("unexpected selection: %q", id)
				}
				return tt.err
			})
			wantCalls := 0
			if len(tt.args) == 1 {
				wantCalls = 1
			}
			if code != tt.code || stderr.String() != tt.stderr || calls != wantCalls {
				t.Fatalf("run = (%d, %q, %d calls), want (%d, %q, %d calls)", code, stderr.String(), calls, tt.code, tt.stderr, wantCalls)
			}
		})
	}
}
