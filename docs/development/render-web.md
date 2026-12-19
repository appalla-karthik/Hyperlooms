# Hyperlooms web on Render

Use **New → Blueprint** with the repository root, branch `main` and path
`render.web.yaml`. Check the preview lists only one Free Singapore Node web
service. The default `render.yaml` provisions different resources.

This deploys the Next.js server and browser assets. The API and issuer URLs
in the Blueprint are trusted destinations for this deployment. Check both
before syncing a fork. Render generates an independent 32-byte session key.
Keep it stable across deploys. No database, SSH, email or social provider
credentials belong in this service.

## Connect the generated address

Copy the HTTPS service origin (no trailing slash) from Render. In Keycloak,
open the **hyperlooms** realm and the **hyperlooms-web** client. Keep any
existing trusted entries and add the following exact values, then save.

| Client setting | Value |
| --- | --- |
| Valid redirect URIs | `<origin>/auth/callback` |
| Valid post logout redirect URIs | `<origin>/console` |
| Web origins | `<origin>` |

The startup script defaults to Render's external URL. For a custom domain,
verify HTTPS first, add the corresponding exact client entries, then set
`HYPERLOOMS_WEB_ORIGIN` to the canonical HTTPS origin and redeploy.
The Google and GitHub callbacks still point to Keycloak.

## Check the rollout

1. Check `/`, `/console`, `/hero-horizon.png` and `/gateway.webp` load.
2. Open `/auth/login` and `/auth/login?mode=signup` separately. Confirm that
   Keycloak accepts the redirect and shows the appropriate form.
3. Sign in with an existing test user. Check recipes and machines for that
   account, then sign out and verify that the console is private again.

Browser sessions are separate from Airo. Retain the preview during testing.
Use a manual deploy for later code updates. To roll back, switch back to the
previous deploy in Render. Before giving up a hostname, remove its entries
from Keycloak.
