# Email verification and social sign-in

This guide is for the loopback workspace. The web app stays at [localhost:3000](http://localhost:3000) and Keycloak handles login, verification and provider callbacks at `http://localhost:8180`. Always open emailed links on this computer. The included development realm is for trusted local tests only.

## Check your workspace

Start the [local workspace](local-workspace.md). On an older installation run the [realm upgrade](../../infrastructure/identity/README.md#accounts-and-recovery) once. From the repository root in a regular PowerShell terminal run

```powershell
python infrastructure/identity/accounts.py
```

The command reports the delivery host, verification setting and enabled providers. It uses the local Compose container's bootstrap admin credentials, or the `HYPERLOOMS_IDENTITY_ADMIN_USER` and `HYPERLOOMS_IDENTITY_ADMIN_PASSWORD` environment variables for an existing administrator. If you changed the admin password, use that account. Set a unique administrator password before adding sensitive credentials. Changing a bootstrap variable alone does not rotate an existing user's password.

Use dedicated test credentials. Enter secrets only at the hidden terminal prompts. Keycloak persists mail and OAuth secrets in its local data volume. Protect the volume and backups. Never share credentials, verification links, reset messages or realm exports. Revoke test credentials at the providers when finished. Do not expose Keycloak, Mailpit or the admin console to the LAN.

## 1. Choose a mail service

For Gmail, enable [2-Step Verification and create an app password](https://support.google.com/accounts/answer/185833). Use a separate test mailbox. If your account does not offer app passwords, use another SMTP service. Run

```powershell
python infrastructure/identity/accounts.py gmail
```

Enter the sender Gmail address and its app password. The tool uses `smtp.gmail.com` on port 465 with TLS. Never enter your usual Google account password.

For an SMTP service with a verified sender use `python infrastructure/identity/accounts.py smtp`. Enter sender address, SMTP host, port 465 (implicit TLS) or 587 (STARTTLS), SMTP username and SMTP password. Use the service's SMTP credentials, which may differ from its dashboard login.

**Test delivery before adding social accounts.** Open [signup](http://localhost:3000/auth/login?mode=signup) and register with a second email address you control. Check that inbox and spam folder, follow the link in the same browser and set a password of at least 12 characters. Sign out and test [Forgot password](http://localhost:3000/auth/login) too. A successful configuration command only means Keycloak saved the settings. It does not send a test message.

To restore the shared [local inbox](http://127.0.0.1:8025), run `python infrastructure/identity/accounts.py mailpit`. This replaces the SMTP configuration. Anyone with access to the local inbox can read verification and password reset links. Use disposable identities with Mailpit and never use it for real accounts.

## 2. Google

1. In [Google Auth Platform](https://console.cloud.google.com/auth/clients), choose or create a project. Set the app name, support address and audience. Add your test account under Audience when using external testing.
2. Create an OAuth client of type **Web application**. Add this exact authorized redirect URI.

   `http://localhost:8180/realms/hyperlooms-dev/broker/google/endpoint`

3. Run `python infrastructure/identity/accounts.py google`. Enter the client ID and client secret.

See [Google's web client setup](https://developers.google.com/identity/oauth2/web/guides/get-google-api-clientid).

## 3. GitHub

1. [Create a GitHub OAuth app](https://github.com/settings/applications/new) named Hyperlooms Local. Set the homepage to `http://localhost:3000`.
2. Set the authorization callback URL to

   `http://localhost:8180/realms/hyperlooms-dev/broker/github/endpoint`

3. Generate a client secret, then run `python infrastructure/identity/accounts.py github`. Enter the client ID and client secret. This app requests email access and needs no repository access.

See [GitHub's OAuth app guide](https://docs.github.com/en/apps/oauth-apps/building-oauth-apps/creating-an-oauth-app).

## 4. Test the complete flow

You can combine the three setup commands into `python infrastructure/identity/accounts.py gmail google github`. Repeat a single feature to rotate just those settings. No frontend rebuild is needed. Open a fresh [sign-in page](http://localhost:3000/auth/login) after changes.

- Try **Continue with Google** and **Continue with GitHub** separately in a private window. Review consent, complete any missing profile fields and verify the mailbox when asked. A successful login returns to the workspace. Sign out and sign in again with the same provider to check ownership.
- An existing account with the same email may require confirmation and reauthentication before linking. Keep Keycloak's first broker login flow and trust-email settings intact.
- For redirect mismatch errors, check the alias, port 8180, hostname `localhost` and exact path. The app callback `/auth/callback` is for Keycloak only.
- Automated checks use Mailpit for verification and reset. A second disposable realm checks both providers' outgoing authorization redirects. External inbox delivery, consent and the return from Google or GitHub require real credentials and human testing.

For public deployment use a hardened HTTPS identity service, separate production client registrations and callback URLs, an authenticated sending domain, abuse controls and secrets management. Do not publish this local stack.
