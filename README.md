# tableTop

A virtual tabletop for playing tabletop RPGs in your browser.

## Available plugins

In the signed-in lobby, choose a **Plugin** when creating a session. The picker
shows one name per game. The private single board starts with **Built-in**.

| Plugin | Player characters | NPCs and monsters | Conditions | Maps |
| --- | --- | --- | ---: | ---: |
| Built-in | Knight | Goblin | 16 | 0 |
| [D&D 5e Monsters](plugins/dnd-5e/README.md) | None | 3,617 monster entries | 16 | 11 |
| [Daggerheart](plugins/daggerheart/README.md) | 13 class templates | 328 NPCs and adversaries across four tiers | 16 | 11 |
| [Pathfinder 2e Remaster](plugins/pathfinder-2e/README.md) | 29 class templates and 160 pregenerated characters | 1,208 entries from Monster Core, Monster Core 2, and NPC Core | 43 | 11 |

These counts describe the current installation and include variants. The default
Docker image has smaller Daggerheart and Pathfinder rosters (64 and 491 NPCs,
respectively). See [private catalog setup](docs/plugins.md#expanded-local-catalogs)
for the larger rosters above. The three fantasy plugins share the same 11 encounter maps.

Plugins supply artwork, read-only defaults and optional custom dice. On new
Daggerheart tables, choose **Duality Dice** in the **Die** dropdown. Each count
rolls one gold Hope d12 and one purple Fear d12. Choose Normal, Advantage (+1d6)
or Disadvantage (−1d6) for that row. Only the two d12s determine the outcome;
doubles are a critical success with Hope. Use **Add dice** to include standard
dice in the same roll. Each row’s modifier applies once. D&D, Pathfinder and
Built-in keep the standard dice. See [Duality details](plugins/daggerheart/README.md#duality-dice).

Daggerheart’s 16 markers include three standard conditions and 13 adversary conditions. Use
**Create copy** to customize a unit or map without changing the original. Each
session keeps its chosen plugin release. See [plugin deployment](docs/plugins.md)
for installation and backups, or the [plugin specification](spec/plugin-system-spec.md)
for the file format.

## Run with Docker Compose

| Setup guide | What it runs |
| --- | --- |
| [No sign-in](docs/setup-local.md) | A private single board with no accounts or proxy. |
| [Discord](docs/setup-discord.md) | Discord sign-in behind your HTTPS proxy or tunnel. |
| [Keycloak](docs/setup-keycloak.md) | Local accounts and single sign-on with Keycloak and HTTPS included. |
| [Production](docs/containers.md#start-the-app) | Discord or OpenID Connect with backup and restore utilities. |

All four deployments include [MongoDB](docs/mongodb.md) and keep their data in separate Docker volumes.

## Development

Requires Go 1.27.1 or newer. From the project root, run `go run .` or build
with `go build -o main .` and run `./main`. With authentication and WebSocket origin
variables unset (not blank), this starts a board without sign-in at `http://127.0.0.1:18080/`
(loopback only). Explicit [`-dev`](docs/public-hosting.md#explicit-development-mode)
forces the board without sign-in and listens on all interfaces. Restart the
server after rebuilding.

Use `go fix ./...` to apply Go's automated source modernizations, then
`go fmt ./...` to format the code. Validate changes with `go test -race ./...`
and `go vet ./...`.

The full suite runs browser regression checks in headless Firefox when Firefox is
installed. Run them directly with `go test ./internal/handlers -run TestBrowserSync -v`.
They check actual dragging, spawning, and deliberately overlapping HTTP responses.
Use `go test -short ./...` to skip browser checks. Shared test fixtures locate
project assets without changing the process working directory.

HTMX 2.0.11 is vendored in `static/vendor/`, including its license and checksum.
The app serves it locally; dependency updates are explicit.

For authenticated local tests, follow the [Keycloak setup guide](docs/setup-keycloak.md).

## Sign-in

With credentials configured, omitting `TABLETOP_AUTH_PROVIDER` selects Discord.
For [OpenID Connect](docs/authentication.md#openid-connect-oidc), set
`TABLETOP_AUTH_PROVIDER=oidc`. Incomplete authentication settings stop startup. Use an existing issuer or run the
[optional Keycloak broker](docs/containers.md#standalone-keycloak) separately.
Switching providers creates separate accounts, even for Discord through Keycloak.

Admitted players sign in, then create or join a tabletop session.
The creator is its GM; joining users are players. Each session has an independent
board and libraries. Owners can use **Delete tabletop** in the lobby, review the
confirmation page, and permanently remove a tabletop. Deletion disconnects its
players and removes its saved maps, units, and uploaded artwork. If cleanup fails,
only the owner sees the pending entry and can retry deletion. See
[authentication and sessions](docs/authentication.md) for application credentials,
redirect URLs and invitations.

### Player preferences and hotkeys

Open **Preferences** from the lobby to visit your separate settings dashboard.
Choose a utility from the dropdown, focus **Hotkey**, press the desired key
combination, then select **Save hotkey**. A letter (A–Z) or number (0–9) can be
combined with Ctrl, Alt/Option, Shift, and/or Meta. P and Ctrl+P can activate
different utilities. Editing one utility preserves all other assignments.
The current bindings appear below the editor. **Clear hotkey**, then **Save
hotkey**, removes the selected binding; **Clear all hotkeys** removes them all.
You can also paste a combination such as `Ctrl+Shift+P` into the field using
the context menu. Key combinations are normalized before storage.
Preferences belong to the signed-in account and apply across its tabletops,
browsers, sign-ins, and server restarts. Open or reload a board after saving.

In a desktop browser, press an assigned key to toggle that utility, just like
clicking its toolbar button. Button tooltips display assigned keys. Shortcuts
ignore typing fields, composed text, held-key repeats, and AltGr text entry.
Modifiers must match exactly: Ctrl+P does not also trigger P or Ctrl+Shift+P.
Some combinations are reserved by the browser or operating system and may not
reach the page; choose another binding in that case. Shortcuts pause while the
UI is hidden. Escape still deselects the tool.
Fog shortcuts work only where the account is the GM. Players can save fog
bindings for their own future games without gaining GM access elsewhere.

Account preferences are stored atomically in `data/preferences.json`, alongside
local membership settings, including when MongoDB stores map/unit libraries.
They count toward the server's file quota, not an individual tabletop's quota,
and are included in existing data-directory backups. Deleting a tabletop does
not delete account preferences. The unauthenticated board has no account
preferences.

## Structure

- `main.go`: application entrypoint and route wiring.
- `internal/app/model`: board state, token/map definitions, validation, and board limits.
- `internal/app/persistence`: file and MongoDB storage, libraries, invitations, and membership.
- `internal/auth`: Discord and OIDC sign-in, profiles, and login sessions.
- `internal/handlers`: board HTTP endpoints and WebSocket handling.
- `internal/tables`: tabletop lifecycle, membership checks, and request scoping.
- `internal/plugins`: plugin discovery, validation, and content loading.
- `static/js`: browser code grouped into board, realtime, dice, library, account, and shared features.
- `static/style.css`: application styles; `static/vendor`: third-party browser dependencies.
- `templates`: all HTML pages and reusable partials, embedded in the Go binary; `templates/index.html`: board page.
- `docs`: architecture, feature behavior, deployment, and storage documentation.

See [repository architecture](docs/architecture.md) for package responsibilities,
dependency direction, browser script ordering, and where to add new code.
[Go architecture diagrams](docs/architecture-diagrams.md) show package imports,
main structs/interfaces, and file ownership.
[Learning guide](docs/learning-guide.md) explains the runtime flow and the main
model/session/server boundaries for someone new to the codebase.
[Menus](docs/menus.md), [movement](docs/movement.md), and [erasers](docs/erasers.md)
explain the corresponding browser behavior.

## UI approach

Prefer HTMX requests and server-rendered HTML templates for UI interactions.
Keep custom JavaScript for interactions that need it, such as dragging, image
framing previews, and the existing WebSocket synchronization.

Hold the right mouse button on the map or a token and drag to pan your view.
Panning scrolls only your browser and leaves token positions unchanged. A right-click
without dragging still opens a token's menu. Toolbar right-click settings remain
available, and the brush outline hides while panning.

Dragging follows your mouse immediately. Position updates are sent and broadcast
about 30 times per second; receiving boards use 100 ms CSS transitions.
Releasing sends the final position immediately, and older position updates are briefly
ignored on your board until the server confirms the drop. Unit refreshes received
during dragging are deferred until release, including HTTP responses already in
flight. Initial loading and subsequent refreshes share one serialized HTMX path;
spawn responses do not append a second copy of a token.

See [How movement smoothing works](docs/movement.md) for CSS transitions and
multiplayer delivery, and [Performance changes](docs/performance-improvements.md)
for the loading, artwork, animation, and concurrency improvements.

Right-click a placed unit to show a small menu beside it. The ↑ and ↓ arrows
increase or decrease its size by one existing category, stopping at Tiny and
Gargantuan. Resizing updates only that placed token in memory and on connected
boards; the saved library unit and newly spawned copies keep their original size.
The menu stays open beside the resized token. `POST /unit/{id}/size` accepts
`direction=up` or `direction=down`.

Remove deletes that placed token from server memory and connected boards,
and closes its menu. Status opens a grid of colored circles, six per row, for
all of the plugin’s conditions. Hover or focus a circle to see its name. Press
Down on Status to focus the first circle, then use Left/Right, Home, or End to
move between circles. Selecting a circle applies that status to the placed token,
adds a border in its color, and shows the name, size, and status on separate
lines on hover. Choosing another status replaces it; choosing the selected status again
clears it. Status changes synchronize across connected boards and page reloads,
and reset with placed tokens on server restart. Escape closes the status row first and returns focus to
Status; pressing Escape again closes the action menu. Outside
clicks, Escape, dragging, scrolling, resizing the window, and board replacement
close the menu. Removal keeps the saved library entry, shared artwork, and other
copies available. `DELETE /unit/{id}` removes a placed token; repeating it succeeds.

The **Spawn unit** button (horned monster head) opens a library with independently
collapsible PC and NPC lists. Each entry shows a name and image; selecting it
spawns a copy on the tabletop. The selected plugin supplies the default roster.
Each list separates **Your units** from a collapsed **Defaults** dropdown. The
map library similarly separates **Your maps** and **Defaults**. Owned copies
appear with your content; searching opens any matching dropdowns.

**Search units** and **Search maps** filter their libraries as you type. Searches
match names without regard to case or accents; multiple words can appear in any
order. Small libraries filter immediately in the browser and keep search text
when copying or deleting refreshes a menu. Unit catalogs with more than 240 entries
search on the server after a 200 ms typing pause, showing up to 60 entries in each
owned/default group. **Previous** and **Next** browse the remaining results;
clearing the search returns to the first page. Counts include all matches.

The spawn button shows a loading state while opening its menu. The lobby shows
progress immediately when creating, joining, or opening a session. The server
validates installed plugins at startup, before accepting sign-ins. The lobby
reuses those results and checks for changes. Browsers fetch artwork on demand.

Loading a map or reopening a board centers the map in each viewer's screen.
Panning stays local to that viewer, and updates or saves of the same background
preserve their view. Maps, tokens, and drawings keep their shared board coordinates.

On the private board, open `http://127.0.0.1:18080/?gm=true` to show the **GM** button below the utilities.
GM fog controls appear beneath it. Click **GM** to hide or show its map and fog
controls, including an open map editor. This affects only your browser and
preserves the selected tool and any form input. Without `gm=true`, GM controls are omitted
from the page. This URL flag selects GM mode only on the unauthenticated board.
Authenticated sessions assign the GM role to their creator.

The GM controls include a square folded-map button with a **Map Options** tooltip.
Click it to open **Load Map**, **Save Map**, **Create New Map**, and **Clear Map**,
with Clear Map spaced apart at the bottom. Clear Map removes
all placed tokens, pen drawings, fog, rulers, and active pings for every connected
user, including the displayed map background. Saved maps, the unit library, and
artwork remain available. Load Map opens the saved map library. Its **Delete**
buttons permanently remove saved maps, their saved board content, and artwork,
after confirmation. Deleting the active map removes its background for everyone;
placed tokens and drawings remain. Map deletion requires GM mode and uses
`DELETE /map-library/{id}?gm=true`. Selecting a map
replaces the board for all connected users with its saved image and contents.
Maps created before saving board content load their image onto an empty board. Click the icon
again, click outside, or press Escape
to close the menu.

Clearing advances the board's generation number. Drawing and ping messages carry
that number so delayed updates from the previous board are discarded instead of
restoring cleared content. Connected clients cancel active gestures and pending
drawing batches when they receive `boardCleared`.

**Create New Map** opens a form with a name, image upload, and a grid preview.
The grid fits the image with **5 squares of padding per side** by default. For
example, a 20 × 10 map gets a 30 × 20 grid. Adjust padding (0–63) and zoom to
preview the final dimensions, up to 128 × 128. Empty boards and older saved maps
keep their 64 × 64 grid and coordinates.

The image starts centered. Drag or use the arrow keys to align it; hold Shift for
larger steps. **Fit image** resets the zoom and centers the image. **Center image**
keeps the current zoom. **Save and Use Map** displays the map for everyone. If
existing content won't fit, increase padding or save and clear the board first.
New units spawn at the center of the artwork on maps with variable grids.
PNG, JPEG, and GIF images up to 10 MB and 4096 × 4096 pixels are supported.
The currently displayed map is kept in memory and resets when the server restarts.

**Save Map** updates the currently displayed map's saved entry with all placed
tokens (including positions, sizes, statuses, and image framing), pen strokes,
ordered fog paint and erasure, and visible rulers. It retains the map artwork and
grid alignment. Repeated saves replace the previous board content for that map;
Clear Map leaves the saved entry intact. Temporary pings and personal UI settings
are excluded. Create a map before saving. The board is stored with its map definition in MongoDB or the session’s
`maps.json`. Back up the definitions, uploaded artwork, and any plugin files the
session uses. Use Load Map to restore the saved board after a restart.

Click the eye in the top-right corner to hide the controls, menus, and dice
notifications. Click the crossed-out eye to bring them back. Hiding
the UI also deselects the current tool so you can pan freely. This affects only
your browser. On phones, **Tools** opens a compact tray; choosing a tool closes
it. Menus open as scrollable sheets with a **Close** button, leaving part of the
board visible. Brush settings are available in the Tools tray.
On desktop, Sessions and account controls sit at the top center. Zoom controls
stack vertically on the right, with a separate dice button. On phones, account
controls join the Tools tray.

On touch screens, hold a utility button or token still for half a second to
show its hover label and highlight. Moving or using multiple fingers cancels
the hold. Releasing after a hold does not activate the button; the label remains
briefly visible so you can read it. Token context menus remain available.
The dice editor stays open when the on-screen keyboard resizes or scrolls the
visible viewport, keeps the focused field visible, and preserves entered values.

GM users can select **Fog of war** (the fog icon) and drag to paint an 80 px brush
over the grid and tokens. **Erase fog** removes just the brushed area with a 40 px
eraser, leaving the rest of the fog in place. Pen drawings have their own eraser.
Right-click either fog button to adjust brush and eraser thickness.
The pen, fog brush, and fog eraser show an outline at the cursor matching their
selected thickness. It scales with the grid and stays visible over fog and tokens.
Fog painting and partial erasure sync to every board and remain after refresh or
GM disconnection. Brush sizes scale with the grid. Fog lives in server memory and
resets on server restart. Fog is translucent (35% opacity) for GMs and fully opaque
for players. Only the session GM may edit fog when signed in; local development mode uses
`gm=true`.

**Ruler**, **Pen**, **Eraser**, and **Ping** appear as separate square icon buttons
in a vertical toolbar below Spawn unit, with Eraser immediately below Pen.
Hover a button to see its name. Select **Ping**, then click the board or a token
to show a blinking, translucent red glow with soft edges at that board position
for every connected party. The glow disappears after 2.7 seconds. Ping stays selected for repeated clicks;
click Ping again, choose another utility, or press Escape to return to moving
tokens. Ping coordinates stay aligned when boards have different scroll positions.
Pings are temporary and do not alter tokens or persist on reload. Reduced-motion
users see a steady glow for the same duration.

Select **Ruler**, press on the board or a token, and drag while holding the mouse
button to measure a straight line. The label at the midpoint shows feet, using
5 feet per rendered grid square, including fractional and diagonal distances.
Release to keep the measurement visible; start another drag to replace it.
Click Ruler again, choose another tool, or press Escape to clear it. Measurements update live on every connected board, including users who join
after a line is drawn. Updates are sent about 30 times per second, and receiving
boards animate between positions over 50 ms to smooth movement. Each user has their own ruler; clearing yours leaves
other rulers visible. Disconnecting removes your ruler. Coordinates use grid
squares so all boards show the same distance and position. Rulers do not move tokens.

Select **Pen**, then hold the mouse button and drag to draw a freehand stroke.
Right-click the Pen icon to choose a color and thickness (1–12 px). Settings apply
to new strokes, and everyone sees the same color and thickness. The default is blue
with a 3 px thickness.
Strokes appear beneath the grid lines and tokens, and sync live to every connected
board. Grid-square coordinates keep drawings aligned when scrolling or changing
the cell size. Release, press Escape, or switch tools to finish a stroke. Drawing
over a token does not move it. Strokes remain after the author disconnects and
are sent to users joining or refreshing the board. Drawings live in server memory
and reset on server restart.

Select **Eraser**, then click or drag over a drawing to remove its entire pen
stroke. The eraser can remove anyone's strokes and syncs removals to all boards.
It catches strokes crossed between mouse samples during fast drags, and has an
8-pixel brush radius plus half the stroke width. Removed strokes stay removed
after refresh, including when another user was still drawing them. Tokens,
grid lines, rulers, and pings are unaffected. Click Eraser again, select another
tool, or press Escape to return to moving tokens.

**Create new unit** opens a form for a name, unit type (`unitType=pc` or
`unitType=npc`), D&D size, and optional artwork. Saving returns to the library without
spawning a token. Cancel or Back returns without saving. PNG, JPEG, and GIF uploads
are supported up to 5 MB and 4096 × 4096 pixels. Uploads are decoded and saved as
static PNGs (the first frame for GIFs); omitted artwork uses the type's default.

The form includes a circular **Fit image to token** preview for both uploaded and
default artwork. Use the zoom slider (25%–400%), drag the image, or use arrow keys
on the preview to position it (Shift+arrow moves faster). **Fit image** resets
zoom and position; **Center image** resets position while keeping the zoom.
Framing is saved separately from the original artwork and used in library
thumbnails and spawned tokens, independently of the D&D size. Older entries
without framing stay centered at 100%.

Menus and forms use HTMX and server-rendered `templates/spawn-menu.html`.
Native HTML `details` elements handle collapsing the lists. `/spawn-menu?open=true`
opens the library, `/spawn-menu` closes it, and `/unit-library/new` opens the form.
`POST /unit-library` saves a definition; `POST /unit?unitID=...` spawns a copy.
Spawning requires POST; GET, HEAD, and other methods return 405 without changing
the board.
Owned library entries have a **Delete** button with a permanent-deletion confirmation.
Plugin defaults are read-only and offer **Create copy**.
`DELETE /unit-library/{id}` removes its definition across restarts, including
owned copies. Existing placed copies and saved boards keep their artwork.
Outside clicks, Escape, and successful spawning close the library. The creation
form stays open on outside clicks so choosing an image or interacting with the
board does not accidentally discard input; use Cancel, Back, or the main toggle
to leave it. Form errors preserve the name, type, size, and image framing; an image must be reselected.

## Server storage and unit images

[MongoDB storage](docs/mongodb.md) stores map and unit definitions as documents,
embeds each saved board in its map, and reads status names and colors from a
status additions document. Plugin defaults are read from the session’s plugin folder. Docker Compose enables MongoDB by default; for a host process, set
`TABLETOP_MONGODB_URI` to enable it. New tabletops initialize empty owned libraries.
Uploaded artwork stays in the data directory. The following file-storage details apply
when MongoDB is not configured.

Created unit definitions are stored in `data/units.json`, with uploaded artwork
in `data/images/`. The directory is created automatically and excluded from Git.
Keep the entire `data` directory to preserve the library across server restarts
or to back it up. Run one server process per data directory.

For authenticated boards, browser WebSockets validate the HTTPS page origin against
`TABLETOP_WEBSOCKET_ALLOWED_ORIGINS`, a comma-separated list with no domain default.
Missing or invalid origins stop authenticated startup. The unauthenticated
board accepts same-host HTTP(S) origins. Clients without an Origin header remain supported; origin checks
never replace authentication or tabletop membership. See
[WebSocket origin rules](docs/public-hosting.md#websocket-origins).
Each socket write has a two-second deadline, and stalled broadcast clients are
disconnected so they cannot hold shared locks indefinitely.

The server validates names, types, upload sizes, image formats, and dimensions.
Library updates use an atomic file replacement; failed saves do not publish an
entry. An unreadable or invalid library stops startup rather than replacing it.

Plugin portraits live in their plugin folders. The server resolves `/images/{id}`
to plugin artwork, a fallback image in `static/images`, or an uploaded image.
Unknown image IDs return 404.
Clients never choose a server filesystem path.

Each placed unit has a distinct `ID`, a name, a `UnitType`, a `Size`, and an `ImageID`.
Multiple copies can share artwork. Movement preserves their name, type, size, image, and framing.
Library entries and uploads persist, while placed tokens and their positions are
still held in memory and reset when the server restarts.

## Unit sizes

The creation form defaults to Medium and offers all six D&D size categories.
Saved entries display their size in the library. With each grid square representing
5 feet, tokens use these square footprints:

| Size | Space | Grid footprint |
| --- | --- | --- |
| Tiny | 2½ × 2½ ft | ½ × ½ square |
| Small | 5 × 5 ft | 1 × 1 square |
| Medium | 5 × 5 ft | 1 × 1 square |
| Large | 10 × 10 ft | 2 × 2 squares |
| Huge | 15 × 15 ft | 3 × 3 squares |
| Gargantuan | 20 × 20 ft | 4 × 4 squares |

These follow the [D&D Creature Size and Space table](https://www.dndbeyond.com/sources/dnd/br-2024/playing-the-game#CreatureSize).
The built-in Knight is Medium and Goblin is Small. Existing saved definitions
without a size load as Medium, preserving their previous one-square footprint.
Sizes persist with the library and are retained when tokens move or reload.

## Todo

- [ ] Explore dedicated Docker/Go workers for sessions and a shared Redis plugin
  metadata cache; see [proposed session workers](docs/session-workers.md).
- [ ] Optimize large saved boards by separating strokes and ordered fog into
  referenced documents or bounded batches if board limits increase; see
  [MongoDB storage](docs/mongodb.md).

## License

tableTop is licensed under the [MIT License](LICENSE). Third-party components
retain their respective licenses.
