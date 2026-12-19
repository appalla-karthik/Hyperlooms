#!/bin/bash
# One fixed loopback forward. A successful bind alone doesn't prove DB access.
set -euo pipefail
umask 077
if [[ ${1:-} == --control-plane ]]; then
    : "${HYPERLOOMS_DATABASE_USER:?}" "${HYPERLOOMS_DATABASE_PASSWORD:?}"
    export HYPERLOOMS_DATABASE_URL="jdbc:mariadb://127.0.0.1:13306/hl_core?connectTimeout=5000&socketTimeout=30000"
    export SPRING_PROFILES_ACTIVE=mariadb
    export HYPERLOOMS_CONTROL_PLANE_PORT="${PORT:-8080}"
    app=(java -Duser.timezone=UTC -jar /app/control-plane.jar)
else
    app=(/opt/keycloak/bin/kc.sh start --optimized --import-realm)
    export KC_HOSTNAME="${KC_HOSTNAME:-${RENDER_EXTERNAL_URL:?Missing HTTPS origin}}"
    : "${KC_DB_USERNAME:?}" "${KC_DB_PASSWORD:?}" "${KC_DB_URL_DATABASE:?}"
    [[ $KC_DB == mariadb && $KC_HOSTNAME == https://* &&
       $KC_DB_URL_DATABASE =~ ^[a-zA-Z0-9_]+$ ]] || {
        echo 'Invalid MariaDB tunnel configuration' >&2
        exit 1
    }
    # Bootstrap can hold the migration lock connection idle for over 60s.
    # Extend only this client's session, never the shared server's global timeout.
    export KC_DB_URL="jdbc:mariadb://127.0.0.1:13306/$KC_DB_URL_DATABASE?sessionVariables=wait_timeout=300"
    # The shared host expires idle sessions after 60s. Keep validation on borrow too.
    export KC_DB_POOL_MAX_LIFETIME="${KC_DB_POOL_MAX_LIFETIME:-45s}"
fi
: "${HL_SSH_HOST:?}" "${HL_SSH_USER:?}" "${HL_SSH_KEY_B64:?}" "${HL_SSH_HOST_KEY:?}"
[[ $HL_SSH_HOST =~ ^[a-zA-Z0-9][a-zA-Z0-9.-]*$ &&
   $HL_SSH_USER =~ ^[a-zA-Z0-9_-]+$ &&
   $HL_SSH_HOST_KEY =~ ^ssh-ed25519\ [A-Za-z0-9+/=]+$ ]] || {
    echo 'Invalid SSH tunnel configuration' >&2
    exit 1
}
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
        -o ServerAliveInterval=10 -o ServerAliveCountMax=3 \
        -L 127.0.0.1:13306:127.0.0.1:3306 -l "$HL_SSH_USER" "$HL_SSH_HOST" &
    tunnel=$!
}
ready() {
    # Protocol 10 greeting at byte 5, as opposed to an SSH channel refusal.
    timeout 5 bash -c 'exec 3<>/dev/tcp/127.0.0.1/13306
        [[ $(od -An -tu1 -j4 -N1 <&3) -eq 10 ]]' 2>/dev/null
}
attempt=0
restarts=0
while (( attempt < 5 )); do
    attempt=$((attempt + 1))
    start_tunnel
    for check in {1..15}; do
        kill -0 "$tunnel" 2>/dev/null || break
        if ready; then
            echo 'MariaDB greeting received via SSH'
            connected=$SECONDS
            while kill -0 "$tunnel" 2>/dev/null; do
                if [[ -z $server ]]; then
                    "${app[@]}" &
                    server=$!
                    started=$SECONDS
                fi
                # Let a healthy JVM survive an SSH reconnect. An interrupted
                # bootstrap can instead exit after SSH has already recovered.
                # Bash wait -n skips children already reaped during backoff.
                finished=$server
                if kill -0 "$server" 2>/dev/null; then
                    wait -n -p finished "$server" "$tunnel" || true
                fi
                if [[ ${finished:-} == "$tunnel" ]]; then
                    tunnel=
                    break
                fi
                server=
                if (( SECONDS - started >= 600 )); then restarts=0; fi
                if (( restarts >= 2 )); then
                    echo 'Application restart limit reached' >&2
                    exit 1
                fi
                restarts=$((restarts + 1))
                echo "Application exited. Rechecking database before restart $restarts/2" >&2
                sleep "$((restarts * 5))"
                ready || break
            done
            if (( SECONDS - connected >= 120 )); then attempt=1; fi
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
