# Repository architecture

The Go backend is organized by responsibility. Browser JavaScript is grouped by
feature under `static/js`. Tests live beside the Go code they exercise, with
browser regression scenarios under `internal/handlers/testdata`.

See the [Go architecture diagrams](architecture-diagrams.md) for package imports,
struct/interface relationships, and Go file ownership.

## Backend packages

| Package | Responsibility |
| --- | --- |
| `internal/app/model` | Live board state; token, map, drawing, and artwork types; size/status rules; saved-board validation and capacity limits. |
| `internal/app/persistence` | Unit/map libraries, file writes, disk quotas, MongoDB adapters, stored membership, and invitation records. |
| `internal/auth` | OAuth providers, sign-in callbacks, account profiles, login sessions, and server admission checks. |
| `internal/handlers` | Board HTTP requests, HTML rendering, artwork responses, and WebSocket communication. |
| `internal/tables` | Tabletop creation/deletion, membership enforcement, per-table initialization, and routing. |
| `internal/plugins` | Plugin discovery, validation, and resolving bundled/operator content. |
| `internal/artwork` | Image conversion and sizing. |
| `internal/dice` | Preset validation, standard and mixed dice rolls, and per-set outcomes. |
| `templates` | Embedded HTML pages and partials for boards, the lobby and sign-in. |

The bundled content in root `plugins/` is distinct from the Go loader in
`internal/plugins`. The root Go package embeds Built-in v4, including its
portraits, as a fallback. Other packs are read from installed directories.
See [plugin installation and retention](plugins.md#installation-and-retention)
before upgrading a server with existing tables.

`model` is the shared foundation: it uses the standard library and embedded
bundled content. It has no HTTP, filesystem persistence, or MongoDB dependency.
`persistence` depends on `model`. The authentication, plugin, HTTP, and tabletop
packages consume those lower-level packages. Keep model changes independent of
transport and database code so the same validation applies to live and saved
boards.

Examples:

- A new token size or a change to saved drawing validation belongs in `model`.
- A change to invitation storage or MongoDB serialization belongs in `persistence`.
- A new provider's profile mapping belongs in `auth`.
- A new board endpoint belongs in `handlers`; a new tabletop lifecycle action belongs in `tables`.

## WebSocket responsibilities

The shared `WebSocketHandler` type remains in one Go package so its locks,
connection registries, and drawing state retain their existing ownership.

| File in `internal/handlers` | Responsibility |
| --- | --- |
| `websocket.go` | Shared handler state, construction, route registration, and board broadcasts. |
| `socket_connection.go` | Upgrades, connection limits, heartbeat deadlines, and cleanup. |
| `socket_positions.go` | Receiving token movement and broadcasting position snapshots. |
| `socket_board.go` | Initial board snapshots, drawing-message dispatch, and client registration/disconnection. |
| `socket_writer.go` | Ordered outgoing messages and coalesced position writes. |
| `pen.go`, `fog.go`, `ruler.go`, `presence.go` | Feature-specific updates and rules. |

Go subdirectories form separate packages. Methods on a type stay in the package
that defines that type. Before extracting another package, define the operations
it owns and the API its callers need. A future realtime package will need a board
service API because HTTP map loading/saving currently shares its drawing state
and locks with the socket handler.

## Browser features

```text
static/
  js/
    account/    invitation copying and lobby actions
    board/      input, geometry, zoom/pan, tools, tokens, and board controls
    dice/       dice form/results and animation adapter
    library/    artwork framing, search, and map editor
    realtime/   reconnecting sockets, board synchronization, and online users
    shared/     floating menus and notification lifecycle
  style.css
  images/
  vendor/
```

The board's script tags in `templates/index.html` define execution order. Scripts use
`defer`, run in that order, and share a small set of globals and document events.
Preserve that order when adding dependencies:

- `realtime/connection.js` provides `boardURL` and `connectBoardSocket`.
- `shared/menuUI.js` loads before scripts that create menus.
- `board/boardInput.js` loads before drag and drawing tools.
- `shared/touchHover.js` loads after board input and before board zoom so
  multi-touch cancels pending hover before the pinch handlers consume events.
- `board/drag.js` opens the movement input socket (`/ws/updateServer`) and
  defines drag state used by `realtime/boardSync.js`.
- `board/boardGeometry.js` loads before tools that calculate board coordinates.
- `realtime/boardSync.js` opens the position and board-event subscriptions after
  the map, drawing and fog listeners are ready to receive initial state.
- `shared/notifications.js` and `dice/diceAnimation.js` load before `dice/dice.js`.

Account pages load their own scripts from the Go page templates. All static
URLs start with `/static/`; HTTP and WebSocket requests for board content use
`boardURL` to retain tabletop scoping. Third-party assets retain their existing
paths under `static/vendor`.

Update every script reference and documentation link when moving a file. Bump a
script or stylesheet's `?v=` value when changing its contents at an existing URL.
A moved asset has a new URL, which also changes its cache identity.

## Build and test

From the project root, use Go 1.27.1 or newer:

```sh
go run .
```

With auth and WebSocket origin variables **unset**, open
[the private board](http://127.0.0.1:18080/?gm=true). Stop the process before
starting another against the same data. For a reusable binary, run
`go build -o main .` and then `./main` from the project root. `go run .` does
not update that binary. Rebuild and restart after changing Go code, embedded
HTML or the embedded Built-in pack. The server reads `static/` at runtime.

```sh
go test ./...
go test -race ./...
go vet ./...
```

`go test ./internal/handlers -run '^TestBrowserSync$' -count=1 -v` runs the
browser scenarios in headless Firefox, including dragging and overlapping HTMX
requests. They skip when Firefox is missing or when you run `go test -short ./...`.
Use `go fix -diff ./...` to preview automated changes and `go fmt ./...` to
format code. See [vendored dependencies](../static/vendor/README.md) for HTMX
and the 3D dice renderer.

## Further extraction

The large shared stylesheet and browser scenario file are useful candidates for
later feature-based splits. Further backend extraction should separate storage
adapters or board services behind explicit interfaces, keeping transaction and
lock ownership clear. `auth`, `plugins`, and `tables` already group related
responsibilities; introduce subpackages as independent responsibilities emerge.
