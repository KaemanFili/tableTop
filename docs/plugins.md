# Content plugins

The lobby shows plugin names only. It submits the exact plugin ID and version
internally. New tabletops can select only the latest available version of each plugin.
Existing tabletops keep their original version. Its maps, units, statuses,
and artwork remain read-only in the installed folder. MongoDB or JSON stores
only tabletop additions and copies. New sessions perform no default imports.
The built-in version supplies Knight, Goblin, and the standard conditions.

The included [D&D 5e Monsters plugin](../plugins/dnd-5e/README.md) supplies all
3,617 entries from the October 13, 2026 D&D Beyond catalog. The [D&D artwork update](dnd-portrait-final.jpg)
replaces the remaining automatic assignments, preserving the maps and roster.
The three fantasy packs share
11 original encounter maps. [Preview the artwork](illustrations.jpg).

The other bundled illustrated packs are:

- [Daggerheart](../plugins/daggerheart/README.md) — 13 class tokens, 64 original
  NPCs searchable by tier (`T1`–`T4`), 16 markers and Duality Dice in v9. This unofficial pack
  does not include the published adversary catalog.
- [Pathfinder 2e Remaster](../plugins/pathfinder-2e/README.md) — 16 Player Core
  class tokens, 491 Monster Core NPCs including variants, and 43 distinctly
  colored conditions in v7.

Select a pack when creating a tabletop. Presets can resolve dice, but don't
modify resources or board state. See each pack's README for sources and licensing.

The [illustration tools](../tools/portraits/README.md) select from shared AI-generated
paintings and vary the crop and lighting. Portraits are visual stand-ins, not
canonical depictions. Unusual names may get a generic subject. Use **Create copy** to change artwork in play.

[The second portrait review](creature-review-02.jpg) matched both built-in tokens,
all 77 bundled Daggerheart tokens and 505 of 507 bundled Pathfinder tokens.
The [D&D follow-up](dnd-portrait-review.jpg) brought D&D coverage to all 3,617 entries.

## Expanded local catalogs

For private play, `tools/catalogs/build.py` builds either expanded pack from a
local file without importing published illustrations, prose or stat blocks.
The default **v6** extends the painted v5 roster. **v8** keeps the v6 roster
and updates portraits for all 341 Daggerheart tokens and 1,933 of 8,150
Pathfinder tokens. Unmatched entries keep their v6 art. Daggerheart v8 uses
the same 16 markers as v7 instead of the 102 in v5 and v6.

