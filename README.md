# tableTop

A browser-based virtual tabletop for playing RPGs together. Share maps, move
tokens, draw on the board, roll dice and reveal fog of war in real time.

## Run with Docker Compose

For a private board without sign-in, run this from the project root:

```sh
docker compose up --build -d
```

Open [GM mode](http://127.0.0.1:18080/?gm=true) or [player view](http://127.0.0.1:18080/).
Anyone with access can select GM mode. Keep this setup private.

Use **Save Map** before `docker compose down`. Saved maps and libraries persist.
Upgrading? [Keep the plugin releases your existing tables use](docs/plugins.md#installation-and-retention).

For other setups, see [local options](docs/setup-local.md), [Discord sign-in](docs/setup-discord.md),
[local Keycloak](docs/setup-keycloak.md) or [production hosting](docs/containers.md#start-the-app).

## Playing

The private board uses **Built-in**. With sign-in, choose a plugin when you
create a tabletop, then share the join code with your players.

- [D&D 5e Monsters](plugins/dnd-5e/README.md) — 3,617 monster entries.
- [Daggerheart](plugins/daggerheart/README.md) — class tokens, tiered NPCs and Duality Dice.
- [Pathfinder 2e Remaster](plugins/pathfinder-2e/README.md) — class tokens, creatures and conditions.

See the [board guide](docs/playing.md) for controls and [content plugins](docs/plugins.md)
for rosters, optional catalogs and installation.

## Development

Run `go run .` from the project root with Go 1.27.1 or newer. Leave authentication
and WebSocket origin settings unset for a private board on `127.0.0.1:18080`.

On the host, [`-dev`](docs/public-hosting.md#explicit-development-mode) disables
sign-in and listens on **all interfaces**. The local Docker setup uses it inside
the container but publishes the port only on host loopback.

[Build and test](docs/architecture.md#build-and-test) · [Architecture](docs/architecture.md) · [Code walkthrough](docs/learning-guide.md) · [Backups](docs/public-hosting.md#backups-and-restore)

## Support the project

Enjoying tableTop? You can [sponsor me on GitHub](https://github.com/sponsors/KaemanFili) to support continued development.

## License

[MIT](LICENSE). Third-party components retain their own licenses.
