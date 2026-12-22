package plugins

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const sampleDice = `{"presets":[{"id":"test","name":"Test","resolution":"sum","dice":[{"sides":20}]}]}`

func newDiceFixture(t *testing.T) packFixture {
	t.Helper()
	f := newPackFixture(t)
	f.manifest.Dice = "rolls.json"
	f.write(t, "plugin.json", f.manifest)
	f.write(t, f.manifest.Dice, json.RawMessage(sampleDice))
	return f
}

func TestPluginWithoutDiceKeepsOriginalBinding(t *testing.T) {
	packs := Discover(nil, Bounds{Metadata: 1 << 20, Content: 16 << 20})
	if len(packs) != 1 || packs[0].Selection() != "builtin/1" {
		t.Fatal("expected embedded built-in version 1")
	}
	// This version predates optional dice metadata and is pinned by existing tables.
	const original = "13ba90b040306978d4d1e773e6820a4d16380c9cc939bdb7b8ed1a2453f0279f"
	if got := packs[0].Binding().Fingerprint; got != original {
		t.Fatalf("built-in version 1 fingerprint changed: %s", got)
	}
	if len(packs[0].DicePresets()) != 0 {
		t.Fatal("unexpected presets without a dice file")
	}
}

func TestPluginDicePresetsAreIndependentCopies(t *testing.T) {
	f := newDiceFixture(t)
	f.write(t, f.manifest.Dice, json.RawMessage(`{"presets":[{
		"id":"duel","name":"Duel","resolution":"compare",
		"dice":[{"name":"A","color":"#112233","sides":12},{"name":"B","sides":12}],
		"outcomes":{"firstHigher":"A","secondHigher":"B","equal":"Draw"},
		"advantage":{"type":"addDie","sides":6},"disadvantage":{"type":"subtractDie","sides":6}
	}]}`))
	pack := f.pack(t)
	presets := pack.DicePresets()
	if len(presets) != 1 || len(presets[0].Dice) != 2 || presets[0].Outcomes == nil || presets[0].Advantage == nil || presets[0].Disadvantage == nil {
		t.Fatalf("incomplete presets: %+v", presets)
	}
	presets[0].ID = "changed"
	presets[0].Dice[0].Sides = 4
	presets[0].Outcomes.Equal = "changed"
	presets[0].Advantage.Sides = 4
	presets[0].Disadvantage.Sides = 4
	got := pack.DicePresets()[0]
	if got.ID != "duel" || got.Dice[0].Sides != 12 || got.Outcomes.Equal != "Draw" || got.Advantage.Sides != 6 || got.Disadvantage.Sides != 6 {
		t.Fatalf("caller modified cached presets: %+v", got)
	}
}

func TestPluginRejectsInvalidDice(t *testing.T) {
	for name, data := range map[string]string{
		"missing presets":      `{}`,
		"empty presets":        `{"presets":[]}`,
		"null presets":         `{"presets":null}`,
		"invalid die":          strings.Replace(sampleDice, `20`, `-1`, 1),
		"unknown field":        strings.Replace(sampleDice, `"presets"`, `"extra":true,"presets"`, 1),
		"unknown nested field": strings.Replace(sampleDice, `"sides"`, `"extra":true,"sides"`, 1),
		"duplicate field":      strings.Replace(sampleDice, `"sides"`, `"sides":6,"sides"`, 1),
		"trailing content":     sampleDice + ` {}`,
	} {
		t.Run(name, func(t *testing.T) {
			f := newDiceFixture(t)
			if err := os.WriteFile(filepath.Join(f.dir, f.manifest.Dice), []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			if err := validateFixture(f); err == nil {
				t.Fatal("invalid dice file accepted")
			}
		})
	}
}

func TestPluginDicePathAndSizeLimits(t *testing.T) {
	f := newDiceFixture(t)
	outside := filepath.Join(f.dir, "..", "outside.json")
	if err := os.WriteFile(outside, []byte(sampleDice), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(f.dir, "escape.json")); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"../outside.json", outside, "escape.json", ".", "missing.json"} {
		f.manifest.Dice = path
		f.write(t, "plugin.json", f.manifest)
		if err := validateFixture(f); err == nil {
			t.Fatalf("accepted dice path %q", path)
		}
	}
	f = newDiceFixture(t)
	p := f.pack(t)
	p.bounds.Metadata = 512
	if err := os.WriteFile(filepath.Join(f.dir, f.manifest.Dice), []byte(sampleDice+strings.Repeat(" ", 512)), 0600); err != nil {
		t.Fatal(err)
	}
	if err := p.load(); err == nil {
		t.Fatal("oversized dice metadata accepted")
	}
}

func TestPluginDiceChangesInvalidateBindingAndCache(t *testing.T) {
	f := newDiceFixture(t)
	dirs := []string{f.root}
	bounds := Bounds{Metadata: 1 << 20, Content: 16 << 20}
	binding := f.pack(t).Binding()
	pack, err := Resolve(dirs, bounds, binding)
	if err != nil {
		t.Fatal(err)
	}
	f.write(t, f.manifest.Dice, json.RawMessage(strings.Replace(sampleDice, `20`, `6`, 1)))
	if pack.ValidateMetadata() == nil || pack.Validate() == nil {
		t.Fatal("changed dice file did not invalidate the reader")
	}
	if _, err := Resolve(dirs, bounds, binding); err == nil {
		t.Fatal("old binding resolved with changed dice file")
	}
	updated, err := Resolve(dirs, bounds, f.pack(t).Binding())
	if err != nil {
		t.Fatal(err)
	}
	if got := updated.DicePresets(); len(got) != 1 || len(got[0].Dice) != 1 || got[0].Dice[0].Sides != 6 {
		t.Fatalf("discovery returned stale dice: %+v", got)
	}
	if err := os.Remove(filepath.Join(f.dir, f.manifest.Dice)); err != nil {
		t.Fatal(err)
	}
	if findPack(Discover(dirs, bounds), f.manifest.ID) {
		t.Fatal("pack remained discoverable with a missing dice file")
	}
}
