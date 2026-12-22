# Original plugin illustrations

[Preview portraits and encounter maps](../../docs/illustrations.jpg) · [First review](../../docs/creature-review.jpg) · [Second review](../../docs/creature-review-02.jpg)

The packs ship with finished images. No renderer, image service or network access is needed at runtime. The tools read the **current public packs** for rosters and metadata. They do not require any earlier release to be installed.

| Public pack | Matched entries | Pending |
| --- | ---: | ---: |
| Built-in v4 | 2 | 0 |
| D&D 5e v5 | 3,617 | 0 |
| Daggerheart v9 | 77 | 0 |
| Pathfinder 2e v7 | 505 | 2 |

Counts are token entries, not unique paintings. These are original interpretations, not official likenesses. Related variants may share a painting.

## Stage an offline review

Run from the repository root with Python 3.11+ and Pillow. Always use fresh output directories outside the repository. **Drafts use the input version number for comparison. Never install a draft or overwrite a pinned release.**

```sh
out=$(mktemp -d)
for pack in builtin dnd-5e daggerheart pathfinder-2e; do
  python3 tools/portraits/review.py "$pack" --output "$out"
done
python3 tools/portraits/gallery.py "$out"
python3 -m unittest discover -s tools/portraits -p 'test*.py'
```

Open `$out/index.html` locally. Check **Circular tokens** to preview the board mask. The left image is from the current pack; the right is regenerated from the assignments. With unchanged masters these will usually be identical. To distinguish new matches from previous ones, pass `--previous /path/to/earlier-review` to `gallery.py`. The gallery copies the originals into the output tree.

`review.py` checks explicit unit keys in `reviewed/<system>/assignments.json`, then exact names from `reviewed/shared.json` after removing a short list of edition, age and tier qualifiers. Only add a shared alias after checking the subject. Each `<version>-review.json` lists the selected master per key. A null master means the input image was retained and still needs review.

For D&D, [the first batch](../../docs/dnd-portrait-review.jpg) and [the final batch](../../docs/dnd-portrait-final.jpg) supplied 2,377 additional assignments in `reviewed/dnd-5e/corrections.json`. These are applied automatically and must cover exactly the gaps in the initial 1,240 matches. The tests check the full roster against [the original catalog metadata](../catalogs/dnd-5e.json).

## Rebuild from the masters

GPT-6.3 Astra used Codex's native `image_gen` to create the [painted masters](painted/). Each portrait atlas is six by six. The adjacent `.prompt` files record generation directions. Rebuild from the saved images, not by sending the prompts again.

`paintings.py` picks an atlas cell by name, family and available traits, then varies framing, direction and colored sidelight deterministically by plugin and unit key. `render.py` writes a 224 × 224 JPEG per token and applies the reviewed assignments. The automatic picker can choose a generic or incorrect subject. The eleven encounter maps are separate paintings cropped and scaled to 40 pixels per square. The standalone `maps.py` draws procedural alternatives, not the paintings.

Install Cairo development headers before building pycairo. The original build used Cairo 1.18.6, pycairo 1.29.2, Pillow 13.0.0 and NumPy 2.5.5. Different library versions or platforms can change output bytes.

```sh
envdir=$(mktemp -d)
python3 -m venv "$envdir"
. "$envdir/bin/activate"
python -m pip install pycairo Pillow numpy
rebuilt=$(mktemp -d)
for release in builtin/4 dnd-5e/5 daggerheart/9 pathfinder-2e/7; do
  python tools/portraits/render.py "${release%/*}" --output "$rebuilt"
  diff -qr "plugins/$release" "$rebuilt/$release"
done
```

To compare automatic paintings with reviewed portraits instead of comparing against installed art, use a separate input directory:

```sh
painted=$(mktemp -d)
out=$(mktemp -d)
python tools/portraits/render.py dnd-5e --painted-only --output "$painted"
python tools/portraits/review.py dnd-5e --source "$painted" --output "$out"
python tools/portraits/gallery.py "$out" --source "$painted"
```

## Private catalogs

Use the [pinned local sources and licensing guidance](../../docs/plugins.md#expanded-local-catalogs), the renderer dependencies above and, for Daggerheart, Poppler's `pdftotext`. Supply each system's private assignments JSON (unit keys mapped to JPEG filenames in `reviewed/<system>/`). Keep sources, assignments and expanded drafts outside the repository. Substitute your local paths:

```sh
private=$(mktemp -d)
python3 tools/catalogs/build.py daggerheart /path/to/DH_SRD_2_2026_08_25.pdf \
  --private /path/to/daggerheart-private.json --output "$private"
python3 tools/catalogs/build.py pathfinder-2e /path/to/pf2e.tar.gz \
  --private /path/to/pathfinder-2e-private.json --output "$private"
```

Only `daggerheart/10` (341 tokens and Duality Dice) and `pathfinder-2e/9` (1,397 core tokens) remain under `$private`. Both builds check the expanded roster and portrait coverage before finalizing. Daggerheart matches all 341 entries. Pathfinder matches 1,933 of 8,150 **before** filtering to the core roster; the rest retain automatic paintings.

For an expanded review, run the appropriate build command with `--version 8 --output "$scratch"` instead of the normal output, where `scratch=$(mktemp -d)`. This retains the otherwise temporary reviewed roster without custom dice. Run `review.py` with `--expanded --source "$scratch" --private /path/to/assignments.json` and a fresh `--output` directory, then give `gallery.py` the same `--source "$scratch"`. Keep that gallery private. A v8 installation is not required to build or run the current private packs.
