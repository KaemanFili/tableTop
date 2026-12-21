#!/bin/bash
# Read Docker secrets without putting their contents in argv or startup logs.
set +x
set -euo pipefail

load_secret() {
    local variable="$1" file="/run/secrets/$2" value
    if [[ ! -r "$file" || ! -s "$file" ]]; then
        printf 'Missing or empty Keycloak secret file: %s\n' "$file" >&2
        exit 1
    fi
    # read retains EOF bytes (unlike command substitution) and detects a NUL.
    if IFS= read -r -d '' value < "$file"; then
        printf 'Invalid NUL byte in Keycloak secret file: %s\n' "$file" >&2
        exit 1
    fi
    # Accept the single final newline written by openssl rand -hex 32.
    value=${value%$'\n'}
    if [[ -z "$value" ]]; then
        printf 'Empty Keycloak secret file: %s\n' "$file" >&2
        exit 1
    fi
    # Keycloak substitutes environment placeholders into raw JSON, without escaping.
    # Host setup uses openssl rand -hex 32; reject other formats before import/logging.
    if [[ ! "$value" =~ ^[0-9a-fA-F]{64}$ ]]; then
        printf 'Keycloak secret must contain exactly 64 hexadecimal characters: %s\n' "$file" >&2
        exit 1
    fi
    export "$variable=$value"
}

load_secret TABLETOP_CLIENT_SECRET keycloak_client_secret
load_secret TABLETOP_ROOT_PASSWORD keycloak_root_password
load_secret TABLETOP_ADMIN_PASSWORD keycloak_admin_password
load_secret TABLETOP_PLAYER_PASSWORD keycloak_player_password
load_secret TABLETOP_GUEST_PASSWORD keycloak_guest_password
load_secret TABLETOP_IDP_MANAGER_PASSWORD keycloak_idp_manager_password

exec /opt/keycloak/bin/kc.sh start-dev --import-realm
