# Keycloak on Render with cPanel MariaDB

Use **render.mariadb.yaml** as an alternative to the PostgreSQL identity Blueprint.
It requests one free web service. Leave the previous database plan unapplied.
Keep Airo unpublished during setup. Spring Boot still needs PostgreSQL. Do not
point the API at either MariaDB database.

## Local regression

From the repository root, use Docker and Python with requests installed.

```sh
docker build --build-arg KC_DB=mariadb -f infrastructure/identity/hosted/Dockerfile -t hl-auth-maria:test infrastructure/identity
docker build -t hl-sshd:test - < infrastructure/identity/hosted/test-sshd.Dockerfile
python infrastructure/identity/hosted/smoke.py
```

In PowerShell use `Get-Content -Raw infrastructure/identity/hosted/test-sshd.Dockerfile | docker build -t hl-sshd:test -` for the second command.
The test starts disposable MariaDB, SSH and Keycloak containers. MariaDB listens
on loopback only with native TLS disabled. The test stops the JVM after first
startup, verifies automatic startup with the saved realm, restarts SSH and exercises
the branded authorization page, account creation via the local admin API, login,
PKCE exchange, audience and scopes. Only the local auth port is published.
Use a trusted local Docker daemon. Never use real credentials in this test.

## Prepare a dedicated SSH key

1. Verify the hosting server's ED25519 key fingerprint independently with the host.
   The helper reuses the key pinned in the Windows OpenSSH known_hosts file.
2. Run `./scripts/prepare-auth-tunnel.ps1 -Server YOUR_HOST` from PowerShell.
   It creates a separate Ed25519 key in your user .ssh directory on first use.
3. In cPanel File Manager enable hidden files and open the home directory.
   Append only the one line beginning with `restrict,` to `.ssh/authorized_keys`.
   Preserve existing lines. Use permissions 700 for the directory and 600 for
   the file. Never upload the private key to cPanel. Do not add the bare public
   key a second time. If the host rejects these options, stop and check with support.
   The forced command blocks shells. The destination restriction limits local
   forwarding to 127.0.0.1:3306. Ask the host to allow only local forwarding and
   disable remote forwarding for this key. Keep Remote MySQL closed.
4. Verify the restricted key from Windows using your own cPanel login and host.
   `ssh -i "$HOME/.ssh/hyperlooms-auth" -o IdentitiesOnly=yes -o BatchMode=yes -o StrictHostKeyChecking=yes -o ExitOnForwardFailure=yes -N -L 127.0.0.1:13306:127.0.0.1:3306 USER@HOST`
   An idle SSH window alone proves very little. In a second terminal use a
   MariaDB client to check the exact prefixed user and database via the tunnel.
   `mariadb --protocol=tcp --host=127.0.0.1 --port=13306 --user=FULL_USER --password FULL_DATABASE -e "SELECT DATABASE(), VERSION()"`
   Enter the database password only at the prompt. Close the tunnel with Ctrl+C.

## Service settings

Use the Render dashboard to enter the manual environment values privately.
The only Docker build argument declared by this app is KC_DB. It must be
`mariadb` at build time. Retain the generated bootstrap credentials until a
permanent MFA-protected administrator has been tested.

| Setting | Value |
|---|---|
| HL_SSH_HOST | Verified cPanel host or IP, port 22 |
| HL_SSH_USER | cPanel SSH username |
| HL_SSH_HOST_KEY | The helper's ssh-ed25519 host key including its type |
| HL_SSH_KEY_B64 | Base64 of the dedicated private key, treated as a secret |
| KC_DB_URL_DATABASE | Full prefixed name of the empty hl_auth database |
| KC_DB_USERNAME | Full prefixed username for hl_auth only |
| KC_DB_PASSWORD | That user's database password |

To copy the private value directly into the Render secret field on a trusted
Windows PC with clipboard sync and history disabled, use
`[Convert]::ToBase64String([IO.File]::ReadAllBytes("$HOME/.ssh/hyperlooms-auth")) | Set-Clipboard`.
Clear the clipboard immediately with `Set-Clipboard -Value ''`.
Never send the private value via chat or commit it. Revoke this key by removing
its specific line from authorized_keys and rotating the Render secret.

The supervisor checks a MariaDB greeting through a host-key-pinned loopback
forward before launching Keycloak. It retries dropped SSH connections with
bounded backoff and exits after repeated failures. Prior pooled connections
are checked before reuse. The pool lifetime defaults to 45 seconds for a
60-second host idle timeout. Keycloak requests a 300-second session timeout
via JDBC because initial import can hold a migration connection for longer
than a minute. This does not change any global database settings.
A request in flight may still fail during
an outage. If Keycloak exits, the supervisor checks the tunnel again and
restarts Keycloak up to twice with backoff. It never clears schema locks or
deletes data. Check with the host if SSH sessions keep getting terminated.
First startup creates tables in hl_auth. Verify service logs, OIDC discovery
and a real sign-in before announcing availability. Confirm that the host permits
persistent SSH forwarding from Render. Follow the [hosted guide](hosted-backend.md)
for administrator setup, mail delivery and the exact website callback.

## Check the cPanel database character set

In phpMyAdmin select the dedicated auth database and run these read-only checks.

```sql
SELECT DATABASE(), @@character_set_database, @@collation_database;
SELECT TABLE_COLLATION, COUNT(*) AS tables_count
FROM information_schema.TABLES
WHERE TABLE_SCHEMA = DATABASE() AND TABLE_TYPE = 'BASE TABLE'
GROUP BY TABLE_COLLATION;
```

For a new empty database select utf8mb4_unicode_ci under Operations before
starting Keycloak. Changing the database default does not convert existing
tables. For a populated latin1 schema, back up first and schedule a reviewed
migration with writes stopped. Avoid bulk conversions on live Keycloak tables
with foreign keys. An alternative for an unused preview is a fresh empty
utf8mb4 database, keeping the original intact until sign-in is verified.
