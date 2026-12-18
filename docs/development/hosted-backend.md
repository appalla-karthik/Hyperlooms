# Hosted sign-in and dashboard preview

The GoDaddy Node application handles browser sessions. Keycloak handles login. The
Spring Boot API serves jobs and machines. Deploy the identity service first so a
missing storage account doesn't prevent testing login. These Blueprints are for a
private preview on one instance per service.

## Before publishing

1. Publish the web application at `https://hyperlooms.adrsk.com`. Check that its
   certificate is trusted in a clean browser. Start the sign-in flow from this
   exact origin. A preview URL cannot share the login cookie with this origin.
2. Set the following server-side values in the web host and restart the application.
   Keep the existing random session key private. Never prefix these with `NEXT_PUBLIC_`.

| Web setting | Value |
|---|---|
| HYPERLOOMS_WEB_ORIGIN | https://hyperlooms.adrsk.com |
| HYPERLOOMS_WEB_OIDC_ISSUER | Stage 1 service HTTPS URL followed by `/realms/hyperlooms` |
| HYPERLOOMS_WEB_OIDC_CLIENT_ID | hyperlooms-web |
| HYPERLOOMS_WEB_API_ORIGIN | Stage 2 service HTTPS URL, no trailing slash. Keep the reserved `https://api.hyperlooms.adrsk.com` value until then. |
| HYPERLOOMS_WEB_SESSION_KEY | A unique, random 32-byte key encoded as Base64 |

3. Review the Render plan and region before syncing. Validate each file with
   `render blueprints validate render.yaml` and `render blueprints validate render.api.yaml`.
   Disable Blueprint auto-sync. Both service deploy triggers are manual.

## 1. Deploy sign-in

- Select the root `render.yaml` from the main branch. It requests one free web
  service and one free Postgres database with external access blocked. A workspace
  can have only one free database. [Free databases expire after 30 days](https://render.com/docs/free).
  Use a durable database with backups before onboarding real users.
- Use the assigned Render HTTPS URL for auth. No new DNS record is required.
  The container uses Render's `RENDER_EXTERNAL_URL`. For a different host,
  explicitly set `KC_HOSTNAME` to its verified HTTPS origin.
- Open `/realms/hyperlooms/.well-known/openid-configuration` on the auth service.
  Copy the exact issuer into the web host. Allow for a cold start after idle.
  The image expects TLS termination at a trusted proxy that overwrites forwarded
  headers. Never expose its HTTP port directly.
- Visit `/admin/` on the auth service. Retrieve both generated
  bootstrap credentials in the Render service environment. Set up a named admin
  with MFA, verify access, delete the temporary admin in the master realm and
  remove both bootstrap variables from the service and Blueprint before resyncing.
- In the **hyperlooms** realm create a private test user with a verified address
  you control and a password. Use the public site’s sign-in link. Check the
  callback returns to `/console` and sign out again. An API error is expected
  until stage 2. The local dev user and test inbox are absent.
- Configure a real SMTP sender in Realm settings → Email. Use TLS, send a test
  and verify delivery before enabling registration and password reset in
  Realm settings → Login. Keep email verification enabled. Render free web
  services block outbound SMTP ports 25, 465 and 587. Use a supported TLS
  submission port permitted by both services or a suitable hosting plan.
  Configure Google and GitHub separately using the redirect URIs shown by
  Keycloak. Store secrets only in the provider admin interface.

Startup import skips an existing realm. Make subsequent identity changes in the
admin console or via a reviewed migration. Rebuilding the image updates the theme.

## 2. Deploy dashboard data

Use the separate Blueprint path `render.api.yaml` after provisioning a dedicated
PostgreSQL database and private object storage. Supply all manual variables in
Render. Do not reuse the identity credentials.

- `HYPERLOOMS_DATABASE_URL` is a JDBC address such as
  `jdbc:postgresql://db.example.com:5432/hyperlooms?sslmode=verify-full`.
  Configure the provider's trusted CA as needed. Set `HYPERLOOMS_DATABASE_USER`
  and `HYPERLOOMS_DATABASE_PASSWORD` for a role allowed to run Flyway on the
  application's own database.
- Set `HYPERLOOMS_ARTIFACT_BUCKET`, `HYPERLOOMS_S3_REGION`,
  `HYPERLOOMS_S3_ENDPOINT` (HTTPS), `HYPERLOOMS_S3_ACCESS_KEY` and
  `HYPERLOOMS_S3_SECRET_KEY`. Scope credentials to this private bucket. Set
  `HYPERLOOMS_S3_PATH_STYLE=true` only if required by the storage provider.
- Set `HYPERLOOMS_REQUESTER_ISSUER_URI` and `HYPERLOOMS_REQUESTER_JWK_SET_URI`
  to the exact `issuer` and `jwks_uri` in the stage 1 discovery document.
- Set the API origin on the web host to the assigned API service HTTPS URL
  and restart the website. Check `/actuator/health` reports UP and
  unauthenticated `/api/v1/jobs` returns 401. Sign in and check jobs and
  machines load. Test storage separately before accepting uploads. A healthy
  process does not prove a bucket is writable.

The scheduler, provider onboarding, LAN pairing, gRPC and execution remain
disabled. This deployment alone does not enable remote GPU jobs.