- **Daggerheart v6/v8:** 341 tokens. Adds all 264 adversary names in the
  [SRD 2.0 PDF](https://www.daggerheart.com/wp-content/uploads/2026/08/DH_SRD_2_2026_08_25.pdf)
  to the original 64 NPCs and 13 classes. Search `T1`–`T4` for tiers. The added
  tokens default to Medium; resize them as needed. The importer cross-checks
  the index against the headings on pages 97–158.
- **Pathfinder 2e Remaster v6/v8:** 8,150 tokens from the pinned
  [Foundry PF2e archive](https://codeload.github.com/foundryvtt/pf2e/tar.gz/0cf240e8178cf06afbbe57c2814a76982578be81).
  Includes 6,567 NPCs, 29 class templates, 160 pregenerated characters, five
  familiars, 1,264 hazards, 103 vehicles and 22 armies. This includes older
  second-edition material and adventure-specific variants, not just Remaster
  books. Hazards, vehicles, armies and familiars appear under NPCs. Adventure
  names and search results may contain spoilers.

Install the [renderer dependencies](../tools/portraits/README.md) and, for
Daggerheart, Poppler's `pdftotext`. To build **v8**, supply the corresponding
private portrait assignments file (required). Run either command from the
repository root, substituting your local paths:

```sh
python3 tools/catalogs/build.py daggerheart /path/to/DH_SRD_2_2026_08_25.pdf --version 8 --private /path/to/assignments.json
python3 tools/catalogs/build.py pathfinder-2e /path/to/pf2e.tar.gz --version 8 --private /path/to/assignments.json
```

For **Daggerheart v10**, add the bundled Duality preset to the reviewed private
v8 roster. This creates a separate, complete version without changing v8:

```sh
python3 tools/catalogs/daggerheart_dice.py /path/to/daggerheart/8 --output /path/to/private-plugins
```

For a smaller private **Pathfinder v9**, build from the reviewed v8 directory:

```sh
python3 tools/catalogs/pathfinder_core.py /path/to/pathfinder-2e/8 --output /path/to/private-plugins
```

This retains all 189 PC entries, 43 conditions and 11 maps. The NPC picker
contains only the three source packs: Monster Core (492), Monster Core 2 (445)
and NPC Core (271), including variants. It omits hazards, vehicles, armies,
familiars and adventure rosters. Byte-identical portraits share one image file.
The smaller pack is independent of v8 at runtime. Keep v8 for tables pinned to it;
installed versions still consume disk space and undergo startup validation.

Refresh the lobby and select the plugin. Only the newest installed version is
available for new tables. Bundled Daggerheart v9 supersedes private v8, so install
v10 to retain the expanded roster for new tables. To build v6, omit both flags;
for older releases use `--version 2` or `--version 4` without `--private`.
The builder writes `plugins/<id>/<version>/` and refuses to overwrite an
existing version. Back up the exact folders required by existing sessions.
Keep assignments outside the repository. Private v2, v4, v6, v8, Pathfinder v9 and Daggerheart v10 folders
are excluded from Git and Docker builds. For private Compose use, build with `--output /path/to/private-plugins`
and mount that directory as an additional root as described below. Do not install
the same version twice.

Open source and noncommercial use do not by themselves grant redistribution
rights. The [Darrington Press license](https://darringtonpress.com/license/)
limits public VTT sharing (§1.9.1); tableTop is not listed. Check permission before
sharing or hosting. For Pathfinder, review the source project's
[ORC](https://github.com/foundryvtt/pf2e/blob/0cf240e8178cf06afbbe57c2814a76982578be81/static/licenses/ORCLicense.md)
and [OGL](https://github.com/foundryvtt/pf2e/blob/0cf240e8178cf06afbbe57c2814a76982578be81/static/licenses/OpenGameLicense.md)
notices, including reserved names and material. The app's MIT license does not
cover third-party content.

## Folder layout

```text
plugins/fantasy/1/
  plugin.json
  maps.json
  units.json
  statuses.json
  maps/forest.png
  boards/forest.json
  units/scout.png
```

```json
{
  "schemaVersion": 2,
  "id": "fantasy",
  "version": 1,
  "name": "Fantasy",
  "description": "A fantasy adventure.",
  "maps": "maps.json",
  "units": "units.json",
  "statuses": "statuses.json"
}
```

`maps.json` is a metadata array; each entry has a unique `key`, name, image path,
grid width/height/offsets, and optional `boardFile` referring to a SavedBoard JSON
object. An omitted board starts empty. Board files are loaded when selected;
map listings and thumbnails do not load saved boards.

`width` and `height` size the artwork in squares. Set `gridWidth` and `gridHeight`
together (whole squares, 1–128) to specify the playable area. The image must fit
inside it. Without explicit grid dimensions, artwork-only defaults with zero
offsets are centered with five squares of padding per side. Maps with a `boardFile`
or custom offsets retain the 64 × 64 grid unless dimensions are specified.

```json
[
  {
    "key": "forest",
    "name": "Forest",
    "image": "maps/forest.png",
    "width": 20,
    "height": 20,
    "offsetX": 0,
    "offsetY": 0,
    "boardFile": "boards/forest.json"
  }
]
```

`units.json` is an array of unique keys, names, `pc`/`npc` type, optional size,
image framing, and image path. Defaults are Medium and centered framing. An
omitted image uses the built-in PC/NPC artwork. In default board files, token
`imageID` can reference a unit key from that version. `statuses.json` contains
ordered `{ "value": "Poisoned", "color": "#65A30D" }` definitions.

### Optional dice presets

Add `"dice": "dice.json"` to a new release's manifest to add custom dice to
each row’s **Die** dropdown. The [Daggerheart file](../plugins/daggerheart/9/dice.json) is a complete
example. The server validates this data at discovery and includes it in the
release fingerprint. The file is bounded by the metadata limit. No plugin code
runs. Omit `dice` to offer only the standard dice. For compatibility with the
original files, a display name ending in “ Roll” appears with “ Dice” instead.

- `presets` contains 1–16 definitions with unique lowercase IDs, display names,
  a `resolution` and 1–16 dice. Each die has `sides` (4, 6, 8, 10, 12, 20 or 100)
  and optionally `name` and `color` (`#RRGGBB`).
- `sum` just totals the dice. `compare` requires exactly two dice and three
  `outcomes` labels: `firstHigher`, `secondHigher` and `equal`.
- `allowModifier` enables a single signed modifier. Optional `advantage` and
  `disadvantage` specify `addDie` and `subtractDie` respectively, with `sides`.
  The user selects at most one mode per row. Each count rolls a separate set
  with its own outcome and any extra die. The modifier applies once to the row.
  Neither the extra die nor the modifier changes the comparison. The server
  derives the dice and labels from the session's pack. The 100-die limit counts
  all individual dice across all rows, including adjustment dice.

### File limits

Use only contained relative paths. PNG, JPEG, and GIF are accepted within the
existing 4096 × 4096 image limit and 10 MiB map / 5 MiB unit byte limits. Responses
normalize JPEG/GIF artwork to PNG without writing copies; PNGs validated at load
time are served directly after checking their content hash. Image requests check
plugin metadata and the requested image, rather than scanning every portrait.
Full plugin validation still checks all files. Default content files
are bounded by `TABLETOP_PLUGIN_CONTENT_LIMIT_BYTES` (16 MiB by default), and the
manifest by `TABLETOP_PLUGIN_METADATA_LIMIT_BYTES` (1 MiB). There are no map/unit
count caps; existing board and status limits apply.

## Installation and retention

For a clean deployment with private catalogs, set the Compose service's
`build.target` to `current-catalogs`. This image contains only Built-in v4 and
D&D v5. On a fresh installation, mount a private root with `daggerheart/10/` and
`pathfinder-2e/9/` for the other two packs. The default `bundled` image keeps
older bundled releases for compatibility. Before switching, check every saved
session binding and retain any directories it needs. Store unused releases
outside discovery roots so they do not add startup work.

Install a complete version directory before exposing it to the app. The manifest
identity must match its folders. Different versions coexist; duplicate exact
ID/version installations are unavailable. Before accepting requests, the server
validates installed plugins, including older versions needed by existing tables.
Large catalogs can add time to startup instead of delaying the first lobby visit.
The authenticated server logs the count and elapsed time. Discovery refreshes
with the lobby. Decoded packs are cached in memory (up to 32 versions). Discovery still validates
file identity before reuse; changed or removed files invalidate cached content.
Static assets and board artwork can remain in the browser cache for one hour;
artwork uses private caching, with content ETags for plugin images. This adds no in-memory artwork
cache to the Go process. Cached session requests check metadata outside the shared sessions lock.
The board's scripts download in parallel using `defer`,
and its grid uses a tiled background instead of thousands of cell elements.
For a possible shared Redis cache when running separate session processes, see
[proposed session workers](session-workers.md).
Never change a version's content after it has been used: tabletops pin its
fingerprint. Publish changed content under a new version instead.

The app reads `plugins/` beneath its asset root. `TABLETOP_PLUGIN_DIRS` adds
additional roots separated by the platform path-list separator (`:` on Linux).
For Compose, add a read-only mount through an override file:

```yaml
services:
  tabletop:
    environment:
      TABLETOP_PLUGIN_DIRS: /app/operator-plugins
    volumes:
      - /srv/tabletop/plugins:/app/operator-plugins:ro
```

Use that override together with the existing Compose file. Keep the container's
bundled `/app/plugins` directory available. Retain older referenced bundled
versions when upgrading images, mounting them through an additional root when
needed. Avoid installing duplicate copies of the same ID/version.

Retain every exact version referenced by a tabletop or an owned document's
artwork reference. Removing or changing a required folder blocks dependent
content access; restoring the original files recovers it. The app does not
install, copy, upgrade, or delete plugin folders. Installed folders are outside
the writable data directory's quotas; manage their disk capacity on the host.

## Copies, saves, and backups

Users cannot delete defaults. Create copy gives a map or unit an owned ID while
retaining its plugin artwork reference. Unit copy forms allow changing the name,
type, size, framing, and optionally uploading replacement artwork. Saving a board
using a default map creates an owned map and switches the active map after a
successful save. Later saves update that copy. Defaults remain available.

The status additions document uses schema version 2 and starts empty. Effective
statuses combine plugin defaults with additions; additions cannot replace default
names or exceed the combined 256-definition limit.

Back up application data, MongoDB when enabled, and all exact referenced plugin
folders together. External plugin mounts are not included in data-only backup
scripts. Restore these folders before serving dependent tabletops.

Sessions with imported plugin defaults or pending imports are unsupported.
Create new tabletops bound to an installed plugin version. Existing data is not
deleted automatically.
