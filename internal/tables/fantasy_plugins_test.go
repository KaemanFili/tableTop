package tables

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"tableTop/main/internal/dice"
	"tableTop/main/internal/plugins"
)

func TestBundledFantasyTabletops(t *testing.T) {
	daggerheartDefaults := []string{
		"Hidden", "Restrained", "Vulnerable", "Poisoned", "Cursed", "Ignited", "Exiled", "Protected",
		"Entranced", "Enveloped", "Dazed", "Rooted", "Marked", "Chilled", "Trapped", "Guilty",
	}
	for _, tc := range []struct {
		selection, base, class, npc, name, condition string
		pcs, npcs, statuses                          int
	}{
		{"builtin/4", "", "knight", "goblin", "Goblin", "Blinded", 1, 1, 16},
		{"dnd-5e/5", "", "", "monster-33290", "Zorbo", "Blinded", 0, 3617, 16},
		{"daggerheart/9", "", "pc-guardian", "tier-1-brasshook-tollkeeper", "Brasshook Tollkeeper (T1)", "Guilty", 13, 64, len(daggerheartDefaults)},
		{"pathfinder-2e/7", "", "pc-alchemist", "npc-goblin-warrior", "Goblin Warrior", "Immobilized", 16, 491, 43},
		{"daggerheart/10", "daggerheart/9", "pc-wizard", "srd-t4-volcanic-dragon-ashen-tyrant", "Volcanic Dragon: Ashen Tyrant (T4)", "Guilty", 13, 328, len(daggerheartDefaults)},
		{"pathfinder-2e/9", "pathfinder-2e/7", "class-classes-necromancer", "npc-pathfinder-monster-core-2-ahuizotl", "Ahuizotl", "Immobilized", 189, 1208, 43},
	} {
		t.Run(tc.selection, func(t *testing.T) {
			f := newTableTestFixture(t)
			// Exercise each bundled release even when a private catalog would
			// supersede it. Test the private release alongside its bundled base.
			roots := plugins.Directories(f.assets)
			root := t.TempDir()
			install := func(source, selection string) {
				t.Helper()
				dir := filepath.Join(source, selection)
				if err := os.CopyFS(filepath.Join(root, selection), os.DirFS(dir)); err != nil {
					t.Fatalf("install %s: %v", dir, err)
				}
			}
			source := roots[0]
			if tc.base != "" {
				i := slices.IndexFunc(roots, func(root string) bool {
					_, err := os.Stat(filepath.Join(root, tc.selection))
					return !os.IsNotExist(err)
				})
				if i < 0 {
					t.Skip("optional private catalog not installed")
				}
				install(roots[0], tc.base)
				source = roots[i]
			}
			install(source, tc.selection)
			f.manager.pluginDirs = []string{root}
			packs := make(map[string]plugins.Pack)
			for _, pack := range plugins.Discover(f.manager.pluginDirs, f.manager.pluginBounds) {
				packs[pack.Selection()] = pack
			}
			owner := f.login("owner")
			_, lobby := f.request(owner, "GET", "/lobby", "", http.StatusOK)
			pack, ok := packs[tc.selection]
			if !ok {
				t.Fatal("installed pack not discoverable")
			}
			counts := map[string]int{}
			for _, unit := range pack.Units() {
				if !unit.ReadOnly || unit.Artwork == nil || unit.ImageID != unit.ID || unit.Artwork.PluginID != pack.ID || unit.Artwork.Version != pack.Version {
					t.Fatalf("missing local token art for %s", unit.Name)
				}
				counts[unit.UnitType]++
			}
			wantMaps := 11
			if pack.ID == "builtin" {
				wantMaps = 0
			}
			if counts["pc"] != tc.pcs || counts["npc"] != tc.npcs || len(pack.Statuses()) != tc.statuses || len(pack.Maps()) != wantMaps {
				t.Fatalf("unexpected catalog: %v, %d statuses, %d maps", counts, len(pack.Statuses()), len(pack.Maps()))
			}
			duality := pack.ID == "daggerheart"
			if presets := pack.DicePresets(); duality && (len(presets) != 1 || presets[0].ID != "duality") || !duality && len(presets) != 0 {
				t.Fatalf("unexpected presets: %+v", presets)
			}
			colors := make(map[string]bool)
			for i, status := range pack.Statuses() {
				if duality && string(status.Value) != daggerheartDefaults[i] {
					t.Fatalf("condition %d: got %q, want %q", i, status.Value, daggerheartDefaults[i])
				}
				color := strings.ToLower(status.Color)
				if colors[color] {
					t.Fatalf("duplicate color for %s: %s", status.Value, color)
				}
				colors[color] = true
			}
			if tc.base != "" {
				if _, ok := packs[tc.base]; !ok {
					t.Fatalf("bundled base %s not discoverable", tc.base)
				}
				if strings.Contains(lobby, `value="`+tc.base+`"`) {
					t.Fatal("superseded pack offered in lobby")
				}
			}
			if !strings.Contains(lobby, `value="`+tc.selection+`"`) {
				t.Fatal("latest pack missing from lobby")
			}
			response, _ := f.request(owner, "POST", "/sessions", url.Values{"name": {pack.ID}, "plugin": {tc.selection}}.Encode(), http.StatusSeeOther)
			path := response.Header.Get("Location")
			_, board := f.request(owner, "GET", path, "", http.StatusOK)
			if strings.Contains(board, `id="dice-presets"`) != duality || strings.Contains(board, `id="dice-preset"`) {
				t.Fatal("die options do not match the selected release")
			}
			const roll = `{"requestId":"test","groups":[{"qty":1,"preset":"duality","mode":"advantage","modifier":3},{"qty":1,"sides":6}]}`
			if duality {
				_, body := f.request(owner, "POST", path+"dice/roll", roll, http.StatusOK)
				var result dice.Result
				if err := json.Unmarshal([]byte(body), &result); err != nil || len(result.Groups) != 2 || result.Groups[0].Preset != "duality" ||
					len(result.Groups[0].Sets) != 1 || result.Groups[0].Sets[0].Outcome == "" || len(result.Groups[0].Sets[0].Dice) != 3 ||
					result.Groups[1].Sides != 6 || result.Total != result.Groups[0].Subtotal+result.Groups[1].Subtotal {
					t.Fatalf("invalid mixed roll: %s", body)
				}
			} else {
				f.request(owner, "POST", path+"dice/roll", roll, http.StatusBadRequest)
			}
			if !strings.Contains(board, `aria-label="`+tc.condition+`"`) {
				t.Fatal("missing pack condition")
			}
			if wantMaps > 0 {
				mapID := plugins.StableID(pack.ID, "map", "forest")
				f.request(owner, "POST", path+"map-library/"+mapID+"/load", "", http.StatusOK)
				f.request(owner, "GET", path+"maps/images/"+mapID, "", http.StatusOK)
			}
			_, menu := f.request(owner, "GET", path+"spawn-menu?open=true&q="+url.QueryEscape(tc.name), "", http.StatusOK)
			if !strings.Contains(menu, `data-library-name="`+tc.name+`"`) {
				t.Fatal("NPC missing from search")
			}
			for _, key := range []string{tc.class, tc.npc} {
				if key == "" {
					continue
				}
				id := plugins.StableID(pack.ID, "unit", key)
				f.request(owner, "POST", path+"unit?unitID="+id, "", http.StatusOK)
				f.request(owner, "GET", path+"images/"+id, "", http.StatusOK)
			}
			if wantMaps > 0 {
				f.request(owner, "POST", path+"board/save", "", http.StatusNoContent)
			}
		})
	}
}
