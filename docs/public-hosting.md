# Public hosting and server access

Keep the unauthenticated board private. For [Discord](setup-discord.md), forward
HTTPS traffic to `127.0.0.1:18080` on the Docker host or the port selected by
`TABLETOP_PORT`. Preserve the public `Host` and browser `Origin`, set
`X-Forwarded-Proto: https` and enable WebSocket upgrades.

For [Keycloak](setup-keycloak.md), replace the local URLs and certificates before
publishing through a tunnel or reverse proxy. Configure public HTTPS
addresses for both the board and Keycloak, a matching Keycloak hostname and OIDC
issuer, exact client callback/logout URLs, and the board's allowed WebSocket
origins. Both browsers and the app must reach and trust the issuer. Set the
proxy's upstream TLS trust and routing correctly; do not disable certificate
verification. Existing realms need their saved client URLs updated explicitly.
For a production service, use Keycloak production mode and a supported external
database, not the example's `start-dev` setup; the [standalone broker configuration](containers.md#standalone-keycloak)
is one provided option. Restrict administrative routes as described below.

## Server access and invitations

The [production Compose deployment](containers.md#start-the-app) requires
[provider settings](authentication.md),
`TABLETOP_ADMIN_USER_IDS` and `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS` in `compose/.env`.
List at least one admin: numeric Discord
IDs or exact raw [OIDC subjects](authentication.md#administrator-identities),
comma-separated, not display names. Administrators can sign in without an
invitation and use **Invite players** in the lobby. Server administration does
not grant GM privileges in another user's tabletop.

Each generated invitation link admits one new account and expires after
seven days. Share it privately. Only its hash is persisted, so the link is shown
once. Admins can revoke pending invitations. Admitted players are stored in
`access.json` in the active data directory and can return without another
invitation. Default Compose stores it at `/app/data/access.json` in the app's
named volume; the repository-root `data/` is used only for a host process started
there or the host-data override. See
[deployment storage locations](containers.md#persistent-data).

Server admission and board membership are separate. Players need a board’s
join code to join it. The server supports up to 256 admitted accounts and
100 pending invitations.

## Explicit development mode

With authentication and WebSocket origin variables unset, `go run .` or `./main`
serves the unauthenticated board on `127.0.0.1:18080` only. `go run . -dev` or `./main -dev`
forces that board even with authentication configured and listens on all
interfaces. Keep it private; never route it through a public tunnel.

Docker Compose itself cannot accept custom flags. The repository wrapper accepts
`-dev` and loads the development override, passing `-dev` to the app:

```sh
./compose/compose.sh -dev up --build -d
./compose/compose.sh -dev logs -f tabletop
./compose/compose.sh -dev down
```

This mode runs the unauthenticated development board with `?gm=true`. It uses a
separate volume, omits OAuth settings/secret mounts, and ignores
`TABLETOP_WEBSOCKET_ALLOWED_ORIGINS`. Present Origin headers must be valid HTTP(S)
origins matching the request host/effective port; missing Origin remains allowed.
Use normal `./compose/compose.sh up -d` to return to authenticated operation, with
complete OAuth and HTTPS-origin configuration. For real local sign-in use the
[Keycloak demo](setup-keycloak.md) instead.

## Network and resource limits

### Cloudflare tunnel (VTT)

The optional `compose/compose.tunnel.yaml` runs `cloudflared` alongside the app.
The tunnel name in Cloudflare can be **VTT**; its token identifies the tunnel,
so the name does not need to appear in the connector command.

Create the token file locally:

```sh
mkdir -p compose/secrets
chmod 700 compose/secrets
touch compose/secrets/cloudflare_tunnel_token
chmod 644 compose/secrets/cloudflare_tunnel_token
```

Open that file in your editor and paste only the tunnel token, without quotes,
`--token`, or the Docker command. This directory is excluded from Git and Docker
builds. Its private host permissions protect the files while the file permissions
allow the container to read its mounted secret. The connector uses Cloudflare's
[`--token-file` option](https://developers.cloudflare.com/cloudflare-one/networks/connectors/cloudflare-tunnel/configure-tunnels/run-parameters/#token-file),
keeping the token out of Compose YAML, container arguments, and environment variables.
If a token was shared in chat or otherwise exposed, rotate it before using it;
see [Cloudflare token rotation](https://developers.cloudflare.com/tunnel/reference/tunnel-tokens/).

In your tunnel, add a published application route for your public hostname, with
service type **HTTP** and service URL **tabletop:18080**. Leave the path and HTTP
Host Header override unset unless your proxy routing requires otherwise. The
connector shares the app's Docker network; its `localhost` refers to itself.

For a placeholder hostname `board.example`, configure:

```dotenv
AUTH_REDIRECT_URL=https://board.example/auth/discord/callback
TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example
```

Replace the hostname with your own; there is no application domain default.
Register the identical callback URL in Discord. For OIDC, use the registered
board callback (e.g. `/auth/oidc/callback`) and [issuer settings](authentication.md#openid-connect-oidc)
instead. This tunnel doesn't publish a separate broker. Keep client ID, secret, and
administrator IDs configured. Start normal authenticated hosting from the
repository root:

```sh
./compose/compose.sh -tunnel up -d
./compose/compose.sh -tunnel logs -f cloudflared
```

The tunnel stays running across container restarts. If using host-backed artwork
storage, combine `-host-data -tunnel`. After replacing a rotated token file, run
`./compose/compose.sh -tunnel up -d --force-recreate cloudflared`.
Stop the connector with `./compose/compose.sh -tunnel stop cloudflared` before
switching to development mode. The wrapper rejects combining `-dev` and `-tunnel`.

### Keycloak proxy

For the [optional broker](containers.md#standalone-keycloak), terminate trusted
HTTPS at a separate hostname such as `auth.example`. Route only that host to
`http://127.0.0.1:18081` from a trusted host proxy. Keep the backend, management
port 9000, metrics, health checks and PostgreSQL private. Restrict admin console
and API access to operators, e.g. via VPN. Prefer a public allowlist for the
chosen realm (`/realms/games/…`) and `/resources/…`; deny other paths including
`/admin/` and the master realm. Keep the operator route on trusted HTTPS too.

Reject unexpected hosts. Strip incoming `Forwarded` and `X-Forwarded-*` headers;
set `Host` and `X-Forwarded-Host` to the public broker authority,
`X-Forwarded-Proto: https`, `X-Forwarded-Port` to the external port and
`X-Forwarded-For` to the verified client address. **Overwrite**, don't append.
Set `KEYCLOAK_PROXY_TRUSTED_ADDRESSES` narrowly to the proxy source IP(s) or
CIDRs actually seen at the broker. A bridge gateway may represent multiple
callers; prevent untrusted local or container access, not just external traffic.
Verify the public issuer from both networks and confirm public admin requests
are denied. See [Keycloak proxy guidance](https://www.keycloak.org/server/reverseproxy).

### WebSocket origins

Set `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS` before authenticated startup, independently of
OAuth configuration. It is a comma-separated list of trusted HTTPS browser
origins, with no inferred/default domain. For example, replacing these placeholders:

```dotenv
TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example,https://alias.example:8443
```

- Each entry is only scheme, host, and optional port (1–65535): no callback path,
  trailing slash, userinfo, query, fragment, wildcard, trailing-dot host, or IPv6 zone.
  Use ASCII/punycode DNS names or IP addresses (IPv6 in brackets).
- Entry whitespace is trimmed; empty entries/trailing commas and any invalid or
  HTTP entry stop authenticated startup. Canonical duplicates collapse. The OAuth
  callback URL does not grant WebSocket access.
- Scheme/host case, canonical IP forms, and default ports normalize: for example,
  `https://BOARD.EXAMPLE:443` matches `https://board.example`; port 8443 is distinct.
  Unlisted origins and malformed, repeated, empty-present or `null` Origin headers
  are rejected with 403 at the upgrader, for all three board sockets.

Missing Origin remains supported; authentication, membership, roles and limits
still apply. Native clients can forge/omit Origin, so origin checks are not
identity checks. Extra aliases permit socket handshakes only: they do not configure
HTTP CORS, cross-origin cookies/forms, or a separate frontend.

Authenticated boards require HTTPS even for localhost browser sockets. Save
live maps before a restart; login sessions and unsaved live state do not survive it.

### Origin network and limits

The production app publishes port 18080 only on `127.0.0.1`. A host proxy can forward to
`http://localhost:18080`; a tunnel container should share the app network and use
`tabletop:18080`, not its own `localhost`. Players connect over public HTTPS/WSS;
register the matching HTTPS callback with the selected provider.

Forward Origin unchanged and support WebSocket upgrades. Preserve the public Host
where needed for your proxy's routing, but **normal-mode origin validation does
not use request Host, backend TLS, or forwarding headers to grant trust**. A
listed HTTPS Origin works over internal HTTP; spoofing `X-Forwarded-Host` or
`X-Forwarded-Proto` cannot make an unlisted Origin acceptable. Use the configured
HTTPS URL in a browser and verify session-prefixed `wss://` handshakes return 101;
local backend HTTP probes alone do not validate TLS or the live proxy.

The app container is capped at 1 GiB RAM, one CPU, and 128 processes. Docker logs
rotate at 10 MiB with three files retained. Upload decoding is limited to two
concurrent requests. HTTP headers have a 5-second timeout and 32 KiB limit;
request reads, response writes, and idle connections have bounded lifetimes.

WebSocket messages are limited to 1 KiB. Drawing/movement messages allow 120 per
second with a burst of 240. Connection limits are 96 per tabletop, 24 per user,
and 256 server-wide. Heartbeats close dead connections. Login attempts,
authenticated requests, uploads, and creation requests are rate-limited too.
Each account can have four simultaneous browser logins, with 512 server-wide.

There are at most 32 tabletops with 64 members each. Live boards permit 500
tokens, 1,000 strokes, 5,000 fog marks, and 50,000 drawing/fog points combined.
Erasing strokes reclaims their points; clearing the board resets drawing history
and erased IDs. Saved boards over these limits are refused on load and their
files are preserved. These bounds complement the [disk quota](containers.md#storage-limits).

## Backups and restore

The file backup below covers artwork and local settings. Map/unit documents and
status definitions live in MongoDB and require a separate database backup; see
[MongoDB backup and restore](mongodb.md#initialization-backups-and-limits).

Back up the default app volume:

```sh
./compose/backup.sh
```

The script pauses a running app while archiving `/app/data`, then unpauses it
even if backup fails. It preserves in-memory state, but clients may need to
reconnect if a large backup takes longer than a heartbeat timeout. Archives
default to `backups/` with private file permissions. Run one backup at a time;
copy successful archives to another machine or storage service. These tools
require Docker and gzip; restore validation also requires Python 3.

Restore a matching file and MongoDB backup into **new volumes**, retaining the
original volumes. For the bundled MongoDB service:

```sh
./compose/compose.sh stop tabletop mongo
export TABLETOP_DATA_VOLUME=tabletop-restored-data
export TABLETOP_MONGODB_DATA_VOLUME=tabletop-restored-mongodb-data
export TABLETOP_MONGODB_CONFIG_VOLUME=tabletop-restored-mongodb-config
./compose/restore.sh backups/tabletop-YOUR-BACKUP.tar.gz
./compose/compose.sh up -d --wait mongo
./compose/compose.sh exec -T mongo mongorestore --archive --gzip --stopOnError < backups/tabletop-YOUR-BACKUP.archive.gz
./compose/compose.sh up -d tabletop
```

Choose unused volume names and keep the database name used by the backup. Finish
both restores successfully before starting the app. Restoring only the files
would pair older artwork and session membership with the current database's
map/unit documents. See [paired backup instructions](mongodb.md#initialization-backups-and-limits).
For an external MongoDB server, restore into a new database and configure
`TABLETOP_MONGODB_URI` and `TABLETOP_MONGODB_DATABASE` before starting the app.

Save live board state before stopping. The app must be stopped and the file
restore target empty. File restore validates archive paths and refuses links or
special files. It creates a stopped app container to initialize volume ownership
before extracting the archive. Keep all selected volume names in `compose/.env`
afterward. A restore requires signing in again. Verify admitted membership,
saved maps, status definitions, and artwork.

For the host-data override, export `TABLETOP_HOST_DATA=1`, `TABLETOP_UID`, and
`TABLETOP_GID` before using the wrapper or backup scripts; the helper uses the
same bind mount. Restore still requires an empty host data directory.
Development and host-data modes cannot be combined.

### Broker recovery

Neither backup above covers Keycloak. Before upgrading, retain its image
versions, Compose file, DNS/proxy settings, provider extensions, broker.env,
secret files and app client configuration securely. Back up PostgreSQL
separately; a realm export alone isn't a database backup. Example with the
[broker shell helper](containers.md#publish-and-start-the-broker), during a
sign-in maintenance window:

```sh
(
  set -eu
  umask 077
  backup=$(mktemp "$HOME/keycloak.XXXXXXXX")
  broker exec -T postgres pg_dump -U postgres -d keycloak -Fc > "$backup"
  broker exec -T postgres pg_restore --list < "$backup" > /dev/null
  printf 'Keycloak archive: %s\n' "$backup"
)
```

Protect the archive like a credential, encrypt off-host copies and test a
restore. This dump covers the database, not cluster roles. To roll back a
failed upgrade, stop the broker with `broker down`, retaining the old volume.
On an isolated recovery host with **empty** project storage, use the matching
Compose file, compatible pre-upgrade images and original secrets. Define the
same helper there. Initialization creates the matching DB role and database;
restore before starting Keycloak:

```sh
broker up -d --wait postgres
broker exec -T postgres pg_restore --exit-on-error -U postgres -d keycloak < /secure/keycloak.dump
```

Use your actual archive path. Only after a successful restore run `broker up -d`.
Keep the original public hostname, realm, proxy trust and client configuration;
never point an older image at an upgraded database. Verify exact issuer,
unchanged client subjects, fresh local and upstream sign-in and board ownership
before switching traffic.
