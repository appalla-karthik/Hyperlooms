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

const browser = await chromium.launch({
  headless: true,
  timeout: 20000,
  channel: process.env.PLAYWRIGHT_CHANNEL,
});
try {
  const context = await browser.newContext();
  const page = await context.newPage();
  page.setDefaultTimeout(15000);
  page.setDefaultNavigationTimeout(25000);
  console.log("Browser launched; checking anonymous console boundary");
  const unauthenticated = await page.request.get(`${origin}/api/console`, {
    timeout: 15000,
  });
  if (unauthenticated.status() !== 401)
    throw new Error("Console API did not reject an unauthenticated request");
  console.log("Anonymous boundary checked; starting OIDC login");

  await page.goto(`${origin}/console`);
  await page.getByRole("link", { name: "Sign in to console" }).click();
  await page.locator("#username").fill(username);
  await page.locator("#password").fill(password);
  await page.locator("#kc-login").click();
  await page.waitForURL(`${origin}/console`, { timeout: 30000 });
  try {
    await page.getByRole("heading", { name: "Workspace" }).waitFor();
  } catch (error) {
    const headings = (await page.locator("h1").allTextContents())
      .map((heading) => heading.trim().slice(0, 100))
      .slice(0, 3);
    throw new Error(
      `OIDC returned to console without signed-in workspace; headings=${JSON.stringify(headings)}`,
      { cause: error },
    );
  }
  console.log("OIDC login completed; reading owner-scoped API");

  const snapshot = await page.request.get(`${origin}/api/console`, {
    timeout: 15000,
  });
  const providers = await page.request.get(`${origin}/api/console/providers`, {
    timeout: 15000,
  });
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

  if (process.env.HYPERLOOMS_SMOKE_EXPECT_JOB === "true") {
    const privateRecipe = data.recipes.find(
      (candidate) =>
        candidate.name === "windows-directml-linear-regression-v1-test",
    );
    const recipe = data.recipes.find(
      (candidate) => candidate.name === "ci-intake-only",
    );
    if (!privateRecipe || !recipe || machines.length !== 0)
      throw new Error(
        "Private intake fixture or provider isolation is invalid",
      );
    await page
      .getByRole("button", { name: "New workload", exact: true })
      .last()
      .click();
    await page.locator("#recipe").selectOption(privateRecipe.recipeId);
    const queueButton = page.getByRole("button", { name: "Queue workload" });
    await page.getByText("Choose a reviewed PC in Machines").waitFor();
    if (!(await queueButton.isDisabled()))
      throw new Error("DirectML submission requires a selected machine");
    const unpinned = await page.request.post(`${origin}/api/console`, {
      headers: { Origin: origin },
      data: { recipeId: privateRecipe.recipeId, input: { epochs: 20 } },
    });
    if (unpinned.status() !== 404)
      throw new Error(`Untargeted DirectML job returned ${unpinned.status()}`);
    await page.locator("#recipe").selectOption(recipe.recipeId);
    const submitted = page.waitForResponse(
      (response) =>
        response.url() === `${origin}/api/console` &&
        response.request().method() === "POST",
    );
    await queueButton.click();
    const submission = await submitted;
    if (submission.status() !== 201)
      throw new Error(
        `Browser job submission failed: HTTP ${submission.status()}`,
      );
    const createdJob = await submission.json();
    await page.getByRole("button", { name: "Close", exact: true }).click();
    if (
      !/^[0-9a-f-]{36}$/.test(createdJob.jobId) ||
      createdJob.state !== "QUEUED"
    )
      throw new Error(
        "Browser job was not queued after verified input staging",
      );
    const queued = await page.request.get(`${origin}/api/console`);
    const queuedData = await queued.json();
    if (
      queued.status() !== 200 ||
      !queuedData.jobs.some(
        (job) => job.jobId === createdJob.jobId && job.state === "QUEUED",
      )
    )
      throw new Error("Queued job is missing from owner-scoped activity");
    const canceled = await page.request.post(
      `${origin}/api/console/jobs/${createdJob.jobId}/cancel`,
      { headers: { origin } },
    );
    if (!canceled.ok() || (await canceled.json()).state !== "CANCELED")
      throw new Error("Queued browser job could not be canceled");
    console.log(
      "PASS: browser job input staged to S3, queued in PostgreSQL and canceled",
    );
  }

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
