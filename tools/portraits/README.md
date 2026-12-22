# Original plugin illustrations

[Preview portraits and encounter maps](../../docs/illustrations.jpg)

The packs ship with the finished images. No renderer, image service or network access is needed at runtime.

For built-in and D&D v3 and Daggerheart and Pathfinder v5/v6, GPT-6.3 Astra used Codex's native `image_gen` to create the [painted masters](painted/). Each portrait atlas is six by six. The adjacent `.prompt` files record the generation directions. Rebuild from the saved images, not by sending the prompts again.

`paintings.py` selects a cell by name, family and available traits, then varies framing, direction and colored sidelight deterministically by plugin and unit key. `render.py` exports a 224 × 224 JPEG per token. These are variants of shared paintings, not bespoke portraits of every named character. The classifier can pick a generic or incorrect subject. The eleven encounter maps are separate painted scenes, cropped and scaled to 40 pixels per square.

## Reviewed portraits

[First review](../../docs/creature-review.jpg) · [Second review](../../docs/creature-review-02.jpg)

Counts are token entries, not unique paintings. Entries without a match retain their previous portrait.

| Pack | Source → release | Matched | Still pending |
| --- | --- | ---: | ---: |
| Built-in | v3 → v4 | 2 | 0 |
| D&D 5e | v3 → v4 | 1,240 | 2,377 |
| D&D 5e | v4 → v5 | 3,617 | 0 |
| Daggerheart | v5 → v7 | 77 | 0 |
| Pathfinder 2e | v5 → v7 | 505 | 2 |
| Daggerheart (private) | v6 → v8 | 341 | 0 |
| Pathfinder 2e (private) | v6 → v8 | 1,933 | 6,217 |

Daggerheart v7 and v8 also replace the 102 earlier markers with [16 defaults](../../plugins/daggerheart/README.md).

## D&D portrait corrections

[First batch](../../docs/dnd-portrait-review.jpg) · [Final batch](../../docs/dnd-portrait-final.jpg)

The 2,377 v4 entries that still used the automatic subject picker have explicit replacements in `reviewed/dnd-5e/corrections.json`. The first batch covered 1,074 entries and the final batch covered 1,303. The builder checks for missing assignments; it does not guess from the name of a character. These are original fantasy interpretations, not official likenesses. Related variants may share a painting.

```sh
previous=$(mktemp -d)
out=$(mktemp -d)
python3 tools/portraits/review.py dnd-5e --output "$previous"
python3 tools/portraits/review.py dnd-5e --corrections --output "$out"
python3 tools/portraits/gallery.py "$out" --previous "$previous"
```

Open `$out/index.html` to compare v4 with the staged v5 portraits. The corrections are separate from the original assignments so rebuilding the previous edition does not apply them.

## Stage a review gallery

`review.py` reads the existing painted packs. It prefers explicit unit keys in `reviewed/<system>/assignments.json`, then exact names from `reviewed/shared.json` after removing a short list of edition, age and tier qualifiers. Only add a shared alias after checking the subject. Related variants may use the same image. No random subject selection runs here.

```sh
out=$(mktemp -d)
for pack in builtin dnd-5e daggerheart pathfinder-2e; do
  python3 tools/portraits/review.py "$pack" --output "$out"
done
python3 tools/portraits/gallery.py "$out"
python3 -m unittest discover -s tools/portraits -p test_review.py
```

Open `$out/index.html` locally to search and compare the drafts with the source editions. Check **Circular tokens** to see what the board mask hides. Pass `--previous /path/to/earlier-review` to `gallery.py` to separate new matches from previously matched entries. The gallery copies original images alongside the drafts; keep it private if expanded rosters are included.

Requires Pillow. For installed v6 packs, add `--expanded` and optionally `--private /path/to/assignments.json` for local-only unit mappings. Keep expanded drafts and private assignments outside the repository. Each `<edition>-review.json` lists the selected master per key. **A null master means the previous image is unchanged and still needs review.** Use a fresh output directory for each pass. Do not point the live server at drafts or overwrite pinned versions.

## Rebuild the painted source editions into a separate directory

Use Python 3.11+ with Cairo, pycairo, Pillow and NumPy (tested with Cairo 1.18.6, pycairo 1.29.2, Pillow 13.0.0 and NumPy 2.5.5). Install Cairo development headers before building pycairo.

```sh
python3 -m venv /tmp/tabletop-art-env
. /tmp/tabletop-art-env/bin/activate
python -m pip install pycairo Pillow numpy
output=$(mktemp -d)
for pack in builtin dnd-5e daggerheart pathfinder-2e; do
  python tools/portraits/render.py "$pack" --output "$output"
done
```

The [private catalog builder](../../docs/plugins.md#expanded-local-catalogs) defaults to painted v6. For a reviewed v8 release, run `python3 tools/catalogs/build.py SYSTEM SOURCE --version 8 --private /path/to/assignments.json` with the system's private assignments (required). Only its legacy `--version 4` path uses the Cairo drawings and old `maps/` directory. `maps.py` redraws those older maps, not the paintings.

Do not replace installed versions with regenerated output. Library or platform changes can affect the bytes; retain the original directories for existing sessions. Publish artwork changes as new versions.
