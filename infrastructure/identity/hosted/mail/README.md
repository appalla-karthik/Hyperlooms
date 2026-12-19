# Hosted signup and account recovery

Render Free [blocks outbound SMTP ports](https://render.com/docs/outbound-connections).
The hosted Keycloak image includes an email sender that uses the Resend HTTPS API.
Keycloak still generates and validates the links and renders the Hyperlooms templates.
Local Compose keeps Mailpit. Other realms keep the built-in sender.

1. Add `notify.adrsk.com` as a sending domain in Resend. Follow the
   [GoDaddy DNS instructions](https://resend.com/docs/knowledge-base/godaddy).
   Review the DKIM and sending SPF/MX entries for the subdomain. Leave existing
   root mail routing and website DNS intact. Keep receiving and link tracking off.
2. After verification, create a sending-only key scoped to that domain.
   Set `HL_RESEND_API_KEY` and `HL_EMAIL_FROM=no-reply@notify.adrsk.com`
   on the **Keycloak service only**. Keep the key out of Git, Airo and the browser.
   A partial configuration fails delivery. With both settings absent, the original
   Keycloak SMTP provider handles delivery.
3. Build the hosted image and check that the realm discovery endpoint and existing
   sign-in work. The image build runs a loopback transport test with dummy data.
   Repeat the test and a signup smoke test on each Keycloak upgrade because
   `emailSender` is an internal SPI.
4. In the **hyperlooms** realm, keep verification on. Confirm the exact web
   callback and logout URLs. With registration still off, use a dedicated,
   unverified test user with an approved recipient address. Request Verify Email
   from that user's actions. Confirm inbox delivery, correct HTTPS issuer, successful
   verification and rejection of a reused link. The SMTP connection test is not a
   substitute for this check.
5. Once ready to accept registrations, enable User registration and Forgot password
   under Realm settings → Login. These settings immediately expose those flows
   at the issuer, even when the website hides signup. Set
   `HYPERLOOMS_WEB_SIGNUP_ENABLED=true` in the web app and restart it.
   Test the full flow with a fresh address, including denial before verification,
   dashboard access after verification, logout and password recovery.
6. If delivery fails, disable registration and password recovery in the realm and
   hide web signup. Keep verification enabled. Inspect provider status without
   copying email bodies, tokens or keys into logs. Avoid removing the mail settings
   unless reverting to working SMTP or restoring the previous deployment.

The existing realm lives in MariaDB. Startup import does not change its switches.
No database migration or mailbox password is required for this sender.
