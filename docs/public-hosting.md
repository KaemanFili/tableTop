# Public hosting and server access

Keep the development sandbox private. Forward HTTPS traffic only to an
[invite-only](setup-invite.md#play-remotely-over-https) or account-based server.
The [production provider stack](containers.md#start-the-app)
publishes `127.0.0.1:18080` on the Docker host. The root [Discord stack](setup-discord.md)
uses the same default but accepts a different `TABLETOP_PORT`. Preserve the
public `Host` and browser `Origin`, set `X-Forwarded-Proto: https` and enable
WebSocket upgrades.

Do not publish the [local Keycloak demo](setup-keycloak.md). Use a production
issuer such as the [standalone broker](containers.md#standalone-keycloak) with
the production app. Configure public HTTPS addresses for both, a matching
Keycloak hostname and OIDC issuer, exact client callback/logout URLs, and the
board's allowed WebSocket origins. Both browsers and the app must reach and
trust the issuer. Do not disable TLS verification. Update saved client URLs in
existing realms and [restrict administrative routes](#keycloak-proxy).

## Server access and invitations

**Invite-only:** Follow the [invite-only setup](setup-invite.md). The GM password
protects tabletop creation and server administration. Players need only a link
and display name. Configure one exact HTTPS origin for remote play.

**Account-based:** The [production Compose deployment](containers.md#start-the-app) requires
[provider settings](authentication.md),
`TABLETOP_ADMIN_USER_IDS` and `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS` in `compose/.env`.
List at least one admin using numeric Discord IDs or exact raw
[OIDC subjects](authentication.md#administrator-identities), separated by commas.
Server admins can sign in without an invitation and manage the whitelist.
Creating a tabletop makes you its GM, not a server admin.

### Invite a player

1. In the lobby, choose **Invite players → Create invitation**. Copy the link
   and share it privately. It’s shown only once because tableTop stores just
   its hash. Each link admits one player and expires after **24 hours**.
   Check **Pending invitations** for the exact expiry time or select
   **Revoke invitation** to cancel an unused link.
2. The player opens the link and chooses a display name (invite-only) or signs
   in (Discord or OIDC). tableTop adds the browser or account to the whitelist.
3. To join an existing tabletop, the player enters the GM’s **Join code** in
   the lobby and selects **Join as player**. A join code alone doesn’t grant
   server access.

### Remove or readmit a player

Open **Whitelist** in the lobby (`/admin/whitelist`). Check the browser or account
ID, not just the display name, then select **Remove access → Confirm removal**.

- **Invite-only:** This disconnects the selected browser and invalidates its
  cookie. An unused link can create a new identity, even with the same name.
  Revoke any outstanding links the player may hold. To return, the player needs
  an invitation and the tabletop join code.
- **Discord or OIDC:** Removal ends the account’s tableTop sessions on all devices,
  not its provider session. To restore its memberships and ownership, issue a new
  invitation after removal and have the player sign in with the same account.
  Older pending links still work for others. Manage configured admins through
  `TABLETOP_ADMIN_USER_IDS`.

The server supports up to 256 admitted browsers or accounts and 100 pending invitations.
If the whitelist is full, remove an unused entry. A player with a valid link can
retry it before it expires. The [whitelist is stored in `access.json`](containers.md#persistent-data),
even when you use MongoDB.

## Explicit development mode

**Stop all public forwarding to the board before switching to development.**
This includes host proxies and any [running tunnel connector](#cloudflare-tunnel-vtt).
The wrapper rejects `-dev -tunnel` but does not stop an existing connector.
Anyone who can reach the unauthenticated board can opt into GM mode with `?gm=true`.

- **Host:** With authentication and WebSocket origin variables unset, `go run .`
  or `./main` listens only on `127.0.0.1:18080`. Adding `-dev` forces the
  unauthenticated board on **all interfaces**, without isolating `data/` or
  changing MongoDB settings.
- **Docker:** Run `docker compose -f compose.dev.yaml up --build -d` from the
  project root. This sandbox and the wrapper below publish only on host loopback.

The wrapper uses the **same Compose project** as production. Save live maps
before switching. `-dev` cannot be combined with `-host-data`. It selects
separate app and bundled MongoDB volumes but inherits any [external MongoDB URI](mongodb.md).
To use the bundled database:

```sh
TABLETOP_MONGODB_URI=mongodb://mongo:27017 ./compose/compose.sh -dev up --build -d
./compose/compose.sh -dev logs -f tabletop
./compose/compose.sh -dev down
```

The `-dev` override omits the OAuth secret mount. Development mode ignores
`TABLETOP_WEBSOCKET_ALLOWED_ORIGINS`. Present Origin headers must be valid HTTP(S)
origins matching the request host/effective port; missing Origin remains allowed.
Restart with the original production settings and verify sign-in before resuming
public forwarding. For real local sign-in use the [Keycloak demo](setup-keycloak.md).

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

For [invite-only play](setup-invite.md), set `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS`
to one exact HTTPS browser origin. Only local invite mode accepts HTTP at
`127.0.0.1` or `localhost`.

For Discord or OIDC, set `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS` independently of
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

Discord and OIDC require HTTPS even for localhost browser sockets. Save live
maps before a restart. GM and provider sessions and unsaved live state do not
survive it; invited browser identities do.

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

**For a full backup, follow the [paired backup and restore procedure](mongodb.md#initialization-backups-and-limits).**
Save live maps first. Keep the app data, MongoDB archive and exact plugin versions
together. A file backup alone cannot restore saved maps, units or status additions.

`compose/backup.sh` and `compose/restore.sh` target the authenticated `compose/`
stack, **not** the root stacks or `-dev`. Check the [active data mount](containers.md#persistent-data)
and match the production project, volumes and database settings using `compose/.env`
or exported variables. The scripts don’t pass a custom `--env-file`. For a root
stack, stop the app and back up that project’s app volume, `mongo` database and
referenced plugin versions separately.

For `-host-data`, export `TABLETOP_HOST_DATA=1` and the original `TABLETOP_UID`
and `TABLETOP_GID` **before** running either script. This selects the host bind
mount instead of a named volume. Restore requires an empty target directory.

To archive **only** the configured app data (including artwork and membership):

```sh
./compose/backup.sh
```

The script pauses a running app while archiving `/app/data`, then unpauses it
even if backup fails. It preserves in-memory state, but clients may need to
reconnect if a large backup takes longer than a heartbeat timeout. Archives
default to `backups/` with private file permissions. Run one backup at a time;
copy successful archives to another machine or storage service. These tools
require Docker and gzip; restore validation also requires Python 3.

Restore into empty storage with the app stopped. File restore validates archive
paths and refuses links or special files. It creates a stopped app container to
initialize volume ownership before extracting the archive. Start the app only
after restoring the matching database and plugin versions too. Sign in again
and verify admitted membership, saved maps, status definitions and artwork.

### Broker recovery

App and MongoDB backups do not cover Keycloak. Before upgrading, retain its image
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
