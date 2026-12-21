package model

import (
	"errors"
	"math"
	"strings"
	"unicode/utf8"
)

const (
	DefaultGridPadding = 5
	LegacyGridSize     = 64
	MaxGridSize        = 128
	CellPixels         = 40 // Board-local CSS pixels, independent of view zoom.
)

type MapDefinition struct {
	GridWidth     int               `json:"gridWidth,omitempty" bson:"gridWidth,omitempty"`
	GridHeight    int               `json:"gridHeight,omitempty" bson:"gridHeight,omitempty"`
	ReadOnly      bool              `json:"-" bson:"-"`
	Artwork       *ArtworkReference `json:"artwork,omitempty" bson:"artwork,omitempty"`
	ID            string            `json:"id" bson:"id"`
	Name          string            `json:"name" bson:"name"`
	Width         float64           `json:"width" bson:"width"`
	Height        float64           `json:"height" bson:"height"`
	OffsetX       float64           `json:"offsetX" bson:"offsetX"`
	OffsetY       float64           `json:"offsetY" bson:"offsetY"`
	HasSavedBoard bool              `json:"-" bson:"-"`
	Source        *ContentSource    `json:"source,omitempty" bson:"source,omitempty"`
	Board         *SavedBoard       `json:"board,omitempty" bson:"board,omitempty"`
}

// GridSize treats a blank board and maps saved before variable grids alike.
func (m *MapDefinition) GridSize() (int, int) {
	if m == nil || (m.GridWidth == 0 && m.GridHeight == 0) {
		return LegacyGridSize, LegacyGridSize
	}
	return m.GridWidth, m.GridHeight
}

func (m *MapDefinition) ContainsPoint(point *BoardPoint) bool {
	width, height := m.GridSize()
	return point != nil && finiteRange(point.X, 0, float64(width)) && finiteRange(point.Y, 0, float64(height))
}

func (m *MapDefinition) SetPadding(padding int) error {
	if padding < 0 || padding > 63 {
		return errors.New("Enter padding between 0 and 63 whole grid squares.")
	}
	limit := float64(MaxGridSize - 2*padding)
	if !finiteRange(m.Width, 0.1, limit) || !finiteRange(m.Height, 0.1, limit) {
		return errors.New("Adjust zoom or padding so each image dimension is at least 0.1 squares and the grid fits within 128 × 128 squares.")
	}
	m.GridWidth = int(math.Ceil(m.Width)) + 2*padding
	m.GridHeight = int(math.Ceil(m.Height)) + 2*padding
	return nil
}

func (m MapDefinition) Validate() error {
	if strings.TrimSpace(m.Name) == "" || !utf8.ValidString(m.Name) || utf8.RuneCountInString(m.Name) > 80 {
		return errors.New("Enter a map name between 1 and 80 characters.")
	}
	if m.GridWidth != 0 || m.GridHeight != 0 {
		if m.GridWidth < 1 || m.GridWidth > MaxGridSize || m.GridHeight < 1 || m.GridHeight > MaxGridSize {
			return errors.New("Grid width and height must be between 1 and 128 squares.")
		}
		if !finiteRange(m.Width, 0.1, float64(m.GridWidth)) || !finiteRange(m.Height, 0.1, float64(m.GridHeight)) ||
			!finiteRange(m.OffsetX, 0, float64(m.GridWidth)) || !finiteRange(m.OffsetY, 0, float64(m.GridHeight)) ||
			m.OffsetX+m.Width > float64(m.GridWidth) || m.OffsetY+m.Height > float64(m.GridHeight) {
			return errors.New("Recenter or resize the map image to fit within the grid.")
		}
		return nil
	}
	for _, value := range []float64{m.Width, m.Height} {
		if !finiteRange(value, 0.1, LegacyGridSize) {
			return errors.New("Map width and height must be between 0.1 and 64 grid squares.")
		}
	}
	for _, value := range []float64{m.OffsetX, m.OffsetY} {
		if !finiteRange(value, -LegacyGridSize, LegacyGridSize) {
			return errors.New("Map position must be between -64 and 64 grid squares.")
		}
	}
	return nil
}
