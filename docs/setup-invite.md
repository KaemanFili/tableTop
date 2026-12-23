# Set up an invite-only server

One GM manages tabletops, invitations and the whitelist. Players join with a link and a display name. No external accounts are required.

The default [`compose.yaml`](../compose.yaml) runs tableTop and a private MongoDB instance in a dedicated Compose project with its own data volumes.

## Start with Docker Compose

Create a private `secrets` directory in the project root, excluded from Git and Docker builds. Save only the GM password (strong, unique, **12 characters minimum**) in `secrets/gm_password`. On Linux, use `chmod 700 secrets` and `chmod 444 secrets/gm_password` so container UID 10001 can read the mounted file. To mount another host file, set `TABLETOP_GM_PASSWORD_FILE` to its path outside the build context.

If port `18080` is busy, set `TABLETOP_PORT=19080` in the root `.env`. Leave `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS` unset for local play so the origin follows the port.

```sh
docker compose up --build -d
```

Open [http://127.0.0.1:18080/login](http://127.0.0.1:18080/login), adjusting the port if needed. Use `127.0.0.1`, not `localhost`. Save maps before `docker compose down`. Adding `-v` deletes the volumes.

## Play remotely over HTTPS

HTTP is for loopback only. Before starting, set **one exact browser origin** in `.env`, e.g. `TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example`. Include any nonstandard public port, but no path, trailing slash or list. Use that origin for `/login`.

Point your HTTPS reverse proxy at `http://127.0.0.1:18080` (or the chosen port) only after verifying the invite server, not the sandbox, is listening there. Preserve `Host` and `Origin`, set `X-Forwarded-Proto: https` and support WebSocket upgrades.

## Invite and manage players

1. **GM:** Sign in at `/login` with the GM password. Create a tabletop, copy its **Join code** and use **Invite players** to make one link per player. Send each link and code privately.
2. **Player:** Open the single-use link within **24 hours**. Choose a display name other than **GM**, then enter the tabletop join code. Use separate browser profiles to test both roles.

Invitation URLs are **bearer secrets**: anyone with an unused link can claim it. Keep these and tabletop URLs (which contain join codes) out of public chats and logs. Revoke leaked links. Removing a player from **Whitelist** disconnects them and revokes access.

Return in the same browser profile. Each visit renews a 400-day cookie; browsers can clear it sooner. There is no server-side expiry for players. Confirming **Forget this browser** removes that identity. If the cookie is lost, cleared or expired, ask the GM to remove the old browser, send a fresh invitation and share the join code. A name alone won’t restore access.

Use the same public hostname, scheme and port on return visits. Different ports use separate cookie names, but browsers send cookies to other services on the same host. Use separate hostnames for services you don’t trust with the same credentials.

The GM signs in again after 12 hours or a server restart. To rotate the password, replace the secret and recreate the app container. The GM keeps the same tabletops and whitelist.

## Host binary instead of Docker

Use these settings with the binary or run from the project root:

```sh
TABLETOP_AUTH_PROVIDER=invite \
TABLETOP_GM_PASSWORD_FILE="$PWD/secrets/gm_password" \
TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=http://127.0.0.1:18080 \
go run .
```

Set either `TABLETOP_GM_PASSWORD_FILE` (preferred) or `TABLETOP_GM_PASSWORD` directly, not both. The host process listens on `127.0.0.1:18080` for both local play and HTTPS proxy use. Don’t use `-invite-container` or `-dev` on the host.

[Other setup options](../README.md#run-with-docker-compose)
