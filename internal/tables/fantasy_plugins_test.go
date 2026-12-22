package tables

import (
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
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
		id, version, class, npc, name, condition string
		pcs, npcs, statuses                      int
	}{
		{"daggerheart", "1", "pc-guardian", "tier-1-brasshook-tollkeeper", "Brasshook Tollkeeper (T1)", "Vulnerable", 13, 64, 3},
		{"pathfinder-2e", "1", "pc-alchemist", "npc-goblin-warrior", "Goblin Warrior", "Off-Guard", 16, 491, 43},
		{"daggerheart", "2", "pc-wizard", "srd-t4-volcanic-dragon-ashen-tyrant", "Volcanic Dragon: Ashen Tyrant (T4)", "Hidden", 13, 328, 3},
		{"pathfinder-2e", "2", "class-classes-necromancer", "npc-pathfinder-monster-core-2-ahuizotl", "Ahuizotl", "Quickened", 189, 7961, 43},
		{"daggerheart", "3", "pc-guardian", "tier-1-brasshook-tollkeeper", "Brasshook Tollkeeper (T1)", "Petrified Curse", 13, 64, 102},
		{"pathfinder-2e", "3", "pc-alchemist", "npc-goblin-warrior", "Goblin Warrior", "Immobilized", 16, 491, 43},
		{"daggerheart", "4", "pc-wizard", "srd-t4-volcanic-dragon-ashen-tyrant", "Volcanic Dragon: Ashen Tyrant (T4)", "Petrified Curse", 13, 328, 102},
		{"pathfinder-2e", "4", "class-classes-necromancer", "npc-pathfinder-monster-core-2-ahuizotl", "Ahuizotl", "Immobilized", 189, 7961, 43},
		{"builtin", "3", "knight", "goblin", "Goblin", "Blinded", 1, 1, 16},
		{"dnd-5e", "3", "", "monster-17100", "Aarakocra (Legacy)", "Blinded", 0, 3617, 16},
		{"daggerheart", "5", "pc-guardian", "tier-1-brasshook-tollkeeper", "Brasshook Tollkeeper (T1)", "Petrified Curse", 13, 64, 102},
		{"pathfinder-2e", "5", "pc-alchemist", "npc-goblin-warrior", "Goblin Warrior", "Immobilized", 16, 491, 43},
		{"daggerheart", "6", "pc-wizard", "srd-t4-volcanic-dragon-ashen-tyrant", "Volcanic Dragon: Ashen Tyrant (T4)", "Petrified Curse", 13, 328, 102},
		{"pathfinder-2e", "6", "class-classes-necromancer", "npc-pathfinder-monster-core-2-ahuizotl", "Ahuizotl", "Immobilized", 189, 7961, 43},
		{"builtin", "4", "knight", "goblin", "Goblin", "Blinded", 1, 1, 16},
		{"dnd-5e", "4", "", "monster-17100", "Aarakocra (Legacy)", "Blinded", 0, 3617, 16},
		{"dnd-5e", "5", "", "monster-33290", "Zorbo", "Blinded", 0, 3617, 16},
		{"pathfinder-2e", "7", "pc-alchemist", "npc-goblin-warrior", "Goblin Warrior", "Immobilized", 16, 491, 43},
		{"pathfinder-2e", "8", "class-classes-necromancer", "npc-pathfinder-monster-core-2-ahuizotl", "Ahuizotl", "Immobilized", 189, 7961, 43},
		{"pathfinder-2e", "9", "pc-alchemist", "npc-goblin-warrior", "Goblin Warrior", "Immobilized", 189, 1208, 43},
		{"daggerheart", "7", "pc-guardian", "tier-1-brasshook-tollkeeper", "Brasshook Tollkeeper (T1)", "Guilty", 13, 64, len(daggerheartDefaults)},
		{"daggerheart", "8", "pc-wizard", "srd-t4-volcanic-dragon-ashen-tyrant", "Volcanic Dragon: Ashen Tyrant (T4)", "Guilty", 13, 328, len(daggerheartDefaults)},
		{"daggerheart", "9", "pc-guardian", "tier-1-brasshook-tollkeeper", "Brasshook Tollkeeper (T1)", "Guilty", 13, 64, len(daggerheartDefaults)},
		{"daggerheart", "10", "pc-wizard", "srd-t4-volcanic-dragon-ashen-tyrant", "Volcanic Dragon: Ashen Tyrant (T4)", "Guilty", 13, 328, len(daggerheartDefaults)},
	} {
		selection := tc.id + "/" + tc.version
		t.Run(selection, func(t *testing.T) {
			f := newTableTestFixture(t)
			expanded := (tc.id == "daggerheart" || tc.id == "pathfinder-2e") && (tc.version == "2" || tc.version == "4" || tc.version == "6" || tc.version == "8")
			if expanded || selection == "pathfinder-2e/9" || selection == "daggerheart/10" {
				if _, err := os.Stat(filepath.Join(f.assets, "plugins", selection)); os.IsNotExist(err) {
					t.Skip("optional local catalog not installed")
				}
			}
			f.manager.pluginDirs = []string{filepath.Join(f.assets, "plugins")}
			packs := make(map[string]plugins.Pack)
			for _, pack := range plugins.Discover(f.manager.pluginDirs, f.manager.pluginBounds) {
				packs[pack.Selection()] = pack
			}
			owner := f.login("owner")
			_, lobby := f.request(owner, "GET", "/lobby", "", http.StatusOK)
			pack, ok := packs[selection]
			if !ok {
				t.Fatal("installed pack not discoverable")
			}
			counts := map[string]int{}
			for _, unit := range pack.Units() {
				if !unit.ReadOnly || unit.Artwork == nil || unit.ImageID != unit.ID || unit.Artwork.PluginID != tc.id || unit.Artwork.Version != pack.Version {
					t.Fatalf("missing local token art for %s", unit.Name)
				}
				counts[unit.UnitType]++
			}
			wantMaps := 11
			if tc.id == "builtin" {
				wantMaps = 0
			}
			if counts["pc"] != tc.pcs || counts["npc"] != tc.npcs || len(pack.Statuses()) != tc.statuses || len(pack.Maps()) != wantMaps {
				t.Fatalf("unexpected catalog: %v, %d statuses, %d maps", counts, len(pack.Statuses()), len(pack.Maps()))
			}
			duality := tc.id == "daggerheart" && pack.Version >= 9
			if presets := pack.DicePresets(); duality && (len(presets) != 1 || presets[0].ID != "duality") || !duality && len(presets) != 0 {
				t.Fatalf("unexpected presets: %+v", presets)
			}
			if tc.id == "daggerheart" && pack.Version >= 7 {
				for i, status := range pack.Statuses() {
					if string(status.Value) != daggerheartDefaults[i] {
						t.Fatalf("condition %d: got %q, want %q", i, status.Value, daggerheartDefaults[i])
					}
				}
			}
			visible := strings.Contains(lobby, `value="`+selection+`"`)
			if pack.Version >= 3 {
				colors := make(map[string]bool)
				for _, status := range pack.Statuses() {
					color := strings.ToLower(status.Color)
					if colors[color] {
						t.Fatalf("duplicate color for %s: %s", status.Value, color)
					}
					colors[color] = true
				}
			}
			for _, other := range packs {
				if other.ID != tc.id || other.Version <= pack.Version {
					continue
				}
				if visible {
					t.Fatal("superseded pack offered in lobby")
				}
				return
			}
			if !visible {
				t.Fatal("latest pack missing from lobby")
			}
			response, _ := f.request(owner, "POST", "/sessions", url.Values{"name": {tc.id + tc.version}, "plugin": {selection}}.Encode(), http.StatusSeeOther)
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
				mapID := plugins.StableID(tc.id, "map", "forest")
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
				id := plugins.StableID(tc.id, "unit", key)
				f.request(owner, "POST", path+"unit?unitID="+id, "", http.StatusOK)
				f.request(owner, "GET", path+"images/"+id, "", http.StatusOK)
			}
			if wantMaps > 0 {
				f.request(owner, "POST", path+"board/save", "", http.StatusNoContent)
			}
		})
	}
}
