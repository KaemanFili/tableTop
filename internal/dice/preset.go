// Package dice rolls standard dice and resolves data-only plugin presets.
package dice

import (
	"fmt"
	"regexp"
	"strings"
	"unicode"
)

// Presets describe a fixed set of dice. Optional mode dice and the numeric
// modifier affect the total, never the comparison between the base dice.
type Preset struct {
	ID            string      `json:"id"`
	Name          string      `json:"name"`
	Resolution    string      `json:"resolution"`
	AllowModifier bool        `json:"allowModifier,omitempty"`
	Dice          []Die       `json:"dice"`
	Outcomes      *Outcomes   `json:"outcomes,omitempty"`
	Advantage     *Adjustment `json:"advantage,omitempty"`
	Disadvantage  *Adjustment `json:"disadvantage,omitempty"`
}

type Die struct {
	Name  string `json:"name,omitempty"`
	Color string `json:"color,omitempty"`
	Sides int    `json:"sides"`
}

type Outcomes struct {
	FirstHigher  string `json:"firstHigher"`
	SecondHigher string `json:"secondHigher"`
	Equal        string `json:"equal"`
}

type Adjustment struct {
	Type  string `json:"type"`
	Sides int    `json:"sides"`
}

var (
	presetID = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	dieColor = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
)

func label(s string) bool {
	return len(s) > 0 && len(s) <= 80 && strings.TrimSpace(s) == s && !strings.ContainsFunc(s, unicode.IsControl)
}

func ValidatePresets(presets []Preset) error {
	if len(presets) == 0 || len(presets) > 16 {
		return fmt.Errorf("expected 1 to 16 dice presets")
	}
	seen := make(map[string]bool)
	for _, p := range presets {
		if !presetID.MatchString(p.ID) || seen[p.ID] || !label(p.Name) {
			return fmt.Errorf("invalid or duplicate dice preset %q", p.ID)
		}
		seen[p.ID] = true
		if len(p.Dice) == 0 || len(p.Dice) > 16 {
			return fmt.Errorf("%s: expected 1 to 16 dice", p.ID)
		}
		for _, die := range p.Dice {
			if !supportedSides(die.Sides) || (die.Name != "" && !label(die.Name)) || (die.Color != "" && !dieColor.MatchString(die.Color)) {
				return fmt.Errorf("%s: invalid die", p.ID)
			}
		}
		switch p.Resolution {
		case "sum":
			if p.Outcomes != nil {
				return fmt.Errorf("%s: sum does not accept outcomes", p.ID)
			}
		case "compare":
			o := p.Outcomes
			if len(p.Dice) != 2 || o == nil || !label(o.FirstHigher) || !label(o.SecondHigher) || !label(o.Equal) {
				return fmt.Errorf("%s: compare requires two dice and three outcome labels", p.ID)
			}
		default:
			return fmt.Errorf("%s: unknown dice resolution", p.ID)
		}
		if a := p.Advantage; a != nil && (a.Type != "addDie" || !supportedSides(a.Sides)) {
			return fmt.Errorf("%s: invalid advantage die", p.ID)
		}
		if d := p.Disadvantage; d != nil && (d.Type != "subtractDie" || !supportedSides(d.Sides)) {
			return fmt.Errorf("%s: invalid disadvantage die", p.ID)
		}
	}
	return nil
}
