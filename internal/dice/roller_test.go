package dice

import (
	"bytes"
	"encoding/json"
	"math"
	"os"
	"reflect"
	"testing"
)

func duality(t *testing.T) Preset {
	t.Helper()
	data, err := os.ReadFile("../../plugins/daggerheart/9/dice.json")
	if err != nil {
		t.Fatal(err)
	}
	var file struct{ Presets []Preset }
	if err := json.Unmarshal(data, &file); err != nil {
		t.Fatal(err)
	}
	if err := ValidatePresets(file.Presets); err != nil || len(file.Presets) != 1 {
		t.Fatalf("expected only Duality: %+v (%v)", file, err)
	}
	return file.Presets[0]
}

func TestMixedGroups(t *testing.T) {
	p := duality(t)
	// Appending either adjustment must not write into the shared preset.
	backing := append(p.Dice, Die{Name: "sentinel"})
	p.Dice = backing[:2]
	req := Request{Groups: []GroupRequest{
		{Qty: 2, Sides: 6, Modifier: -3},
		{Qty: 3, Preset: "duality", Mode: "disadvantage", Modifier: -3},
		{Qty: 1, Sides: 20, Modifier: -1},
		{Qty: 1, Preset: "duality", Mode: "advantage", Modifier: 5},
		{Qty: 1, Preset: "duality", Mode: "normal", Modifier: 3},
	}}
	// rand.Int draws a zero-based byte for each of these in-range faces.
	random := bytes.NewReader([]byte{
		0, 5, // 1 + 6
		5, 0, 1, // 6 + 1 - 2
		1, 4, 5, // 2 + 5 - 6
		0, 0, 5, // 1 + 1 - 6
		6,       // 7
		0, 1, 5, // 1 + 2 + 6
		8, 4, // 9 + 5
	})
	got, err := roll(req, []Preset{p}, random)
	if err != nil {
		t.Fatal(err)
	}
	if backing[2].Name != "sentinel" {
		t.Fatal("changed the table's shared preset")
	}
	pair := func(hope, fear int, outcome string, extra ...RolledDie) Set {
		dice := []RolledDie{
			{Name: "Hope", Color: "#EAB308", Sides: 12, Value: hope},
			{Name: "Fear", Color: "#9333EA", Sides: 12, Value: fear},
		}
		return Set{Dice: append(dice, extra...), Outcome: outcome}
	}
	want := Result{Total: 40, Groups: []Group{
		{GroupRequest: req.Groups[0], Values: []int{1, 6}, Subtotal: 4},
		{GroupRequest: req.Groups[1], Name: "Duality Roll", Subtotal: -1, Sets: []Set{
			pair(6, 1, "With Hope", RolledDie{Name: "Disadvantage", Sides: 6, Value: 2}),
			pair(2, 5, "With Fear", RolledDie{Name: "Disadvantage", Sides: 6, Value: 6}),
			pair(1, 1, "Critical Success (with Hope)", RolledDie{Name: "Disadvantage", Sides: 6, Value: 6}),
		}},
		{GroupRequest: req.Groups[2], Values: []int{7}, Subtotal: 6},
		{GroupRequest: req.Groups[3], Name: "Duality Roll", Subtotal: 14, Sets: []Set{
			pair(1, 2, "With Fear", RolledDie{Name: "Advantage", Sides: 6, Value: 6}),
		}},
		{GroupRequest: req.Groups[4], Name: "Duality Roll", Subtotal: 17, Sets: []Set{pair(9, 5, "With Hope")}},
	}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v, want %+v", got, want)
	}
}

