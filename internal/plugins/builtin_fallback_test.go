package plugins

import (
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"

	"tableTop/main/internal/app/model"
)

func TestBuiltinFallbackWithCurrentCatalog(t *testing.T) {
	bounds := Bounds{Metadata: 1 << 20, Content: 16 << 20}
	root := t.TempDir()
	dirs := []string{root}
	fallback := Discover(dirs, bounds)
	if len(fallback) != 1 || fallback[0].Selection() != "builtin/4" {
		t.Fatal("expected embedded pack on an empty installation")
	}
	pack := fallback[0]
	if !slices.Equal(pack.Statuses(), model.UnitStatuses()) {
		t.Fatal("default statuses differ from the embedded pack")
	}
	for _, key := range []string{"knight", "goblin"} {
		unit, ok := pack.UnitByID(StableID("builtin", "unit", key))
		if !ok || unit.Artwork == nil {
			t.Fatalf("missing embedded artwork reference for %s", key)
		}
		if data, err := pack.Image(*unit.Artwork); err != nil || len(data) == 0 {
			t.Fatalf("embedded %s portrait: %v", key, err)
		}
	}

	dest := filepath.Join(root, "builtin", "4")
	if err := os.CopyFS(dest, os.DirFS("../../plugins/builtin/4")); err != nil {
		t.Fatal(err)
	}
	current := Discover(dirs, bounds)
	if len(current) != 1 || current[0].root != dest || current[0].Binding() != pack.Binding() {
		t.Fatal("expected one installed built-in identical to the embedded pack")
	}
	if _, err := Resolve(dirs, bounds, pack.Binding()); err != nil {
		t.Fatalf("embedded binding with installed catalog: %v", err)
	}

	if got := Discover([]string{root, root}, bounds); len(got) != 0 {
		t.Fatal("embedded pack masked a duplicate version")
	}
	// Even a valid on-disk pack cannot substitute for a different fingerprint.
	if err := os.WriteFile(filepath.Join(dest, "maps.json"), []byte("[]\n\n"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := Resolve(dirs, bounds, pack.Binding()); err == nil {
		t.Fatal("accepted a changed built-in fingerprint")
	}
	if err := os.RemoveAll(filepath.Join(dest, "images")); err != nil {
		t.Fatal(err)
	}
	if got := Discover(dirs, bounds); len(got) != 0 {
		t.Fatal("embedded pack masked missing installed portraits")
	}
	if err := os.Remove(filepath.Join(dest, "plugin.json")); err != nil {
		t.Fatal(err)
	}
	if got := Discover(dirs, bounds); len(got) != 0 {
		t.Fatal("embedded pack masked an invalid installation")
	}
}

func TestBuiltinFallbackWithOtherInstalledVersions(t *testing.T) {
	bounds := Bounds{Metadata: 1 << 20, Content: 16 << 20}
	for _, version := range []int{1, 5} {
		t.Run(strconv.Itoa(version), func(t *testing.T) {
			// Model an operator-provided release without shipping historical packs.
			f := newPackFixture(t)
			f.manifest.ID, f.manifest.Version = "builtin", version
			f.write(t, "plugin.json", f.manifest)
			binding := f.pack(t).Binding()
			root := t.TempDir()
			if err := os.CopyFS(filepath.Join(root, "builtin", strconv.Itoa(version)), os.DirFS(f.dir)); err != nil {
				t.Fatal(err)
			}
			dirs := []string{root}
			latest, err := builtinBinding(dirs, bounds)
			if err != nil || latest.Version != max(4, version) {
				t.Fatalf("fresh board binding: %+v, %v", latest, err)
			}
			if _, err := Resolve(dirs, bounds, binding); err != nil {
				t.Fatalf("pinned external pack: %v", err)
			}
			if _, err := Resolve(nil, bounds, binding); err == nil {
				t.Fatal("missing external pack silently replaced by embedded version")
			}
			embedded, err := builtinBinding(nil, bounds)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Resolve(dirs, bounds, embedded); err != nil {
				t.Fatalf("pinned embedded pack: %v", err)
			}
		})
	}
}
