# Local OIDC identity provider

For the hosted realm on Render Free, see [verification and recovery over HTTPS](hosted/mail/README.md).

The optional `identity-provider` Compose profile runs a real Keycloak 26.8.2 issuer on **127.0.0.1:8180 only**. It imports a local-development realm with a public OIDC client, PKCE S256, an explicit `hyperlooms-api` access-token audience, and `jobs:read` / `jobs:write` scopes. Local self-registration is enabled. There are no committed user accounts or client secrets. The direct password grant exists only to automate a loopback smoke test. Do not expose this `start-dev` instance or its example admin password to a network.

Start the identity service:

```powershell
docker compose -f infrastructure/compose/compose.yaml --profile identity up -d identity-provider
```

## Accounts and recovery

Start the [local workspace](../../docs/development/local-workspace.md) and use [Get started](http://localhost:3000/auth/login?mode=signup) to submit a username, email and name. Open the verification link in the same browser to set a password of at least 12 characters. Existing users with unverified addresses must also confirm their email. [Sign in](http://localhost:3000/auth/login) accepts username or email. Keycloak hosts the branded forms and returns the browser to the console via OIDC. Signing out clears the app session and posts a logout request to Keycloak. If discovery fails, the app still signs out locally. Starting sign-in again requests fresh authentication.

**Existing development volumes** retain their realm settings. After starting the updated Compose services, run this once to apply the local login theme, registration, password policy, logout redirect and reset mail settings while retaining users and client IDs. It enables email verification and preserves an existing SMTP service.

```powershell
docker compose -f infrastructure/compose/compose.yaml --profile identity exec -T identity-provider bash /opt/keycloak/configure-local-accounts.sh
```

By default verification and **Forgot password?** messages stay in [local Mailpit](http://127.0.0.1:8025). The shared inbox contains sensitive links. Use disposable test identities on a trusted machine only. Follow [account setup](../../docs/development/account-setup.md) to configure real SMTP delivery, Google and GitHub. Buttons appear only for configured providers.

## Automated checks

For a local smoke, set the admin password in your shell (matching your private `.env`, never in a committed file), then run:

```powershell
$env:HYPERLOOMS_IDENTITY_ADMIN_PASSWORD = 'your-local-admin-password'
py infrastructure/identity/smoke.py
```

The smoke creates a short-lived local user with a random password, obtains a real Keycloak access token, checks issuer/audience/subject/scopes, and deletes the user in a `finally` block. It does not print credentials or token bytes. An optional `--api-base http://localhost:8080` also expects Spring to return `401` without a token and `404` for an authenticated read of a nonexistent job. Keycloak's imported realm is not re-imported over an existing realm; changing the JSON does not update an existing local volume automatically.

With the full workspace running and Playwright installed, exercise signup, mandatory email verification, authenticated workspace access, sign out, password reset through Mailpit and mobile sign-in. The smoke requires Mailpit and removes its test users and messages. The broker test checks outbound redirects in an isolated realm without external consent.

```powershell
$env:HYPERLOOMS_SMOKE_ACCOUNTS = 'true'
py infrastructure/identity/smoke.py --api-base http://localhost:8080 --browser-base http://localhost:3000
py infrastructure/identity/broker_smoke.py
```

To run the control plane against this local issuer, set these values in the shell alongside the existing PostgreSQL/S3 settings:

```text
HYPERLOOMS_REQUESTER_API_ENABLED=true
HYPERLOOMS_REQUESTER_ISSUER_URI=http://localhost:8180/realms/hyperlooms-dev
HYPERLOOMS_REQUESTER_JWK_SET_URI=http://localhost:8180/realms/hyperlooms-dev/protocol/openid-connect/certs
HYPERLOOMS_REQUESTER_AUDIENCE=hyperlooms-api
HYPERLOOMS_REQUESTER_ALLOW_INSECURE_LOCAL_ISSUER=true
```

The insecure-issuer flag only accepts literal `localhost` or `127.0.0.1` HTTP endpoints. It is false by default and must never be used outside local development. For production, configure an operator-managed OIDC deployment with HTTPS, a durable database, secure admin bootstrap, backups, MFA/SSO policy, client registration, and controlled user lifecycle. The control plane already accepts an external HTTPS issuer/JWKS and continues to enforce JWT signature, issuer, audience, expiry, and scopes. Keep this Compose profile local.

Keycloak's [container/import guidance](https://www.keycloak.org/server/containers) and [audience mapper reference](https://www.keycloak.org/admin-api/protocol-mappers) inform this local profile. Keycloak explicitly says `start-dev` is unsuitable for production.
