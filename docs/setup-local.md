# Private board without sign-in

Start Docker with Compose v2 and run this from the project root:

```sh
docker compose up --build -d
```

The root `compose.yaml` passes `-dev` to the app inside the container. Docker
publishes its port only on `127.0.0.1` on the host. This is different from
running `go run . -dev` directly, which listens on all host interfaces. For
[local Go development](../README.md#development), use `go run .` with no
authentication or WebSocket origin settings.

Open [GM mode](http://localhost:18080/?gm=true) to edit the board or [player view](http://localhost:18080/) to preview it. Anyone with access can select GM mode. Keep this board private; don’t expose it through a tunnel.

If port `18080` is busy, use `TABLETOP_PORT=19080 docker compose up --build -d` and open `http://localhost:19080/?gm=true` instead.

Save your map before stopping. `docker compose down` keeps your data; `docker compose down -v` deletes it.

[Other setup options](../README.md#run-with-docker-compose)
