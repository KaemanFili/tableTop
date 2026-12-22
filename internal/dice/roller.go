package dice

import (
	"crypto/rand"
	"errors"
	"io"
	"math/big"
	"slices"
)

var ErrRandom = errors.New("Could not roll dice. Try again.")

type GroupRequest struct {
	Qty      int    `json:"qty"`
	Sides    int    `json:"sides,omitempty"`
	Preset   string `json:"preset,omitempty"`
	Mode     string `json:"mode,omitempty"`
	Modifier int64  `json:"modifier"`
}

type Group struct {
	GroupRequest
	Name     string `json:"name,omitempty"`
	Values   []int  `json:"values,omitempty"`
	Sets     []Set  `json:"sets,omitempty"`
	Subtotal int64  `json:"subtotal"`
}

type Set struct {
	Dice    []RolledDie `json:"dice"`
	Outcome string      `json:"outcome"`
}

type RolledDie struct {
	Name  string `json:"name"`
	Color string `json:"color"`
	Sides int    `json:"sides"`
	Value int    `json:"value"`
}

type Request struct {
	Groups []GroupRequest `json:"groups"`
}

type Result struct {
	Groups []Group `json:"groups"`
	Total  int64   `json:"total"`
}

func supportedSides(sides int) bool {
	switch sides {
	case 4, 6, 8, 10, 12, 20, 100:
		return true
	}
	return false
}

// Roll accepts standard dice and presets from the table's validated pack.
func Roll(req Request, presets []Preset) (Result, error) {
	return roll(req, presets, rand.Reader)
}

// A plan describes one repetition of a group, including any adjustment die.
type groupPlan struct {
	GroupRequest
	name     string
	dice     []Die
	outcomes *Outcomes
}

func (g GroupRequest) plan(presets []Preset) (groupPlan, error) {
	if g.Preset == "" {
		if !supportedSides(g.Sides) || g.Mode != "" {
			return groupPlan{}, errors.New("Choose a supported die type.")
		}
		return groupPlan{GroupRequest: g, dice: []Die{{Sides: g.Sides}}}, nil
	}
	if g.Sides != 0 {
		return groupPlan{}, errors.New("Choose either a preset or a standard die per group.")
	}
	if g.Mode == "" {
		g.Mode = "normal"
	}
	for _, p := range presets {
		if p.ID != g.Preset {
			continue
		}
		if !p.AllowModifier && g.Modifier != 0 {
			return groupPlan{}, errors.New("Invalid preset modifier.")
		}
		// Never append an adjustment into the shared manifest's backing array.
		dice := slices.Clip(p.Dice)
		switch {
		case g.Mode == "normal":
		case g.Mode == "advantage" && p.Advantage != nil:
			dice = append(dice, Die{Name: "Advantage", Sides: p.Advantage.Sides})
		case g.Mode == "disadvantage" && p.Disadvantage != nil:
			dice = append(dice, Die{Name: "Disadvantage", Sides: p.Disadvantage.Sides})
		default:
			return groupPlan{}, errors.New("Unsupported dice mode.")
		}
		return groupPlan{GroupRequest: g, name: p.Name, dice: dice, outcomes: p.Outcomes}, nil
	}
	return groupPlan{}, errors.New("Unknown dice preset for this table.")
}

func roll(req Request, presets []Preset, random io.Reader) (Result, error) {
	const maxDice = 100
	if len(req.Groups) == 0 || len(req.Groups) > maxDice {
		return Result{}, errors.New("Choose dice groups to roll.")
	}
	remaining := maxDice
	plans := make([]groupPlan, 0, len(req.Groups))
	for _, g := range req.Groups {
		plan, err := g.plan(presets)
		if err != nil {
			return Result{}, err
		}
		// Check before multiplying: qty is client-supplied and can approach MaxInt.
		if g.Qty < 1 || g.Qty > remaining/len(plan.dice) || g.Modifier < -1000000 || g.Modifier > 1000000 {
			return Result{}, errors.New("Roll up to 100 dice with modifiers between -1000000 and 1000000.")
		}
		remaining -= g.Qty * len(plan.dice)
		plans = append(plans, plan)
	}

	var result Result
	for _, plan := range plans {
		group, err := plan.roll(random)
		if err != nil {
			return Result{}, ErrRandom
		}
		result.Groups = append(result.Groups, group)
		result.Total += group.Subtotal
	}
	return result, nil
}

func (p groupPlan) roll(random io.Reader) (Group, error) {
	g := Group{GroupRequest: p.GroupRequest, Name: p.name, Subtotal: p.Modifier}
	for range p.Qty {
		var set Set
		for i, die := range p.dice {
			n, err := rand.Int(random, big.NewInt(int64(die.Sides)))
			if err != nil {
				return Group{}, err
			}
			value := int(n.Int64()) + 1
			if p.Mode == "disadvantage" && i == len(p.dice)-1 {
				g.Subtotal -= int64(value)
			} else {
				g.Subtotal += int64(value)
			}
			if p.Preset == "" {
				g.Values = append(g.Values, value)
			} else {
				set.Dice = append(set.Dice, RolledDie{Name: die.Name, Color: die.Color, Sides: die.Sides, Value: value})
			}
		}
		if o := p.outcomes; o != nil {
			a, b := set.Dice[0].Value, set.Dice[1].Value
			switch {
			case a > b:
				set.Outcome = o.FirstHigher
			case a < b:
				set.Outcome = o.SecondHigher
			default:
				set.Outcome = o.Equal
			}
		}
		if p.Preset != "" {
			g.Sets = append(g.Sets, set)
		}
	}
	return g, nil
}
