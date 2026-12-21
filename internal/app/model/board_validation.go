package model

import "errors"

// Validate checks stored content before any live board is cleared.
func (b *SavedBoard) Validate() error {
	return b.ValidateForMap(nil)
}

func (b *SavedBoard) ValidateForMap(m *MapDefinition) error {
	if !b.WithinLimits() {
		return ErrCapacity
	}
	if b == nil {
		return nil
	}
	for _, unit := range b.Units {
		if err := validateSavedUnit(unit); err != nil {
			return err
		}
	}
	for _, stroke := range b.Strokes {
		if stroke.Type != "penStroke" || !statusColorPattern.MatchString(stroke.Color) || !finiteRange(stroke.Width, 1, 240) || len(stroke.Points) == 0 || len(stroke.Points) > 8192 {
			return errors.New("invalid saved stroke")
		}
	}
	for _, mark := range b.Fog {
		if mark.Type == "fogMark" && mark.Mode == "fill" && mark.Width == 0 && len(mark.Points) == 0 {
			continue
		}
		if mark.Type != "fogMark" || (mark.Mode != "paint" && mark.Mode != "erase") || !finiteRange(mark.Width, 0.25, 6) || len(mark.Points) == 0 {
			return errors.New("invalid saved fog")
		}
	}
	for _, ruler := range b.Rulers {
		if ruler.Type != "rulerChanged" {
			return errors.New("invalid saved ruler")
		}
	}
	return b.ValidateBounds(m)
}

func validateSavedUnit(unit UnitData) error {
	if unit.Size != "" && !unit.Size.Valid() {
		return errors.New("invalid saved token size")
	}
	if unit.ImageFit != (ImageFit{}) {
		if err := unit.ImageFit.Validate(); err != nil {
			return err
		}
	}
	if unit.UnitType != "" && unit.UnitType != "pc" && unit.UnitType != "npc" {
		return errors.New("invalid saved token type")
	}
	return nil
}

// ValidateBounds checks geometry independently of legacy content and capacity rules.
func (b *SavedBoard) ValidateBounds(m *MapDefinition) error {
	if b == nil {
		return nil
	}
	for _, stroke := range b.Strokes {
		for _, point := range stroke.Points {
			if !m.ContainsPoint(&point) {
				return errors.New("invalid saved stroke point")
			}
		}
	}
	for _, mark := range b.Fog {
		for _, point := range mark.Points {
			if !m.ContainsPoint(&point) {
				return errors.New("invalid saved fog point")
			}
		}
	}
	for _, ruler := range b.Rulers {
		if !m.ContainsPoint(ruler.Start) || !m.ContainsPoint(ruler.End) {
			return errors.New("invalid saved ruler")
		}
	}
	return nil
}
