package plugins

import (
	"os"
	"path/filepath"
	"testing"
)

func TestBuiltinFallbackWithCurrentCatalog(t *testing.T) {
	bounds := Bounds{Metadata: 1 << 20, Content: 16 << 20}
	root := t.TempDir()
	dirs := []string{root}
	fallback := Discover(dirs, bounds)
	if len(fallback) != 1 || fallback[0].Selection() != "builtin/1" {
		t.Fatal("expected embedded pack on an empty installation")
	}
	dest := filepath.Join(root, "builtin", "4")
	if err := os.MkdirAll(dest, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.CopyFS(dest, os.DirFS("../../plugins/builtin/4")); err != nil {
		t.Fatal(err)
	}
	current := Discover(dirs, bounds)
	if len(current) != 1 || current[0].Selection() != "builtin/4" {
		t.Fatal("embedded fallback should not appear alongside installed built-in")
	}
	if _, err := Resolve(dirs, bounds, fallback[0].Binding()); err != nil {
		t.Fatalf("old embedded binding: %v", err)
	}
}