func TestRollJSON(t *testing.T) {
	sum := Preset{ID: "single", Name: "Single die", Resolution: "sum", Dice: []Die{{Sides: 4}}}
	req := Request{Groups: []GroupRequest{{Qty: 1, Sides: 6}, {Qty: 1, Preset: "single"}}}
	result, err := roll(req, []Preset{sum}, bytes.NewReader([]byte{5, 3}))
	if err != nil {
		t.Fatal(err)
	}
	got, err := json.Marshal(result)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"groups":[
		{"qty":1,"sides":6,"modifier":0,"values":[6],"subtotal":6},
		{"qty":1,"preset":"single","mode":"normal","modifier":0,"name":"Single die",
		 "sets":[{"dice":[{"name":"","color":"","sides":4,"value":4}],"outcome":""}],"subtotal":4}
	],"total":10}`
	var actual, expected any
	if err := json.Unmarshal(got, &actual); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(want), &expected); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(actual, expected) {
		t.Fatalf("got %s, want %s", got, want)
	}
}

func TestDiceLimit(t *testing.T) {
	presets := []Preset{duality(t)}
	for _, groups := range [][]GroupRequest{
		{{Qty: 100, Sides: 100, Modifier: 1000000}},
		{{Qty: 50, Preset: "duality", Modifier: -1000000}},
		{{Qty: 33, Preset: "duality", Mode: "advantage"}, {Qty: 1, Sides: 6}},
		{{Qty: 1, Sides: 6}, {Qty: 33, Preset: "duality", Mode: "disadvantage"}},
	} {
		if _, err := Roll(Request{Groups: groups}, presets); err != nil {
			t.Errorf("rejected 100 dice: %+v: %v", groups, err)
		}
		if _, err := Roll(Request{Groups: append(groups, GroupRequest{Qty: 1, Sides: 4})}, presets); err == nil {
			t.Errorf("allowed one more die after %+v", groups)
		}
	}
}

func TestValidateBeforeRolling(t *testing.T) {
	sum := Preset{ID: "single", Name: "Single die", Resolution: "sum", Dice: []Die{{Sides: 4}}}
	presets := []Preset{duality(t), sum}
	if err := ValidatePresets(presets); err != nil {
		t.Fatal(err)
	}
	if _, err := Roll(Request{}, presets); err == nil {
		t.Fatal("allowed empty request")
	}
	for _, invalid := range []GroupRequest{
		{}, {Qty: 1}, {Qty: 1, Sides: 7}, {Qty: 1, Sides: 6, Mode: "normal"},
		{Qty: 1, Preset: "missing"}, {Qty: 1, Preset: "duality", Mode: "both"},
		{Qty: 1, Preset: "duality", Sides: 12}, {Qty: 1, Preset: "duality", Modifier: -1000001},
		{Qty: 1, Preset: "single", Mode: "advantage"}, {Qty: 1, Preset: "single", Mode: "disadvantage"},
		{Qty: 1, Preset: "single", Modifier: 1}, {Qty: 1, Sides: 6, Modifier: 1000001},
		{Qty: 1, Preset: "duality", Modifier: math.MinInt64}, {Qty: 1, Sides: 6, Modifier: math.MaxInt64},
		{Qty: -1, Sides: 6}, {Qty: 0, Preset: "duality"}, {Qty: math.MaxInt, Preset: "duality"},
		{Qty: 34, Preset: "duality", Mode: "advantage"}, {Qty: 50, Preset: "duality"},
	} {
		req := Request{Groups: []GroupRequest{{Qty: 1, Sides: 20}, invalid}}
		random := bytes.NewReader([]byte{0})
		if _, err := roll(req, presets, random); err == nil || err == ErrRandom || random.Len() != 1 {
			t.Errorf("did not reject %+v before rolling: %v", req, err)
		}
	}
}

func TestRandomFailureDiscardsRoll(t *testing.T) {
	req := Request{Groups: []GroupRequest{{Qty: 1, Sides: 20}, {Qty: 1, Preset: "duality"}}}
	result, err := roll(req, []Preset{duality(t)}, bytes.NewReader([]byte{5, 0}))
	if err != ErrRandom || !reflect.DeepEqual(result, Result{}) {
		t.Fatalf("got %+v, %v; want no result and ErrRandom", result, err)
	}
}

func TestInvalidPresets(t *testing.T) {
	for _, mutate := range []func(*Preset){
		func(p *Preset) { p.Dice = p.Dice[:1] },
		func(p *Preset) { p.Dice[0].Color = "yellow" },
		func(p *Preset) { p.Outcomes = nil },
		func(p *Preset) { p.Outcomes.Equal = "" },
		func(p *Preset) { p.Advantage.Type = "subtractDie" },
		func(p *Preset) { p.Disadvantage.Sides = 99 },
		func(p *Preset) { p.Resolution = "other" },
		func(p *Preset) { p.Resolution = "sum" },
		func(p *Preset) { p.ID = "" },
	} {
		p := duality(t)
		mutate(&p)
		if ValidatePresets([]Preset{p}) == nil {
			t.Errorf("accepted invalid preset: %+v", p)
		}
	}
	if ValidatePresets([]Preset{duality(t), duality(t)}) == nil {
		t.Error("duplicate preset id")
	}
}
