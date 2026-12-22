# Run tableTop locally with Keycloak

Run these commands from the project root with Docker Compose v2. This demo
publishes only on loopback and uses Keycloak `start-dev` and Caddy’s local CA.
Don’t publish it. For public hosting, use a [production broker](containers.md#standalone-keycloak)
and the [production app](containers.md#start-the-app) instead.

**Choose a stable port before the first run.** Keycloak registers callback URLs
when it imports the realm. To use a port other than `8443`, set `TABLETOP_PORT`
(for example, `TABLETOP_PORT=9443`) in the project root’s `.env` file and use
that port in both URLs below. All three root Compose files read that `.env`.
Avoid `18080`: Caddy shares the app’s network namespace, where the app already
listens on that port.

## 1. Create six secret files

Give `secrets/keycloak_client_secret` and each of the five password files below
a different random 64-character hexadecimal value. On Linux or macOS, use
OpenSSL to create any missing files:

```sh
mkdir -p secrets
chmod 700 secrets
(
  umask 077
  for name in client_secret root_password admin_password player_password guest_password idp_manager_password; do
    file="secrets/keycloak_$name"
    if [ ! -e "$file" ]; then openssl rand -hex 32 > "$file" || exit 1; fi
    chmod 444 "$file"
  done
)
```

| Username | Initial password file | Access |
| --- | --- | --- |
| `admin` | `secrets/keycloak_admin_password` | Administers tableTop |
| `root` | `secrets/keycloak_root_password` | Administers tableTop and Keycloak’s `tabletop` realm |
| `player` | `secrets/keycloak_player_password` | Requires an invitation and board code |
| `guest` | `secrets/keycloak_guest_password` | Requires an invitation and board code |
| `idp-manager` | `secrets/keycloak_idp_manager_password` | Configures [social sign-in](authentication.md#google-apple-and-microsoft-through-keycloak) |

Keep all six files private and available on restart. After the first startup,
change passwords in Keycloak, not in the files.

## 2. Start the stack and copy Caddy’s public CA certificate

```sh
docker compose -f compose.keycloak.yaml up --build -d
docker compose -f compose.keycloak.yaml cp proxy:/data/caddy/pki/authorities/local/root.crt ./secrets/keycloak-ca.crt
```

## 3. Trust the certificate and sign in

Create a dedicated Firefox profile at `about:profiles`. In that profile, go to
**Settings → Privacy & Security → Certificates → View Certificates → Authorities → Import**.
Select only `secrets/keycloak-ca.crt` and trust it to identify websites. Don’t
install it system-wide or bypass certificate warnings. Use a separate profile
for each local SSO stack.

- Open [tableTop](https://tabletop.localhost:8443/login) and sign in as `admin`
  with the password from `secrets/keycloak_admin_password`.
- For realm administration, open the [Keycloak Admin Console](https://auth.localhost:8443/admin/tabletop/console/)
  and sign in as `root`.

## Stop without losing data

Save live maps first, then stop the stack and keep its volumes:

```sh
docker compose -f compose.keycloak.yaml down
```

**`down -v` deletes the saved data.**
