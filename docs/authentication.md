# Server access and tabletop sessions

- **[Invite-only](setup-invite.md)** (`TABLETOP_AUTH_PROVIDER=invite`): one GM
  signs in with `TABLETOP_GM_PASSWORD_FILE` or `TABLETOP_GM_PASSWORD`. Players
  enter a display name once. No provider, player accounts or passwords are needed.
- **Account-based**: choose [Discord](#discord) or [OpenID Connect](#openid-connect-oidc).
  Players accept an invitation using their account and can then sign in on other devices.
- **[Development](setup-local.md)**: no password, whitelist or fixed roles.

With authentication and WebSocket origin variables unset, `go run .` or `./main`
starts a board without sign-in on `127.0.0.1:18080`. Setting any provider, OAuth,
OIDC, GM password, admin ID or WebSocket origin variable (even to an empty value) selects
authenticated startup. Invalid providers, incomplete configuration or failed
discovery stop startup rather than falling back to the private board.

On the host, invite mode binds to `127.0.0.1:18080`. Provider modes and explicit
[`-dev`](public-hosting.md#explicit-development-mode) listen on **all interfaces**
(`:18080`). Restrict access to the backend. `-dev` bypasses sign-in and the
origin allowlist, not the data or MongoDB settings.

For account-based play, `/login` offers one provider: Discord if omitted, or
OpenID Connect (OIDC) with `TABLETOP_AUTH_PROVIDER=oidc`.
Keycloak can offer several upstream choices behind that single button. Only the
operator configures credentials. For a disposable test without any registrations,
see [authenticated local testing](containers.md#authenticated-local-testing).

## Discord

Register an application in the [Discord Developer Portal](https://discord.com/developers/applications)
with the exact HTTPS callback. Direct login uses `/auth/discord/login`, OAuth2
code exchange and `identify` for ID, name and avatar; no bot, email permission
or Discord server membership is needed. Leave `TABLETOP_AUTH_PROVIDER` unset
or set it to `discord`; omit OIDC settings. Example for a host process:

```sh
export AUTH_CLIENT_ID='your-application-client-id'
export AUTH_CLIENT_SECRET_FILE='/path/to/oauth2_client_secret'
export AUTH_REDIRECT_URL='https://board.example/auth/discord/callback'
export TABLETOP_ADMIN_USER_IDS='your-numeric-discord-user-id'
export TABLETOP_WEBSOCKET_ALLOWED_ORIGINS='https://board.example'
go run .
```

For **either provider**, replace example domains, use one secret source (host
processes may use `AUTH_CLIENT_SECRET` instead of the file), and configure at
least one admin. Use the browser's HTTPS board URL with a path under `/auth/`
ending in `/callback`, without query or fragment. Separately list trusted HTTPS
**board origins**, not issuer or callback URLs, without paths or trailing slashes.
See [origin rules](public-hosting.md#websocket-origins) and [Compose setup](containers.md#start-the-app).

## OpenID Connect (OIDC)

You can use an existing trusted OIDC issuer without setting up Discord or
Keycloak. The [standalone Keycloak broker](containers.md#standalone-keycloak)
is one self-hosted option. For Keycloak, configure the following manually:

1. Create a non-master realm, e.g. `games`. Create an OpenID Connect client
   `tabletop` with **Client authentication** on (confidential, client secret),
   **Standard flow** on, PKCE method **S256**, and `openid profile` available.
   Disable implicit flow, direct grants and service accounts. Set **Valid redirect
   URIs** to just `https://board.example/auth/oidc/callback`, no wildcard.
   Set **Valid post logout redirect URIs** separately to `https://board.example/login`
   (the exact public tableTop origin plus `/login`). Update existing clients too:
   Keycloak's default `+` only allows the login callback, not the login page.
   Copy the client's Credentials secret into the app secret file, not broker.env.
2. Create an enabled test user with a complete profile and password. Verify the
   stable `sub` issued **for this client** using trusted realm tooling (e.g.
   client scope evaluation for that user). Don't assume a console UUID if using
   pairwise subjects or custom mappers. Never upload tokens to a decoder.
3. Check the following URL from the browser and from the app network (use a
   diagnostic container if necessary; the app image has no shell):

   ```sh
   curl -fsS https://auth.example/realms/games/.well-known/openid-configuration
   ```

   `issuer` must match the configured URL and signed tokens exactly, including
   any trailing slash. Use the public realm URL, not the discovery URL, Docker
   service name or internal port. Verify DNS and TLS trust on both sides, browser
   access to authorization, and app access to token, signing-key and advertised
   UserInfo endpoints. Server requests don't follow redirects. Never disable TLS
   verification. Keep separate board and broker hosts to isolate cookies.
4. Set `compose/.env` as below (or export the same variables plus the secret
   file path on the host). Replace the example subject. Start tableTop and test
   a fresh admin login to `/lobby`, `/admin/invites` and `/admin/whitelist`.

```dotenv
TABLETOP_AUTH_PROVIDER=oidc
OIDC_ISSUER_URL=https://auth.example/realms/games
OIDC_DISPLAY_NAME=Keycloak
AUTH_CLIENT_ID=tabletop
AUTH_REDIRECT_URL=https://board.example/auth/oidc/callback
TABLETOP_ADMIN_USER_IDS=10000000-0000-4000-8000-000000000001
TABLETOP_WEBSOCKET_ALLOWED_ORIGINS=https://board.example
```

`OIDC_DISPLAY_NAME` is optional; the default button is **Sign in with OpenID
Connect**. `/auth/oidc/login` uses S256 and a nonce. The token endpoint must
support `client_secret_basic` (preferred, assumed if unspecified) or advertise
`client_secret_post`. tableTop verifies signed ID tokens including issuer,
audience, authorized party, times, nonce, subject and any access-token hash.
Names come from `name`, then `preferred_username`, then advertised UserInfo
with matching subject, finally `sub`. OIDC avatars aren't imported.

Use HTTPS. HTTP issuers are allowed on loopback, or elsewhere only with
`OIDC_ALLOW_HTTP=true` for isolated tests: plaintext risks credential theft.
An HTTPS issuer cannot downgrade endpoints. This flag never relaxes callback
or socket rules; even a loopback HTTP callback won't make normal HTTP browser
sockets work.

### Google, Apple and Microsoft through Keycloak

The [local Keycloak demo](setup-keycloak.md) imports three **disabled**
entries in **Identity providers** from the checked-in
[realm import](../compose/keycloak-realm.json). Keycloak stores the credentials,
not tableTop. The import only initializes new realms; startup never overwrites
saved settings. Add any missing entries manually using the provider types and
aliases below.

Register the exact **Redirect URI** shown in each provider's settings with the
upstream application, e.g. `https://auth.example/realms/games/broker/google/endpoint`.
Enter its credentials, save and enable the provider. Test in a fresh browser
profile and keep a local administrator login available. Leave
**Trust email** and **Store tokens** off. A provider login does not bypass
server admission. Do not expose the local stack to satisfy a callback policy.

| Provider (alias) | Keycloak type | Configuration |
| --- | --- | --- |
| Google (`google`) | Google | Web application OAuth client ID and secret; add the callback as an authorized redirect URI. |
| Microsoft (`microsoft`) | Microsoft | Entra app registration with a Web redirect URI, application (client) ID and secret **value**. Choose the tenant appropriate for the registered account types. |
| Apple (`apple`) | OpenID Connect v1.0 | Services ID as client ID and a signed, expiring Apple client-secret JWT, not the private key. Rotate before expiry. |

Keycloak 26.8.3 has no built-in Apple adapter. The Apple preset uses
[Apple's discovery metadata](https://appleid.apple.com/.well-known/openid-configuration),
`client_secret_post`, signature validation, no UserInfo call and only `openid`.
Users may need to complete their profile. Requesting name or email requires
`form_post` support; verify compatibility before expanding scopes. [Apple web
setup](https://developer.apple.com/help/account/capabilities/configure-sign-in-with-apple-for-the-web/)
requires a registered HTTPS domain, not `auth.localhost`. Use a properly hosted
broker for end-to-end Apple testing.

### Example upstream: Discord through Keycloak

Discord may require a compatible, operator-installed Keycloak identity provider;
none is bundled. Review its security and version compatibility before deploying.
Add it under the realm's **Identity providers**. Register its displayed broker
redirect URI (typically `https://auth.example/realms/games/broker/discord/endpoint`
for alias `discord`) in a separate Discord application. Enter **that** client ID
and secret in Keycloak only. Review first-login and account-linking policies;
don't auto-link unverified email addresses. Keep the **board** callback and
Keycloak client secret unchanged. In a fresh browser, start at tableTop, choose
Discord in Keycloak, complete consent and first login, and verify the expected
realm subject, admission and board access. A realm-local test user does not
verify a real upstream.

## Administrator identities

Direct Discord sign-in and Discord through Keycloak create separate accounts.
Changing the OIDC issuer or subject also creates a new identity. Board ownership,
memberships and preferences do not transfer automatically.

Set `TABLETOP_ADMIN_USER_IDS` to numeric Discord IDs or **raw, case-sensitive
OIDC subjects**, separated by commas or whitespace. Subjects used as admins
cannot contain either delimiter. Never supply internal hashes, upstream IDs for
brokered users, names, email addresses or roles. No provider roles are synced.

The sign-in provider verifies identity. **tableTop controls server access** using
its own [invitations and whitelist](public-hosting.md#server-access-and-invitations).
Only the board creator is GM; neither admin status nor `?gm=true` overrides this.

## Session behavior and storage

**Invite-only:** The GM has a 12-hour session. Players use a persistent HttpOnly,
SameSite=Lax cookie (Secure on HTTPS). Only a hash identifies the browser in
`access.json`. Visits renew the cookie; restarting the server does not sign out
players. [Removing a browser](public-hosting.md#remove-or-readmit-a-player)
disconnects it permanently. New invitations create distinct browser identities.

**Discord and OIDC:** Single-use state binds the callback to the browser. Invitations and return paths
stay out of the provider request; the authorization redirect suppresses the
referrer even on the same origin. Successful login returns to a safe local
`/sessions/` path or `/lobby`. Cancelled, expired, replayed, unverifiable or
uninvited attempts don't create a session. Retry from `/login` or request an
invitation. If saving admission fails, the invitation stays unused. After the
host resolves the storage problem, reopen the same link before it expires.

The browser sends an opaque HttpOnly, SameSite=Lax cookie (Secure on HTTPS)
for requests and sockets. Sessions last 12 hours in memory. Expiry or **Sign
out** revokes the session and closes its sockets. Restart requires sign-in.
With Keycloak, **Sign out** also ends browser SSO and returns to `/login`
without another confirmation. If JavaScript is disabled, submit the **Finish
signing out** form manually. A separate upstream provider may retain its own
session. Signing out at Keycloak directly does not revoke tableTop sessions.

For RP-initiated logout, tableTop retains the verified ID token only in the
in-memory session, not access or refresh tokens. After local revocation the
browser automatically POSTs the ID token hint, public client ID and fixed return
URL to the discovered `end_session_endpoint`. The endpoint must share the issuer
origin and have no query or fragment. Do not log request or response bodies on
these routes. If the provider rejects the logout or is unreachable, local access
is still revoked but SSO may remain active. Discord, providers without a supported
endpoint, and automatic session expiry only end the tableTop session.

**Whitelist membership does not expire.** For provider accounts a session timeout,
sign-out or server restart requires another login, not another invitation. [Removing access](public-hosting.md#remove-or-readmit-a-player)
ends all of that account’s tableTop sessions, including open WebSockets. Old
cookies stay invalid even if the account rejoins. The account can only rejoin
with an invitation issued after removal.

In the [active data directory](containers.md#persistent-data), `access.json`
stores admitted IDs and display names. The ID determines access, not the name.
**Name unavailable** means no name is saved. Discord and OIDC can supply the name
again on sign-in if storage is tight. Invite-only players must have space to save
both the browser ID and name; if the save fails, the link stays unused.

`sessions.json` stores tabletop names, join codes, owners and members,
and `sessions/<join-code>/` holds each game's files. Board URLs and sockets use
`/sessions/<join-code>/`. Nonmembers must join before using the board. Share
codes privately. Save maps before restarting; unsaved live board state resets.

## Delete a tabletop

The tabletop’s creator or a server admin can delete it. **Delete tabletop** in the lobby opens
a confirmation page; confirming permanently removes the session for all members,
its saved maps and unit library, uploaded artwork, and scoped database documents.
Connected players are disconnected. Other tabletops and installed plugins are
retained.

Deletion intent is saved before cleanup begins. If cleanup fails, the owner and admins see
**Retry deletion** in the lobby, including after restarting the server. Pending
tabletops cannot be opened or joined. Retrying finishes cleanup without restoring
partially deleted content.
