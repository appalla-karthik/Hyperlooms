#!/bin/bash
# One fixed loopback forward. A successful bind alone doesn't prove DB access.
set -euo pipefail
umask 077
export KC_HOSTNAME="${KC_HOSTNAME:-${RENDER_EXTERNAL_URL:?Missing HTTPS origin}}"
: "${HL_SSH_HOST:?}" "${HL_SSH_USER:?}" "${HL_SSH_KEY_B64:?}" "${HL_SSH_HOST_KEY:?}"
: "${KC_DB_USERNAME:?}" "${KC_DB_PASSWORD:?}" "${KC_DB_URL_DATABASE:?}"
[[ $KC_DB == mariadb && $KC_HOSTNAME == https://* &&
   $HL_SSH_HOST =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*$ &&
   $HL_SSH_USER =~ ^[a-zA-Z0-9_-]+$ &&
   $HL_SSH_HOST_KEY =~ ^ssh-ed25519\ [A-Za-z0-9+/=]+$ &&
   $KC_DB_URL_DATABASE =~ ^[a-zA-Z0-9_]+$ ]] || {
    echo 'Invalid MariaDB tunnel configuration' >&2
    exit 1
}
export KC_DB_URL="jdbc:mariadb://127.0.0.1:13306/$KC_DB_URL_DATABASE"
dir=$(mktemp -d)
tunnel=
server=
cleanup() {
    trap - TERM INT
    for pid in "$server" "$tunnel"; do
        if [[ -n $pid ]]; then kill "$pid" 2>/dev/null || true; fi
    done
    rm -f "$dir/key" "$dir/hosts"
    rmdir "$dir"
    wait || true
}
trap cleanup EXIT
trap 'exit 0' TERM INT
printf '%s' "$HL_SSH_KEY_B64" | base64 -d > "$dir/key"
unset HL_SSH_KEY_B64
printf 'hl-database %s\n' "$HL_SSH_HOST_KEY" > "$dir/hosts"

start_tunnel() {
    env -i PATH=/usr/bin:/bin /opt/ssh/loader --library-path /opt/ssh /opt/ssh/ssh \
        -F /dev/null -N -T -o BatchMode=yes -o IdentitiesOnly=yes \
        -i "$dir/key" -o HostKeyAlias=hl-database -o HostKeyAlgorithms=ssh-ed25519 \
        -o StrictHostKeyChecking=yes -o UserKnownHostsFile="$dir/hosts" \
        -o GlobalKnownHostsFile=/dev/null -o UpdateHostKeys=no \
        -o ExitOnForwardFailure=yes -o ConnectTimeout=10 \
        -o ServerAliveInterval=15 -o ServerAliveCountMax=3 \
        -L 127.0.0.1:13306:127.0.0.1:3306 -l "$HL_SSH_USER" "$HL_SSH_HOST" &
    tunnel=$!
}
ready() {
    # Protocol 10 greeting at byte 5, as opposed to an SSH channel refusal.
    timeout 5 bash -c 'exec 3<>/dev/tcp/127.0.0.1/13306
        [[ $(od -An -tu1 -j4 -N1 <&3) -eq 10 ]]' 2>/dev/null
}
attempt=0
while (( attempt < 5 )); do
    attempt=$((attempt + 1))
    start_tunnel
    for check in {1..15}; do
        kill -0 "$tunnel" 2>/dev/null || break
        if ready; then
            echo 'MariaDB greeting received via SSH'
            if [[ -z $server ]]; then
                /opt/keycloak/bin/kc.sh start --optimized --import-realm &
                server=$!
            fi
            connected=$SECONDS
            wait -n -p finished "$server" "$tunnel" || true
            if (( SECONDS - connected >= 60 )); then attempt=1; fi
            if [[ $finished == "$server" ]]; then
                server=
                echo 'Keycloak exited' >&2
                exit 1
            fi
            tunnel=
            break
        fi
        sleep 1
    done
    if [[ -n $tunnel ]]; then
        kill "$tunnel" 2>/dev/null || true
        wait "$tunnel" || true
        tunnel=
    fi
    echo "SSH database connection unavailable (attempt $attempt/5)" >&2
    sleep "$((attempt * 2))"
done
exit 1
