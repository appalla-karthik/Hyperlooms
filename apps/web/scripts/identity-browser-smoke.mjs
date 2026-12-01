// Real loopback OIDC + Spring smoke. Never print credentials, tokens or cookies.
import { chromium } from "@playwright/test";

const origin = process.env.HYPERLOOMS_SMOKE_BROWSER_BASE;
const username = process.env.HYPERLOOMS_SMOKE_USERNAME;
const password = process.env.HYPERLOOMS_SMOKE_PASSWORD;
if (!origin || !username || !password) {
  throw new Error("Browser smoke identity environment is incomplete");
}
const parsed = new URL(origin);
if (
  parsed.protocol !== "http:" ||
  !["localhost", "127.0.0.1"].includes(parsed.hostname) ||
  parsed.pathname !== "/" ||
  parsed.search ||
  parsed.hash
) {
  throw new Error("Browser smoke requires a loopback HTTP origin");
}

const browser = await chromium.launch({ headless: true });
try {
  const context = await browser.newContext();
  const page = await context.newPage();
  const unauthenticated = await page.request.get(`${origin}/api/console`);
  if (unauthenticated.status() !== 401)
    throw new Error("Console API did not reject an unauthenticated request");

  await page.goto(`${origin}/console`);
  await page.getByRole("link", { name: "Sign in to console" }).click();
  await page.locator("#username").fill(username);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
  await page.waitForURL(`${origin}/console`, { timeout: 30000 });
  await page.getByRole("heading", { name: "Workspace" }).waitFor();

  const snapshot = await page.request.get(`${origin}/api/console`);
  const providers = await page.request.get(`${origin}/api/console/providers`);
  if (snapshot.status() !== 200 || providers.status() !== 200)
    throw new Error("Signed-in console could not read real control-plane data");
  const data = await snapshot.json();
  const machines = await providers.json();
  if (
    !Array.isArray(data.jobs) ||
    !Array.isArray(data.recipes) ||
    !Array.isArray(machines)
  )
    throw new Error("Console data shape is invalid");

  const invitation = await page.request.post(
    `${origin}/api/console/providers/invites`,
    {
      headers: { origin },
    },
  );
  if (invitation.status() !== 201 && invitation.status() !== 200)
    throw new Error(`Provider invitation failed: HTTP ${invitation.status()}`);
  const created = await invitation.json();
  if (!/^[0-9a-f-]{36}$/.test(created.inviteId) || !created.token)
    throw new Error("Provider invitation response is incomplete");
  const revoke = await page.request.delete(
    `${origin}/api/console/providers/invites/${created.inviteId}`,
    { headers: { origin } },
  );
  if (!revoke.ok())
    throw new Error(
      `Provider invitation revocation failed: HTTP ${revoke.status()}`,
    );

  await page.getByRole("button", { name: "Sign out" }).click();
  await page.getByRole("link", { name: "Sign in to console" }).waitFor();
  const signedOut = await page.request.get(`${origin}/api/console`);
  if (signedOut.status() !== 401)
    throw new Error("Console API remained authenticated after sign-out");
  console.log(
    "PASS: browser OIDC login, owner API, invitation lifecycle and logout",
  );
} finally {
  await browser.close();
}
