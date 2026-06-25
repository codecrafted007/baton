package main

import (
	"errors"
	"testing"
)

var errSentinel = errors.New("sentinel")

func TestExtractVerdict(t *testing.T) {
	tests := []struct {
		name string
		body string
		want string
	}{
		{"trailing verdict", "blah blah\n\nVERDICT: request-changes\n", "request-changes"},
		{"verdict mid-text wins last", "VERDICT: approve\nmore\nVERDICT: block", "block"},
		{"absent", "no verdict here", ""},
		{"with surrounding space", "  VERDICT:   approve  ", "approve"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := extractVerdict(tt.body); got != tt.want {
				t.Errorf("extractVerdict = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestFirstLine(t *testing.T) {
	tests := []struct{ in, want string }{
		{"Add rate limiter\n\nBody", "Add rate limiter"},
		{"  single  ", "single"},
		{"", ""},
	}
	for _, tt := range tests {
		if got := firstLine(tt.in); got != tt.want {
			t.Errorf("firstLine(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestTranslateRange(t *testing.T) {
	if got := translateRange("staged"); got != "--staged" {
		t.Errorf("translateRange(staged) = %q, want --staged", got)
	}
	if got := translateRange("HEAD~1..HEAD"); got != "HEAD~1..HEAD" {
		t.Errorf("translateRange passthrough = %q", got)
	}
}

func TestHumanBytes(t *testing.T) {
	tests := []struct {
		n    int
		want string
	}{
		{500, "500 B"},
		{1536, "1.5 KB"},
		{2 * 1024 * 1024, "2.0 MB"},
	}
	for _, tt := range tests {
		if got := humanBytes(tt.n); got != tt.want {
			t.Errorf("humanBytes(%d) = %q, want %q", tt.n, got, tt.want)
		}
	}
}

func TestExitCode(t *testing.T) {
	if got := exitCode(fail(3, "hint", errSentinel)); got != 3 {
		t.Errorf("exitCode(exitError{3}) = %d, want 3", got)
	}
	if got := exitCode(errSentinel); got != 1 {
		t.Errorf("exitCode(plain) = %d, want 1", got)
	}
}
