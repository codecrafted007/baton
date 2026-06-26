package main

import (
	"context"
	"errors"
	"os/exec"
	"strings"
	"testing"
)

func TestAvailabilityStatus(t *testing.T) {
	tests := []struct {
		name string
		ok   bool
		err  error
		want string
	}{
		{"available", true, nil, "available"},
		{"not found", false, exec.ErrNotFound, "not found on PATH"},
		{"wrapped not found", false, &exec.Error{Name: "codex", Err: exec.ErrNotFound}, "not found on PATH"},
		{"timeout", false, context.DeadlineExceeded, "probe timed out"},
		{"other error", false, errors.New("boom: detail"), "unavailable: boom: detail"},
		{"unavailable no error", false, nil, "unavailable"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := availabilityStatus(tt.ok, tt.err); got != tt.want {
				t.Errorf("availabilityStatus(%v, %v) = %q, want %q", tt.ok, tt.err, got, tt.want)
			}
		})
	}
}

func TestEditorArgv(t *testing.T) {
	tests := []struct {
		editor   string
		wantBin  string
		wantArgs string // space-joined
	}{
		{"vim", "vim", "/cfg"},
		{"code -w", "code", "-w /cfg"},
		{"emacsclient -c -a ''", "emacsclient", "-c -a '' /cfg"},
	}
	for _, tt := range tests {
		bin, args := editorArgv(tt.editor, "/cfg")
		if bin != tt.wantBin || strings.Join(args, " ") != tt.wantArgs {
			t.Errorf("editorArgv(%q) = %q, %v; want %q, %q", tt.editor, bin, args, tt.wantBin, tt.wantArgs)
		}
	}
}
