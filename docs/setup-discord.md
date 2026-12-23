# Set up Discord sign-in

[`compose.discord.yaml`](../compose.discord.yaml) starts tableTop and a private MongoDB instance. For the deployment managed by the backup and restore scripts, see the [production container guide](containers.md#start-the-app).

## Configure HTTPS and Discord

1. Configure your HTTPS proxy or tunnel to forward to `http://127.0.0.1:18080` on the Docker host. **Keep forwarding disabled until Discord sign-in is running.** The private board uses the same port by default. Enable WebSocket upgrades, preserve the public `Host` and browser `Origin`, and set `X-Forwarded-Proto: https`. See [public hosting](public-hosting.md) for details.
2. Create an application in the [Discord Developer Portal](https://discord.com/developers/applications). Under **OAuth2 → Redirects**, register `https://board.example/auth/discord/callback`, replacing `board.example` with your public hostname.
3. Create `.env` in the project root. Replace the example values below. Use your numeric Discord **user** ID for the admin (enable Developer Mode, then **Copy User ID**).

   ```dotenv
   DISCORD_CLIENT_ID=your_application_id
   DISCORD_ADMIN_USER_IDS=your_discord_user_id
   AUTH_REDIRECT_URL=https://board.example/auth/discord/callback
   TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example
   ```

   The redirect must exactly match the URL registered with Discord. The origin has no path or trailing slash. If port `18080` is busy, set `TABLETOP_PORT=19080` and change the proxy target, not the public URLs. All root Compose files read the same `.env`.

4. Create a private `secrets` folder in the project root. Save only the OAuth2 client secret in `secrets/discord_client_secret`, without quotes or a file extension. On Linux, run `chmod 700 secrets` and `chmod 444 secrets/discord_client_secret` so the container can read the mounted file. Never commit or share it.

## Start and sign in

Run from the project root with Docker Compose v2:

```sh
docker compose -f compose.discord.yaml up --build -d
```

Verify that `/login` on the local backend shows the Discord sign-in page, then enable forwarding. Open your public HTTPS URL at `/login` and sign in as the admin.

Use **Invite players** and **Whitelist** in the lobby to [manage server access](public-hosting.md#server-access-and-invitations). Removing a player from tableTop doesn’t change their Discord account or Discord server membership.

Save live maps before stopping. `docker compose -f compose.discord.yaml down` keeps the app and database volumes; adding `-v` deletes them.

[Other setup options](../README.md#run-with-docker-compose)
