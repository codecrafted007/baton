package role

import (
	"strings"
	"testing"
)

func TestKnownRoles(t *testing.T) {
	if got := strings.Join(Known(), ","); got != "ask,auditor,explainer,reviewer" {
		t.Errorf("Known() = %v, want sorted ask,auditor,explainer,reviewer", got)
	}
}

func TestGetUnknownRole(t *testing.T) {
	_, err := Get("nope", "")
	if err == nil {
		t.Fatal("Get(unknown) = nil error, want error")
	}
	if !strings.Contains(err.Error(), "reviewer") {
		t.Errorf("error %q should list known roles", err)
	}
}

func TestReviewerRender(t *testing.T) {
	r, err := Get("reviewer", "")
	if err != nil {
		t.Fatalf("Get(reviewer): %v", err)
	}
	if r.PromptVersion() != "reviewer/v1" {
		t.Errorf("PromptVersion = %q", r.PromptVersion())
	}

	out, err := r.Render(Context{
		Diff:          "diff --git a/x b/x\n+added line",
		CommitMessage: "Add rate limiter",
		CommitHash:    "abc1234",
	})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{"abc1234", "Add rate limiter", "+added line", "VERDICT:"} {
		if !strings.Contains(out, want) {
			t.Errorf("rendered prompt missing %q\n---\n%s", want, out)
		}
	}
}

func TestReviewerExtraFiles(t *testing.T) {
	r, _ := Get("reviewer", "")

	// Without extra files, the "Project context" block is absent.
	without, _ := r.Render(Context{Diff: "d", CommitHash: "h"})
	if strings.Contains(without, "Project context") {
		t.Errorf("empty ExtraFiles should omit the Project context block\n%s", without)
	}

	// With extra files, both the marker and content appear.
	with, _ := r.Render(Context{
		Diff:       "d",
		CommitHash: "h",
		ExtraFiles: map[string]string{"CLAUDE.md": "house rules"},
	})
	if !strings.Contains(with, "Project context") || !strings.Contains(with, "CLAUDE.md") || !strings.Contains(with, "house rules") {
		t.Errorf("ExtraFiles not rendered:\n%s", with)
	}
}

func TestAskRender(t *testing.T) {
	r, err := Get("ask", "")
	if err != nil {
		t.Fatalf("Get(ask): %v", err)
	}
	out, err := r.Render(Context{UserQuestion: "is this idiomatic Go?"})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	if !strings.Contains(out, "is this idiomatic Go?") {
		t.Errorf("ask prompt missing the question:\n%s", out)
	}
}

func TestAuditorRender(t *testing.T) {
	r, err := Get("auditor", "")
	if err != nil {
		t.Fatalf("Get(auditor): %v", err)
	}
	out, err := r.Render(Context{Files: []SourceFile{
		{Path: "main.go", Content: "package main"},
		{Path: "util.go", Content: "package util"},
	}})
	if err != nil {
		t.Fatalf("Render: %v", err)
	}
	for _, want := range []string{"main.go", "package main", "util.go", "package util", "VERDICT:"} {
		if !strings.Contains(out, want) {
			t.Errorf("auditor prompt missing %q\n---\n%s", want, out)
		}
	}
}

func TestExplainerRenders(t *testing.T) {
	r, err := Get("explainer", "")
	if err != nil {
		t.Fatalf("Get(explainer): %v", err)
	}
	if _, err := r.Render(Context{Diff: "some diff"}); err != nil {
		t.Errorf("Render: %v", err)
	}
}
