# Private dashboard on MariaDB

The hosted API runs with the `mariadb` Spring profile and the existing Keycloak issuer.
The default local stack still uses PostgreSQL and S3. The two migration histories are independent.
Use an empty `hl_core` schema on MariaDB 10.11 with a dedicated user and DDL rights
(including triggers). Never point the API at the identity database. Flyway creates InnoDB
tables with utf8mb4 and binary comparisons even when the host defaults to latin1.
Future schema changes must include migrations for both dialects.

## Render

Use the repository root as Docker context and `services/control-plane/Dockerfile.mariadb`.
Select Free, Singapore, health path `/actuator/health`, and manual deployments.
The entrypoint pins the SSH host key, checks the protocol greeting on a loopback-only
forward and starts Java in UTC. Set these variables in the service environment.

- `HL_SSH_HOST`, `HL_SSH_USER`, `HL_SSH_HOST_KEY` (verified ssh-ed25519 public host key)
  and `HL_SSH_KEY_B64` (base64 private key restricted to forwarding to 127.0.0.1 port 3306).
- `HYPERLOOMS_DATABASE_USER` and `HYPERLOOMS_DATABASE_PASSWORD` for hl_core only.
- `HYPERLOOMS_CONTROL_PLANE_BIND_ADDRESS=0.0.0.0`, `PORT=8080`,
  `HYPERLOOMS_REQUESTER_API_ENABLED=true`, `HYPERLOOMS_PROVIDER_ONBOARDING_ENABLED=true`.
- `HYPERLOOMS_REQUESTER_ISSUER_URI` (HTTPS realm), `HYPERLOOMS_REQUESTER_JWK_SET_URI`
  (issuer plus `/protocol/openid-connect/certs`), `HYPERLOOMS_REQUESTER_AUDIENCE=hyperlooms-api`.
- `SPRINGDOC_API_DOCS_ENABLED=false`, `SPRINGDOC_SWAGGER_UI_ENABLED=false`,
  `JAVA_TOOL_OPTIONS=-Xmx220m -XX:ActiveProcessorCount=2 -XX:TieredStopAtLevel=1`.

Require a healthy database and HTTP 401 on an anonymous GET to `/api/v1/jobs` before
setting `HYPERLOOMS_WEB_API_ORIGIN` to the backend HTTPS origin, without a trailing slash,
on the Next.js server. Restart the preview, sign in and check jobs, recipes, machines
and invitations. Never send SSH or database credentials to the website.

This private preview stores bounded objects inside the database. Each file is at most
8 MiB, and the dashboard limits its JSON input to 32 KiB. Track database usage and
configure backups. Optional staging cleanup removes only terminal jobs’ old staging data.
Verified inputs and results persist. V2 seeds one pinned DirectML test recipe and enables
signed presence for paired PCs. V3 supports a [one-job Windows trial](hosted-windows-job.md)
with a reviewed adapter and local consent. V4 adds the hosted-only [Intel UHD 620 sample](hosted-windows-job.md#intel-uhd-620-trial).
V5 updates its digest for agent `0.8.1-private`. Execution defaults to disabled. Neither pairing
nor recipe registration authorizes a job. The LAN helper and mTLS port remain private.

## Test locally

Use an isolated disposable MariaDB 10.11 container with port 3306 mapped only to
127.0.0.1 port 23316 and an empty hl_core. Set the two database credentials above and
`HYPERLOOMS_DATABASE_URL=jdbc:mariadb://127.0.0.1:23316/hl_core`. From services/control-plane
run `./gradlew integrationTest --tests '*MariaDbPreviewIntegrationTest'`. Check the report
for zero skips. Do not run these tests on a forwarded hosting connection.
