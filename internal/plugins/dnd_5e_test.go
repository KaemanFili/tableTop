package plugins

import (
	"bytes"
	"encoding/json"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"tableTop/main/internal/app/model"
)

func openDND5e(t testing.TB) Pack {
	t.Helper()
	const version = "5"
	dir := filepath.Join("..", "..", "plugins", "dnd-5e", version)
	pack, err := openVersion(dir, "dnd-5e", version, Bounds{Metadata: 1 << 20, Content: 16 << 20})
	if err != nil {
		t.Fatal(err)
	}
	return pack
}

func TestDND5ePluginMatchesCatalog(t *testing.T) {
	data, err := os.ReadFile(filepath.Join("..", "..", "tools", "catalogs", "dnd-5e.json"))
	if err != nil {
		t.Fatal(err)
	}
	var catalog struct {
		Monsters          int `json:"monsters"`
		IndividualArtwork int `json:"individualArtwork"`
		Entries           []struct {
			Key         string `json:"key"`
			DisplayName string `json:"displayName"`
			Size        string `json:"size"`
			Image       string `json:"image"`
		} `json:"entries"`
	}
	if err := json.Unmarshal(data, &catalog); err != nil {
		t.Fatal(err)
	}
	pack := openDND5e(t)
	// Loading validates every definition, condition, and local image.
	if err := pack.load(); err != nil {
		t.Fatal(err)
	}
	if len(catalog.Entries) != 3617 || catalog.Monsters != len(catalog.Entries) || len(pack.Units()) != catalog.Monsters {
		t.Fatalf("incomplete catalog: entries=%d declared=%d units=%d", len(catalog.Entries), catalog.Monsters, len(pack.Units()))
	}
	mapKeys := []string{"field", "desert", "city-square", "mountain-region", "village-center", "forest", "river-crossing", "boat", "wagon-road", "ancient-ruins", "rocky-outcropping"}
	if len(pack.Maps()) != len(mapKeys) {
		t.Fatalf("incomplete environment maps: got %d, want %d", len(pack.Maps()), len(mapKeys))
	}
	for _, key := range mapKeys {
		m, err := pack.LoadMap(StableID("dnd-5e", "map", key))
		if err != nil {
			t.Fatalf("cannot load environment map %s: %v", key, err)
		}
		if m.OffsetX != 5 || m.OffsetY != 5 || float64(m.GridWidth) != m.Width+10 || float64(m.GridHeight) != m.Height+10 {
			t.Fatalf("environment map %s is not centered with default padding", key)
		}
		if !m.ReadOnly || m.Artwork == nil || m.Board != nil || m.HasSavedBoard {
			t.Fatalf("invalid default environment map: %s", key)
		}
		art, err := pack.Image(*m.Artwork)
		if err != nil {
			t.Fatalf("cannot serve environment map %s: %v", key, err)
		}
		cfg, err := png.DecodeConfig(bytes.NewReader(art))
		if err != nil || float64(cfg.Width) != 40*m.Width || float64(cfg.Height) != 40*m.Height {
			t.Fatalf("expected 40 pixels per square for %s, got %dx%d: %v", key, cfg.Width, cfg.Height, err)
		}
	}
	names := make(map[string]bool)
	// The source listing had thumbnails for only some entries. The current
	// release supplies a local portrait for every monster, including the rest.
	listedThumbnails := 0
	for _, entry := range catalog.Entries {
		unit, ok := pack.UnitByID(StableID("dnd-5e", "unit", entry.Key))
		if !ok || unit.Name != entry.DisplayName || !unit.ReadOnly || unit.UnitType != "npc" {
			t.Fatalf("catalog entry missing or changed: %s", entry.Key)
		}
		if names[unit.Name] {
			t.Fatalf("ambiguous monster label: %s", unit.Name)
		}
		names[unit.Name] = true
		size := strings.ToLower(entry.Size)
		if size == "medium or small" {
			size = "medium"
		}
		if unit.Size != model.UnitSize(size) {
			t.Fatalf("incorrect monster size: %s", entry.Key)
		}
		if entry.Image != "" {
			listedThumbnails++
		}
		want := model.ArtworkReference{PluginID: pack.ID, Version: pack.Version, Kind: "unit", ImageID: unit.ID}
		if unit.Artwork == nil || unit.ImageID != unit.ID || *unit.Artwork != want {
			t.Fatalf("individual artwork reference missing: %s", entry.Key)
		}
	}
	if listedThumbnails != 2760 || listedThumbnails != catalog.IndividualArtwork {
		t.Fatalf("catalog thumbnails: got %d, declared %d", listedThumbnails, catalog.IndividualArtwork)
	}
	aboleth, ok := pack.UnitByID(StableID("dnd-5e", "unit", "monster-5194867"))
	if !ok || aboleth.Artwork == nil {
		t.Fatal("Aboleth portrait missing")
	}
	if _, err := pack.Image(*aboleth.Artwork); err != nil {
		t.Fatalf("cannot serve monster portrait: %v", err)
	}
}

func BenchmarkDNDPluginLoading(b *testing.B) {
	pack := openDND5e(b)
	b.Run("cold_decode", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			p := pack
			if err := p.load(); err != nil {
				b.Fatal(err)
			}
		}
	})
	if err := loadCachedPack(&pack); err != nil {
		b.Fatal(err)
	}
	b.Run("reuse_validated", func(b *testing.B) {
		for i := 0; i < b.N; i++ {
			p := pack
			if err := loadCachedPack(&p); err != nil {
				b.Fatal(err)
			}
		}
	})
}

func BenchmarkDNDPortrait(b *testing.B) {
	pack := openDND5e(b)
	if err := pack.load(); err != nil {
		b.Fatal(err)
	}
	unit, ok := pack.UnitByID(StableID("dnd-5e", "unit", "monster-5194867"))
	if !ok || unit.Artwork == nil {
		b.Fatal("Aboleth portrait missing")
	}
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if _, err := pack.Image(*unit.Artwork); err != nil {
			b.Fatal(err)
		}
	}
}
