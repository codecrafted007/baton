package prompt

import (
	"strings"
	"testing"
)

func TestLoadKnown(t *testing.T) {
	tmpl, err := Load("reviewer/v1")
	if err != nil {
		t.Fatalf("Load(reviewer/v1): %v", err)
	}
	var buf strings.Builder
	if err := tmpl.Execute(&buf, map[string]string{"Diff": "x"}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(buf.String(), "VERDICT") {
		t.Errorf("reviewer template did not render expected content:\n%s", buf.String())
	}
}

func TestLoadMissing(t *testing.T) {
	if _, err := Load("reviewer/v999"); err == nil {
		t.Error("Load(missing) = nil error, want error")
	}
}
