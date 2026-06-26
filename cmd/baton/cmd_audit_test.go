package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestIsBinary(t *testing.T) {
	tests := []struct {
		name string
		data []byte
		want bool
	}{
		{"text", []byte("package main\n"), false},
		{"empty", []byte(""), false},
		{"has NUL", []byte("PK\x00\x04binary"), true},
	}
	for _, tt := range tests {
		if got := isBinary(tt.data); got != tt.want {
			t.Errorf("isBinary(%s) = %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestGatherFiles(t *testing.T) {
	root := t.TempDir()
	writeF(t, filepath.Join(root, "a.go"), "package a\n")         // 10 bytes
	writeF(t, filepath.Join(root, "b.go"), "package b\n")         // 10 bytes
	writeF(t, filepath.Join(root, "img.png"), "PK\x00\x01binary") // binary -> skipped

	files, total, skipped := gatherFiles(root, []string{"a.go", "b.go", "img.png", "missing.go"})

	if len(files) != 2 {
		t.Fatalf("got %d files, want 2 (text only): %+v", len(files), files)
	}
	if files[0].Path != "a.go" || files[1].Path != "b.go" {
		t.Errorf("order/paths wrong: %+v", files)
	}
	if total != 20 {
		t.Errorf("total = %d, want 20", total)
	}
	// img.png (binary) and missing.go (unreadable) both skipped.
	if len(skipped) != 2 {
		t.Errorf("skipped = %v, want img.png and missing.go", skipped)
	}
}

func writeF(t *testing.T, path, content string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}
