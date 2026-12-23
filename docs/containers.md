# Running tableTop in containers

This guide covers the [production stack](#start-the-app) in `compose/` and the
optional [standalone Keycloak broker](#standalone-keycloak). You need Docker
Compose v2. The app container runs as UID/GID 10001.

For the root Compose files, follow the [invite-only server](setup-invite.md),
[development sandbox](setup-local.md), [Discord](setup-discord.md) or
[Keycloak](setup-keycloak.md) setup guide. The invite-only stack includes
[HTTPS proxy instructions](setup-invite.md#play-remotely-over-https) and needs
no identity provider.

## Authenticated local testing

Follow the [Keycloak setup guide](setup-keycloak.md) to test sign-in and invitations with local accounts.

Both `tabletop.localhost` and `auth.localhost` must resolve to `127.0.0.1`.
If needed, temporarily add `127.0.0.1 tabletop.localhost auth.localhost` to
`/etc/hosts`; bypass external proxies for both hosts.

[Test the whitelist](setup-keycloak.md#test-the-whitelist) with `admin` and
`player` in separate browser profiles. You can also verify that `guest` cannot
reuse an accepted invitation. **Sign out** closes the session and its sockets,
ends Keycloak SSO and returns to `/login`.

Use `root` for realm administration or `idp-manager` for the disabled
[Google, Apple and Microsoft presets](authentication.md#google-apple-and-microsoft-through-keycloak).
The latter can manage identity providers, not users or realm settings. Protect
this account: whoever controls identity providers controls trusted sign-ins.
Use test upstream credentials only; the provider must accept the local callback
and be reachable by both the browser and Keycloak. An upstream login does not
bypass tableTop invitations or grant GM access.

## Start the app

Run the commands below from the repository root. Docker configuration lives in
`compose/`. The repository-root `.dockerignore` excludes runtime credentials
and generated binaries from the build context. The default Docker image ships
only the latest public release of each bundled plugin. Before upgrading, retain
any older versions your tables use. [Mount extra or older releases read-only](plugins.md#installation-and-retention)
through `TABLETOP_PLUGIN_DIRS` without replacing `/app/plugins`.

Prepare the runtime configuration and secret file:

```sh
mkdir -p compose/secrets
chmod 700 compose/secrets
touch compose/secrets/oauth2_client_secret
chmod 644 compose/secrets/oauth2_client_secret
```

The private host directory restricts access to your user; the secret file must
also be readable by the container's UID 10001. Compose file secrets preserve
host file permissions.

Put only the selected provider's client secret in `compose/secrets/oauth2_client_secret`, with no
variable name or surrounding quotes. Create `compose/.env` with the public
client ID, HTTPS callback, administrator IDs, and trusted WebSocket origins.
Replace `board.example` below with your actual browser hostname; it is not a default:

```dotenv
AUTH_CLIENT_ID=your-application-client-id
AUTH_REDIRECT_URL=https://board.example/auth/discord/callback
TABLETOP_ADMIN_USER_IDS=your-numeric-discord-user-id
TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example
```

This example uses Discord (default). For `TABLETOP_AUTH_PROVIDER=oidc`, use
[the OIDC settings and client secret](authentication.md#openid-connect-oidc)
instead.

List trusted HTTPS origins separated by commas, without paths or trailing slashes.
Include a nondefault port if needed. See [WebSocket origin rules](public-hosting.md#websocket-origins).

Compose mounts the client secret read-only. Keep it in `compose/secrets/`, which
Git and the Docker build context exclude. For Cloudflare, follow the
[tunnel instructions](public-hosting.md#cloudflare-tunnel-vtt).

Compose interpolates these values into `compose/compose.yaml` and automatically
loads `.env` beside that file when using the commands below. Exported shell
variables take precedence. To keep the name `compose/tabletop.env`, pass
`--env-file compose/tabletop.env` on each Compose command instead:

```sh
docker compose --env-file compose/tabletop.env -f compose/compose.yaml up --build -d
```

The secret remains in its mounted file. [Provider setup](authentication.md)
covers application registration. The [backup and restore scripts](public-hosting.md#backups-and-restore)
don’t pass `--env-file`; supply the same project and storage settings through
`compose/.env` or exported variables before using them.

Stop any host server or root stack using port 18080 first. This deployment
publishes `127.0.0.1:18080` regardless of the root stacks’ `TABLETOP_PORT`:

```sh
docker compose -f compose/compose.yaml up --build -d
docker compose -f compose/compose.yaml logs -f tabletop
```

Open the public HTTPS URL. Your proxy forwards requests to the HTTP backend on
port `18080`. For private HTTP development, see [development mode](public-hosting.md#explicit-development-mode).

## Restart or rebuild the app

**Save live maps before restarting or recreating containers.** The following
recreate and shutdown commands are for the **default deployment only**. Keep
your original project, env file, volume names, database settings and overrides
(including `-host-data` with the original UID/GID and `-tunnel` if used).
Omitting the host-data override selects a different data directory.

After changing `compose/.env`, `compose/compose.yaml`, or the secret file,
recreate the service to load the new values:

```sh
docker compose -f compose/compose.yaml up -d --force-recreate
```

After changing application code or assets, rebuild both executables and the image:

```sh
./compose/rebuild.sh
```

The script builds the local `main` executable, then runs `docker build` to create
the `tabletop-tabletop` image used by Compose. Go and a running Docker daemon are
required; runtime configuration is needed only when starting the container. The script checks
these prerequisites before building, stops on failure, and works from any
working directory.
To replace the running container afterward:

```sh
docker compose -f compose/compose.yaml up -d --no-build --force-recreate
```

The Dockerfile uses ordinary build steps and Docker layer caching. The rebuild
script selects the classic builder, so Buildx is not required.
`docker compose -f compose/compose.yaml down` stops the app and MongoDB and retains
their data volumes.

## Standalone Keycloak

Use `compose/compose.keycloak.yaml` to host your own production OIDC provider.
It runs Keycloak 26.8.3 and a private PostgreSQL 17.12 database. Configure the
realm and HTTPS proxy separately. Requires Docker Compose 2.23.1 or later.

### Provision broker secrets

On the Docker host create a **new**, private directory outside the checkout.
Example for Linux, run once in a subshell (stops if the directory exists):

```sh
(
  set -eu
  umask 077
  mkdir -m 700 "$HOME/tabletop-broker"
  cd "$HOME/tabletop-broker"
  printf '%s\n' kc_service > db_username
  printf '%s\n' initial_operator > admin_username
  for f in postgres_password db_password admin_password; do
    openssl rand -hex 32 > "$f"
  done
  chmod 444 postgres_password db_username db_password admin_username admin_password
)
```

Keep the parent directory owner-only (0700); **never** put broadly readable
files in a traversable directory. File-backed Compose secrets preserve host
permissions. The individual read-only mounts must be readable by Keycloak
(UID 1000) and/or PostgreSQL (including UID 999 in this image); narrowly scoped
ACLs are another option. Use one nonempty raw value per file, a distinct
non-superuser DB login and separate random passwords. Do not pass credentials
in shell arguments, Compose variables or logs.

Create `$HOME/tabletop-broker/broker.env` (0600). Replace every example,
including absolute paths and proxy source address. Use a fixed public DNS name
(optionally `:port`), **without** scheme, slash or realm path; Compose adds HTTPS.

```dotenv
KEYCLOAK_HOSTNAME=auth.example
KEYCLOAK_PROXY_TRUSTED_ADDRESSES=192.0.2.10
KEYCLOAK_POSTGRES_PASSWORD_FILE=/home/operator/tabletop-broker/postgres_password
KEYCLOAK_DB_USERNAME_FILE=/home/operator/tabletop-broker/db_username
KEYCLOAK_DB_PASSWORD_FILE=/home/operator/tabletop-broker/db_password
KEYCLOAK_ADMIN_USERNAME_FILE=/home/operator/tabletop-broker/admin_username
KEYCLOAK_ADMIN_PASSWORD_FILE=/home/operator/tabletop-broker/admin_password
```

### Publish and start the broker

Configure a [restricted HTTPS proxy](public-hosting.md#keycloak-proxy) first.
Trust only its actual source IPs as seen by Keycloak after Docker networking,
not the example IP, client addresses or all networks. From the repository root
with no exported overrides, define this helper in your shell:

```sh
broker() {
  docker compose --env-file "$HOME/tabletop-broker/broker.env" \
    -p tabletop-keycloak -f compose/compose.keycloak.yaml "$@"
}
broker up -d
broker ps
```

Wait for startup. Via the restricted admin route, sign in to `master` using
the bootstrap files. Create a permanent named administrator with MFA, test
access in a separate browser, then delete the temporary account. All files
remain required at startup. Editing them does not rotate credentials in an
initialized database or recreate the bootstrap user. Coordinate database
password changes with PostgreSQL and recreate the affected containers.

[Provision the realm, client and upstream](authentication.md#openid-connect-oidc),
verify exact HTTPS discovery and then start the board separately. Neither
`compose.sh` nor the app's `down` manages Keycloak. To stop the broker, run
`broker down` **without `-v`**. `broker up -d` reuses the project-scoped
`postgres-data` volume. [Back it up separately](public-hosting.md#broker-recovery)
before changes.

## Persistent data

The storage location depends on how the app is started:

| Deployment option | Application data location | Uses repository-root `data/`? |
| --- | --- | --- |
| Host process started from the repository root (`go run .` or `./main`) | `./data`, relative to the process working directory | Yes |
| Root `compose.yaml` (invite-only, `docker compose up`) | `tabletop-local-invite_tabletop-data` | No |
| Root `compose.dev.yaml` (development sandbox) | `tabletop-local-board_board` | No |
| Root `compose.discord.yaml` | `tabletop-local-discord_tabletop-data` | No |
| Root `compose.keycloak.yaml` | `tabletop-local-keycloak_board` | No |
| Production `compose/compose.yaml` | `tabletop_tabletop-data` | No |
| Production with `-host-data` or `compose.host-data.yaml` | Repository-root `data/` | Yes |
| `./compose/compose.sh -dev` | `tabletop_tabletop-dev-data` | No |

All Compose options mount app data at `/app/data`. The table shows default
volume names; `TABLETOP_DATA_VOLUME` overrides the production volume name. The Docker
image does not copy the repository's `data/` into the container. The default
volume starts independently of that directory; switching to `-host-data` selects
a different data source and does not migrate existing volume contents.

The persistent server whitelist is `access.json` in the selected data location.
Its `members` array contains browser credential hashes, Discord IDs or internal
OIDC IDs. The optional
`names` map stores display names for the admin **Whitelist** page. `invites`
contains invitation hashes, expiry times and issue numbers. `lastIssued` and
`removedThrough` prevent older links from readmitting a removed account across
restarts. Back up the whole file. For production Compose, the live file
is `/app/data/access.json` inside the app container, not the repository's
`data/access.json`. In invite mode the GM manages access. For Discord and OIDC,
configure admins with `TABLETOP_ADMIN_USER_IDS`. Server access remains in this
file even when MongoDB is enabled. Development mode bypasses authentication.

To verify the running production container’s data mount, run from the repository
root with the same wrapper flags used to start it. For a root stack, substitute
its own `docker compose` command and file for `./compose/compose.sh`:

```sh
docker inspect "$(./compose/compose.sh ps -q tabletop)" \
  --format '{{range .Mounts}}{{if eq .Destination "/app/data"}}{{.Type}} {{.Name}} {{.Source}} -> {{.Destination}}{{end}}{{end}}'
```

A `volume` result identifies Docker-managed storage; a `bind` result identifies
the mounted host directory. Application files survive container replacement.
Live board state and login sessions still reset when the process restarts, as
they do outside a container. Save maps to retain live board content.

The private board uses the data directory directly. Signed-in tables use
`sessions/<id>/` beneath it. Each board stores uploaded unit art in `images/`
and map backgrounds in `maps/`. Without MongoDB, that same board directory
holds `units.json`, `maps.json` and `statuses.json`. Account preferences and
table membership stay in `preferences.json` and `sessions.json` at the root.

Compose uses MongoDB for owned map and unit definitions, saved board snapshots
and status additions. The app waits for the database health check. MongoDB has
no published host port. The wrapper’s `-dev` override uses separate app and
bundled MongoDB volumes, but inherits any external `TABLETOP_MONGODB_URI`.
The file backup scripts cover only the app data directory, not the database
or plugins. See [MongoDB storage](mongodb.md) for settings and paired backups.

### Storage limits

The app defaults to **5 GiB total** under `/app/data` and **512 MiB per tabletop**.
Stored PNG images and locally saved JSON libraries and boards count toward both
limits. Root session, access and preference files count only toward the total.
MongoDB documents count toward neither limit. Image sizes are measured after
conversion to PNG. The app rejects growth that would cross either limit and
explains the storage problem in the form or save response. Existing data stays
readable; deletions and shrinking saves remain available when storage is full.
A whitelist removal can use up to 48 extra bytes to block a provider account
from rejoining with an older invitation. This allowance applies only to removal.

Override the limits in `compose/.env` using positive byte counts:

```dotenv
TABLETOP_STORAGE_LIMIT_BYTES=5368709120
TABLETOP_SESSION_STORAGE_LIMIT_BYTES=536870912
```

Recreate the service after changing these values. For a host process, export
the same variables before starting it. The tabletop limit must not exceed the
total limit. The standalone development board also uses the tabletop limit.

All libraries in one process share the quota check, so concurrent uploads
cannot bypass the global limit. Disk usage is measured before growing writes,
including existing files after restart and artwork retained for placed units
or saved boards. Deleting a unit definition preserves its artwork; deleting a
map removes that map's image. Existing data is never automatically deleted.

These limits cap committed file bytes written by the app. Atomic library/image
updates temporarily keep both old and new files on disk, so leave additional
free space. Filesystem overhead, Docker images/logs, backups, and writes from
other processes are outside this cap. An ordinary Docker named volume has no
configured size limit of its own; for an OS-enforced physical ceiling, use a
filesystem quota or a dedicated filesystem for the data directory. Run one app
process per data root, as the app quota lock is held within that process.

### Use the repository's data directory

To use your existing host `data/` directory instead, use the optional override
on Linux with your host UID and GID:

```sh
mkdir -p data
TABLETOP_UID="$(id -u)" TABLETOP_GID="$(id -g)" \
  docker compose -f compose/compose.yaml -f compose/compose.host-data.yaml up --build -d
```

Use those same environment values and Compose files for subsequent commands.
This keeps ownership compatible with your host user. Run one app process per
data directory; stop the host app before sharing that directory with a container.

Compose keeps the image filesystem read-only and mounts `/tmp` separately for
transient files. Persistent writes go to `/app/data`. The client ID and redirect
URL are ordinary configuration; the client secret uses the separate read-only
mount.

## Verification

The static Go build and Compose YAML can be checked locally. To validate the
actual container on a machine with Docker:

```sh
docker compose -f compose/compose.yaml config --quiet
DOCKER_BUILDKIT=0 docker build -f compose/Dockerfile -t tabletop-tabletop .
docker compose -f compose/compose.yaml up -d
curl --fail http://localhost:18080/
```

The local HTTP curl only probes the backend/login redirect; it does not validate
HTTPS or browser sockets. Open the configured HTTPS URL, finish sign-in,
create a tabletop, and confirm session-prefixed `wss://` connections return 101.
Reconnect after recreating the container to check persisted membership and saved
maps. Keep runtime credentials out of build arguments and Dockerfile `ENV`
instructions.
