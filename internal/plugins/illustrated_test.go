package plugins

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"image/jpeg"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
)

func TestIllustratedEditions(t *testing.T) {
	roots := Directories(filepath.Join("..", ".."))
	for _, tc := range []struct {
		selection, base         string
		units, files, portraits int
	}{
		// Related variants can share a painting. The private Pathfinder pack
		// also deduplicates the files themselves.
		{"builtin/4", "", 2, 2, 2},
		{"dnd-5e/5", "", 3617, 3617, 2433},
		{"daggerheart/9", "", 77, 77, 77},
		{"pathfinder-2e/7", "", 507, 507, 435},
		{"daggerheart/10", "daggerheart/9", 341, 341, 321},
		{"pathfinder-2e/9", "pathfinder-2e/7", 1397, 1196, 1196},
	} {
		t.Run(tc.selection, func(t *testing.T) {
			source := roots[0]
			if tc.base != "" {
				i := slices.IndexFunc(roots, func(root string) bool {
					_, err := os.Stat(filepath.Join(root, tc.selection))
					return !os.IsNotExist(err)
				})
				if i < 0 {
					t.Skip("optional private catalog not installed")
				}
				source = roots[i]
			}
			dir := filepath.Join(source, tc.selection)
			read := func(dir, file string, dest any) {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(dir, file))
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(data, dest); err != nil {
					t.Fatal(err)
				}
			}
			var units []unitEntry
			read(dir, "units.json", &units)
			if len(units) != tc.units {
				t.Fatalf("got %d units, want %d", len(units), tc.units)
			}
			byKey := make(map[string]unitEntry)
			names := make(map[string]bool)
			files := make(map[string]bool)
			portraits := make(map[[32]byte]bool)
			for _, u := range units {
				name := strings.ToLower(u.Name)
				if u.Key == "" || name == "" || byKey[u.Key].Key != "" || names[name] {
					t.Fatalf("missing or duplicate roster key or name: %q, %q", u.Key, u.Name)
				}
				byKey[u.Key], names[name] = u, true
				if !filepath.IsLocal(u.Image) || filepath.Dir(u.Image) != "images" {
					t.Fatalf("missing local portrait: %s", u.Key)
				}
				data, err := os.ReadFile(filepath.Join(dir, u.Image))
				if err != nil {
					t.Fatal(err)
				}
				cfg, err := jpeg.DecodeConfig(bytes.NewReader(data))
				if err != nil || cfg.Width != 224 || cfg.Height != 224 {
					t.Fatalf("expected a 224x224 JPEG portrait for %s, got %dx%d: %v", u.Key, cfg.Width, cfg.Height, err)
				}
				files[u.Image], portraits[sha256.Sum256(data)] = true, true
			}
			if len(files) != tc.files || len(portraits) != tc.portraits {
				t.Fatalf("got %d files and %d distinct portraits, want %d and %d", len(files), len(portraits), tc.files, tc.portraits)
			}
			if tc.base != "" {
				base := filepath.Join(roots[0], tc.base)
				var bundled []unitEntry
				read(base, "units.json", &bundled)
				for _, u := range bundled {
					if got, ok := byKey[u.Key]; !ok || got.Name != u.Name || got.Size != u.Size || got.UnitType != u.UnitType {
						t.Fatalf("missing or changed bundled roster entry %q", u.Key)
					}
				}
				for _, file := range []string{"statuses.json", "maps.json"} {
					var want, got any
					read(base, file, &want)
					read(dir, file, &got)
					if !reflect.DeepEqual(want, got) {
						t.Fatalf("private catalog changed %s", file)
					}
				}
			}
		})
	}
}
