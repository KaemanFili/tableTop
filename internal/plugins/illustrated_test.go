package plugins

import (
	"crypto/sha256"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestIllustratedEditions(t *testing.T) {
	root := filepath.Join("..", "..", "plugins")
	for _, tc := range []struct {
		id, previous, version string
		painted               bool
	}{
		{"builtin", "1", "2", false}, {"dnd-5e", "1", "2", false},
		{"daggerheart", "1", "3", false}, {"pathfinder-2e", "1", "3", false},
		{"daggerheart", "2", "4", false}, {"pathfinder-2e", "2", "4", false},
		{"builtin", "2", "3", true}, {"dnd-5e", "2", "3", true},
		{"daggerheart", "3", "5", true}, {"pathfinder-2e", "3", "5", true},
		{"daggerheart", "4", "6", true}, {"pathfinder-2e", "4", "6", true},
	} {
		t.Run(tc.id+"/"+tc.version, func(t *testing.T) {
			dir := filepath.Join(root, tc.id, tc.version)
			private := tc.version == "4" || tc.version == "6"
			if _, err := os.Stat(dir); private && os.IsNotExist(err) {
				t.Skip("optional private catalog not installed")
			}
			read := func(version, file string, dest any) {
				t.Helper()
				data, err := os.ReadFile(filepath.Join(root, tc.id, version, file))
				if err != nil {
					t.Fatal(err)
				}
				if err := json.Unmarshal(data, dest); err != nil {
					t.Fatal(err)
				}
			}
			var units, before []unitEntry
			read(tc.version, "units.json", &units)
			previousDir := filepath.Join(root, tc.id, tc.previous)
			if _, err := os.Stat(previousDir); !private || !os.IsNotExist(err) {
				if tc.painted {
					for _, file := range []string{"statuses.json", "maps.json"} {
						var old, current any
						read(tc.previous, file, &old)
						read(tc.version, file, &current)
						if !reflect.DeepEqual(old, current) {
							t.Fatalf("changed %s", file)
						}
					}
				}
				read(tc.previous, "units.json", &before)
				if len(before) != len(units) {
					t.Fatal("changed roster size")
				}
				for i, u := range units {
					old := before[i]
					if old.Key != u.Key || old.Name != u.Name || old.Size != u.Size || old.UnitType != u.UnitType {
						t.Fatalf("changed roster entry %q", old.Key)
					}
				}
			}
			seen := make(map[[32]byte]string)
			for i, u := range units {
				if !filepath.IsLocal(u.Image) || filepath.Dir(u.Image) != "images" {
					t.Fatalf("missing local portrait: %s", u.Key)
				}
				data, err := os.ReadFile(filepath.Join(dir, u.Image))
				if err != nil {
					t.Fatal(err)
				}
				hash := sha256.Sum256(data)
				if tc.painted && before != nil {
					old, err := os.ReadFile(filepath.Join(previousDir, before[i].Image))
					if err != nil {
						t.Fatal(err)
					}
					if sha256.Sum256(old) == hash {
						t.Fatalf("unchanged portrait: %s", u.Key)
					}
				}
				if other, ok := seen[hash]; ok {
					t.Fatalf("shared portrait: %s and %s", other, u.Key)
				}
				seen[hash] = u.Key
			}
		})
	}
}
