package persistence

import (
	"bytes"
	"encoding/json"
	"testing"

	"go.mongodb.org/mongo-driver/v2/bson"

	"tableTop/main/internal/app/model"
)

func TestMapDimensionEncoding(t *testing.T) {
	m := model.MapDefinition{Name: "Map", Width: 20, Height: 10, OffsetX: -1}
	legacyJSON, err := json.Marshal(m)
	if err != nil || bytes.Contains(legacyJSON, []byte("grid")) || m.Validate() != nil {
		t.Fatalf("legacy JSON: %s, %v", legacyJSON, err)
	}
	legacyBSON, err := bson.Marshal(m)
	if err != nil || bytes.Contains(legacyBSON, []byte("grid")) {
		t.Fatalf("legacy BSON: %v", err)
	}
	m.GridWidth, m.OffsetX = 90, 0
	if m.Validate() == nil {
		t.Fatal("missing height accepted")
	}
	m.GridHeight = 129
	if m.Validate() == nil {
		t.Fatal("oversized grid accepted")
	}
	m.GridHeight = 14
	data, err := bson.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	var got model.MapDefinition
	if err := bson.Unmarshal(data, &got); err != nil || got != m || got.Validate() != nil {
		t.Fatalf("BSON round trip: %+v, %v", got, err)
	}
}
