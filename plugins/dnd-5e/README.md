# D&D 5e Monsters

The pack contains all 3,617 entries in the public, unfiltered
[D&D Beyond monster catalog](https://www.dndbeyond.com/monsters), retrieved on
October 13, 2026 across 181 pages. It includes current, Legacy, variant,
adventure, and partner entries from that listing.

## Using the plugin

Open the authenticated lobby and choose **D&D 5e Monsters** when creating a
session. New tables use the latest installed pack. Existing sessions retain the
release they started with, including its artwork. The local
`-dev` board continues to use the built-in plugin.

All entries are NPC tokens with the listed creature size. The 158 entries listed
as “Medium or Small” use Medium; both sizes occupy one grid square in tableTop.
Create a copy to choose Small or adjust any other token settings. This pack
provides the app's standard condition colors and eleven environment maps. It
contains token names, sizes, and artwork, rather than combat stat blocks.

## Default maps

Open **Load Map** from the GM map controls to choose an environment.
Each default starts with an empty board. Use **Create copy**, or save a board
using that map, to keep your own encounter while leaving the default available.

| Map | Grid squares |
| --- | --- |
| Open Field | 30 × 30 |
| Desert Oasis | 30 × 30 |
| City Square | 30 × 30 |
| Mountain Pass | 30 × 30 |
| Village Center | 30 × 30 |
| Forest Clearing | 30 × 30 |
| River Crossing | 30 × 30 |
| Sailing Boat | 20 × 20 |
| Road with a Wagon | 20 × 20 |
| Ancient Ruins | 30 × 30 |
| Rocky Outcropping | 30 × 30 |

The [painted maps](5/maps.json) use 40 pixels per square. The app overlays
the grid and live encounter state; no grid or tokens are baked into the art.

## Names and artwork

Each key uses the catalog's numeric monster ID (`monster-5194867`, for example),
so repeated names remain separate entries. Legacy entries carry a `(Legacy)`
suffix. Other repeated labels include the source book; labels that would exceed
the app's 80-character limit or still repeat use the monster ID as a suffix.
All 3,617 tokens use original [illustrated stand-ins](../../tools/portraits/README.md),
including the 857 entries that lacked listing thumbnails. The [current pack](5/plugin.json)
retains 1,240 reviewed portraits and replaces the 2,377 automatic assignments.
See the [first](../../docs/dnd-portrait-review.jpg) and [final](../../docs/dnd-portrait-final.jpg)
comparisons. Related variants can share artwork. Named characters are original
interpretations rather than official likenesses. The [catalog metadata](../../tools/catalogs/dnd-5e.json)
records the source listing; the original thumbnails aren't shipped.

## Retention and updates

Keep the entire version directory when deploying or backing up the app. Sessions
pin the plugin fingerprint, and owned copies retain references to these images.
Do not edit this version after sessions use it. Put catalog refreshes, higher
resolution images, or additional portraits into a new version directory instead.
