# tableTop

tableTop is a self-hosted virtual tabletop for role-playing games. Play together
in your browser with shared maps, movable tokens, drawing tools, dice and fog of war.

## Run with Docker Compose

- **[Invite-only server](docs/setup-invite.md) (default)** — One GM signs in with a password.
  Players join by link and choose a display name. No player accounts required.
- **Account-based server** — Invited players sign in with [Discord](docs/setup-discord.md),
  [self-hosted Keycloak](docs/setup-keycloak.md) or another
  [OpenID Connect provider](docs/authentication.md#openid-connect-oidc).
- **[Development sandbox](#try-the-development-sandbox)** — Anyone with access
  can switch between GM and player on a single local board.

## Invite-only play

Save the [GM password](docs/setup-invite.md) in `secrets/gm_password` (at least
12 characters). From the project root, run:

```sh
docker compose up --build -d
```

1. The GM [signs in](http://127.0.0.1:18080/login), creates a tabletop and
   selects **Invite players**.
2. Each player opens a single-use link within **24 hours**, enters a display
   name and joins the tabletop with the GM’s **Join code**.
3. Players return in the same browser without signing in. The GM can revoke
   access from the **Whitelist**. A new browser needs a new invitation.

## Try the development sandbox

```sh
docker compose -f compose.dev.yaml up --build -d
```

Open [GM mode](http://127.0.0.1:18080/?gm=true) or [player view](http://127.0.0.1:18080/).
This starts one **Built-in** board on host loopback. Anyone who can reach it
can select GM mode. **Don’t expose it publicly.**

Use **Save Map** before `docker compose -f compose.dev.yaml down`.
See the [sandbox guide](docs/setup-local.md) to choose a different port.

## Playing

Choose **Built-in** or a game plugin when creating a tabletop:

- [D&D 5e Monsters](plugins/dnd-5e/README.md) — 3,617 monster entries.
- [Daggerheart](plugins/daggerheart/README.md) — class tokens, tiered NPCs and Duality Dice.
- [Pathfinder 2e Remaster](plugins/pathfinder-2e/README.md) — class tokens, creatures and conditions.

See the [board guide](docs/playing.md) for controls and the [plugin guide](docs/plugins.md)
for rosters, optional catalogs and installation.

## Development

Run `go run .` from the project root with Go 1.27.1 or newer. Leave authentication
and WebSocket origin settings unset for a private board on `127.0.0.1:18080`.

On the host, [`-dev`](docs/public-hosting.md#explicit-development-mode) disables
sign-in and listens on **all interfaces**. The sandbox’s `compose.dev.yaml` uses it
inside the container but publishes the port only on host loopback.

[Build and test](docs/architecture.md#build-and-test) · [Architecture](docs/architecture.md) · [Code walkthrough](docs/learning-guide.md) · [Backups](docs/public-hosting.md#backups-and-restore)

## Support the project

Enjoying tableTop? You can [sponsor me on GitHub](https://github.com/sponsors/KaemanFili) to support continued development.

## License

[MIT](LICENSE). Third-party components retain their own licenses.
