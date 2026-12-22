# MongoDB storage

Set `TABLETOP_MONGODB_URI` to enable MongoDB for map and unit libraries and
status definitions. `TABLETOP_MONGODB_DATABASE` defaults to `tabletop`. Without
a URI, owned libraries and status additions use JSON files. Plugin defaults are
read from installed version folders in both modes.

For a private board with authentication and WebSocket origin settings unset,
connect to local MongoDB with:

```sh
TABLETOP_MONGODB_URI=mongodb://127.0.0.1:27017 \
TABLETOP_MONGODB_DATABASE=tabletop go run .
```

All [Compose board deployments](../README.md#run-with-docker-compose) include a private
`mongo:8.0` service at `mongodb://mongo:27017` by default. Each root Compose file
uses its own project volumes and a database named `tabletop`. After configuring
[production sign-in](containers.md#start-the-app), start the separate production
stack with:

```sh
./compose/compose.sh up --build -d
```

The app waits for MongoDB's health check before starting. MongoDB uses an internal
Docker network shared with the app and publishes no host port. Its data and
configuration directories use persistent named volumes. Stopping Compose retains
these volumes.

For the production stack, set `TABLETOP_MONGODB_URI` in `compose/.env` to use an
external server. The bundled service still starts and must pass its health check.
`TABLETOP_MONGODB_DATA_VOLUME` and `TABLETOP_MONGODB_CONFIG_VOLUME` override the
production volume names for the bundled service only.

`./compose/compose.sh -dev` selects separate bundled MongoDB volumes and database
`tabletop_dev` (override with `TABLETOP_DEV_MONGODB_DATABASE`). It **inherits the
URI**, including an external server. To keep development on the bundled service,
set `TABLETOP_MONGODB_URI=mongodb://mongo:27017` for the [development command](public-hosting.md#explicit-development-mode).

Use one database per deployment/data directory. The app shares one connection
pool, requires acknowledged writes, and bounds operation timeouts. A database
failure is reported rather than silently switching back to JSON.

## Map and unit documents

The `maps` and `units` collections contain one document per definition:

```json
{
  "_id": "TABLETOP_ID/MAP_ID",
  "scope": "TABLETOP_ID",
  "schemaVersion": 1,
  "definition": {
    "id": "MAP_ID",
    "name": "Forest",
    "width": 20,
    "height": 10,
    "offsetX": 0,
    "offsetY": 0,
    "board": {
      "units": [],
      "strokes": [],
      "fog": [],
      "rulers": []
    }
  }
}
```

The unauthenticated board uses scope `dev`; authenticated boards use their tabletop
ID. Scope indexes support loading one tabletop's libraries. Document IDs include
the scope so identical definition IDs cannot collide between tabletops.

Save Map replaces the map document, committing metadata and the embedded saved
board together. Assigned token statuses are included in `board.units`. Live board
state resets on restart; save the map first and use Load Map to restore it.
Boards over the application capacity limits can be listed and deleted but not
loaded or saved.

If a delete response is lost, the app checks MongoDB to confirm whether the
document was removed. While the outcome remains unconfirmed, that entry cannot
be loaded, spawned, or saved; it stays listed so you can retry Delete.

Artwork stays in the data directory. Session membership and server access
settings also stay in local files. Run one app process per data directory.

## Status additions

Plugin status defaults come from the selected version's `statuses.json` and are
read-only. Each tabletop stores only its own additions in `settings`:

```json
{
  "_id": "unit_statuses/TABLETOP_ID",
  "schemaVersion": 2,
  "options": [
    { "value": "Marked", "color": "#123456" }
  ]
}
```

The initial additions list is empty. The picker, accepted values, and token
colors use the plugin's ordered defaults followed by these additions. Names
cannot duplicate defaults. The combined list contains 1–256 unique UTF-8 names,
at most 80 characters each without surrounding whitespace, and `#RRGGBB` colors.
Restart after editing additions in MongoDB; no status management UI is included.

## Initialization, backups, and limits

New tabletops store a plugin ID/version/fingerprint binding and initialize empty
owned map/unit libraries and status additions. No plugin default documents or
artwork are imported into MongoDB or session storage. Saving a default map creates
an owned map document with its embedded board and a plugin artwork reference;
further saves update that owned document. Defaults cannot be deleted.

The `library_initialization` collection distinguishes initialized empty owned
libraries from unfinished initialization. Failed session initialization remains
owner-only with Retry and Delete controls. Sessions with imported plugin defaults
or pending imports are unsupported. Create new plugin-bound tabletops instead.

Back up the data directory, MongoDB and every exact referenced plugin version
together. The scripts archive only the data directory. Keep separate copies of
[required plugin folders](plugins.md#installation-and-retention), including older
versions no longer in the default image and any read-only mounts.

**These commands are for the authenticated `compose/` stack with named volumes
and bundled MongoDB only.** The scripts do not target root Compose projects or
`-dev`; the development override does not switch the maintenance volume. Match
the original project, volume and database settings in `compose/.env` or exported
variables. See [host-data and custom env file precautions](public-hosting.md#backups-and-restore).

Save live maps and choose new filenames. Run from the repository root with
MongoDB running. Keep plugin folders unchanged while copying them separately.
The commands stop on error and may leave the app stopped:

```sh
(
  set -euC
  umask 077
  ./compose/compose.sh stop tabletop
  ./compose/backup.sh backups/tabletop-files.tar.gz
  ./compose/compose.sh exec -T mongo mongodump --archive --gzip > backups/tabletop-mongo.archive.gz
  ./compose/compose.sh start tabletop
)
```

For recovery, use both archives from the same backup. Save live maps before
stopping. Choose **new, unused** volume names and keep the original database name:

```sh
(
  set -eu
  ./compose/compose.sh stop tabletop mongo
  export TABLETOP_DATA_VOLUME=tabletop-restored-data
  export TABLETOP_MONGODB_DATA_VOLUME=tabletop-restored-mongodb-data
  export TABLETOP_MONGODB_CONFIG_VOLUME=tabletop-restored-mongodb-config
  ./compose/restore.sh backups/tabletop-files.tar.gz
  ./compose/compose.sh up -d --wait mongo
  ./compose/compose.sh exec -T mongo mongorestore --archive --gzip --stopOnError < backups/tabletop-mongo.archive.gz
)
```

Only after both restores succeed, persist the new volume names in `compose/.env` (the
exports above are temporary), check for conflicting shell overrides and restore
the required plugin folders. Then run `./compose/compose.sh up -d tabletop` with
any original mount overrides. Keep the original volumes until recovery is verified.

For an external server, use its own backup tools instead of `exec mongo`. Restore
into a new database and set `TABLETOP_MONGODB_URI` and `TABLETOP_MONGODB_DATABASE`
to match before starting the app with the corresponding file backup.

The app’s file quotas exclude MongoDB bytes; manage database capacity separately.
Artwork is retained if a MongoDB create fails because a timeout can leave the
database write's outcome uncertain.

The app rejects map and unit documents over 16 MiB of encoded BSON. Board limits
are 500 tokens, 1,000 strokes, 5,000 fog marks, 64 rulers, and 50,000 points
shared between pen and fog.

## Future optimization

- [ ] If board limits increase, separate strokes and ordered fog into documents
  or bounded batches referenced by the map's saved-board ID. Preserve fog order
  and finish writing the saved board before changing the map's reference. Keep
  units and rulers embedded unless their growth warrants separation.

## Verification

Integration tests use randomly named databases and remove them afterward:

```sh
TABLETOP_TEST_MONGODB_URI=mongodb://127.0.0.1:27017 go test -race ./...
```

Without this variable, database integration tests are skipped. BSON round-trip
and size checks still run.
