package plugins

import (
	"encoding/json/v2"
	"slices"

	"tableTop/main/internal/dice"
)

func (p Pack) readDice() error {
	data, err := p.read(p.Manifest.Dice, p.bounds.Metadata)
	if err != nil {
		return err
	}
	var file struct {
		Presets []dice.Preset `json:"presets"`
	}
	if err := json.Unmarshal(data, &file, json.RejectUnknownMembers(true)); err != nil {
		return err
	}
	if err := dice.ValidatePresets(file.Presets); err != nil {
		return err
	}
	p.reader.files[p.Manifest.Dice] = p.bounds.Metadata
	p.reader.dicePresets = file.Presets
	return nil
}

// DicePresets returns a copy so callers cannot modify the cached pack.
func (p Pack) DicePresets() []dice.Preset {
	presets := slices.Clone(p.reader.dicePresets)
	for i := range presets {
		preset := &presets[i]
		preset.Dice = slices.Clone(preset.Dice)
		if preset.Outcomes != nil {
			preset.Outcomes = new(*preset.Outcomes)
		}
		if preset.Advantage != nil {
			preset.Advantage = new(*preset.Advantage)
		}
		if preset.Disadvantage != nil {
			preset.Disadvantage = new(*preset.Disadvantage)
		}
	}
	return presets
}
