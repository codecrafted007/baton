package artifact

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "reviews", "abc1234-codex.md")

	meta := Metadata{
		BatonVersion:           "0.1.0",
		PromptVersion:          "reviewer/v1",
		Backend:                "codex",
		Model:                  "gpt-5",
		Commit:                 "abc1234",
		CommitMessageFirstLine: "Add rate limiter",
		CreatedAt:              time.Date(2026, 6, 25, 14, 30, 0, 0, time.UTC),
		DurationMS:             8421,
	}
	if err := Write(path, meta, "# Review by codex\n\nLooks good."); err != nil {
		t.Fatalf("Write: %v", err)
	}

	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("created file unreadable (dir not made?): %v", err)
	}
	s := string(got)

	if !strings.HasPrefix(s, "---\n") {
		t.Errorf("file should start with frontmatter fence, got:\n%s", s)
	}
	if c := strings.Count(s, "---\n"); c < 2 {
		t.Errorf("expected opening and closing frontmatter fences, found %d", c)
	}
	for _, want := range []string{
		"baton_version: 0.1.0",
		"prompt_version: reviewer/v1",
		"backend: codex",
		"model: gpt-5",
		"commit: abc1234",
		"duration_ms: 8421",
		"# Review by codex",
		"Looks good.",
	} {
		if !strings.Contains(s, want) {
			t.Errorf("artifact missing %q\n---\n%s", want, s)
		}
	}
	if !strings.HasSuffix(s, "\n") {
		t.Error("artifact should end with a newline")
	}
}

func TestWriteOmitsEmptyModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.md")
	if err := Write(path, Metadata{Backend: "claude"}, "body"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if strings.Contains(string(got), "model:") {
		t.Errorf("empty model should be omitted (omitempty), got:\n%s", got)
	}
}

func TestWriteIsDeterministic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "out.md")
	meta := Metadata{Backend: "codex", Commit: "abc"}

	if err := Write(path, meta, "BODY-ALPHA"); err != nil {
		t.Fatal(err)
	}
	if err := Write(path, meta, "BODY-BETA"); err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(path)
	if !strings.Contains(string(got), "BODY-BETA") || strings.Contains(string(got), "BODY-ALPHA") {
		t.Errorf("re-running should overwrite cleanly, got:\n%s", got)
	}
}
