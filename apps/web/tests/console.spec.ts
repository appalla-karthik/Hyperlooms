import { expect, test } from "@playwright/test";
import { createCipheriv, randomBytes } from "node:crypto";
import AxeBuilder from "@axe-core/playwright";

function testSessionCookie() {
  const key = Buffer.from(
    process.env.HYPERLOOMS_WEB_SESSION_KEY || "",
    "base64",
  );
  if (key.length !== 32)
    throw new Error("Local browser test session key unavailable");
  const iv = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", key, iv);
  const body = Buffer.concat([
    cipher.update(
      JSON.stringify({
        accessToken: "test-only",
        expiresAt: Date.now() + 3600_000,
      }),
      "utf8",
    ),
    cipher.final(),
  ]);
  return Buffer.concat([iv, cipher.getAuthTag(), body]).toString("base64url");
}

test("requester console explains its gated state without leaking a fake job", async ({
  page,
}) => {
  await page.goto("/console");
  await expect(page.getByRole("heading", { level: 1 })).toContainText(
    /Workspace unavailable|Sign in to your workspace/,
  );
  await expect(page.getByText("No jobs yet.")).toHaveCount(0);
  await expect(
    page.getByText(
      /Console configuration is incomplete|Sign in through the configured identity provider/,
    ),
  ).toBeVisible();
});

test("signed-in workspace separates provider presence from job availability", async ({
  page,
}, testInfo) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs the isolated local preview environment",
  );
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.route("**/api/console", async (route) => {
    await route.fulfill({
      json: {
        recipes: [
          {
            recipeId: "r1",
            name: "Approved test recipe",
            maxRuntimeSeconds: 60,
            minVramBytes: 1024,
          },
        ],
        jobs: [
          {
            jobId: "job-1",
            recipeId: "r1",
            state: "QUEUED",
            createdAt: new Date().toISOString(),
            updatedAt: new Date().toISOString(),
            stopRequested: false,
          },
        ],
      },
    });
  });
  await page.route("**/api/console/providers", async (route) => {
    const provider = {
      enrollmentState: "VERIFIED",
      lastSeenAt: new Date().toISOString(),
      gpuModel: "Test GPU",
    };
    await route.fulfill({
      json: [
        {
          ...provider,
          nodeId: "cafe0000-0000-4000-8000-000000000001",
          displayName: "Lab PC",
          connectionState: "ONLINE",
          availabilityState: "OFFLINE",
          gpuVerificationState: null,
        },
        {
          ...provider,
          nodeId: "cafe0000-0000-4000-8000-000000000002",
          displayName: "Reviewed PC",
          connectionState: "ONLINE",
          availabilityState: "AVAILABLE",
          gpuVerificationState: "VERIFIED",
        },
      ],
    });
  });
  const expiresAt = new Date(Date.now() + 900000).toISOString();
  const token = "HL1-" + "A".repeat(70);
  let issued = false;
  let redeemed = false;
  await page.route("**/api/console/providers/invites", async (route) => {
    const inviteId = "cafe0000-0000-4000-8000-000000000001";
    if (route.request().method() === "POST") {
      issued = true;
      return route.fulfill({
        status: 201,
        json: { inviteId, expiresAt, token },
      });
    }
    await route.fulfill({
      json: issued
        ? [
            {
              inviteId,
              expiresAt,
              state: redeemed ? "OPERATOR_REDEEMED" : "AWAITING_OPERATOR",
              nodeId: redeemed ? inviteId : null,
            },
          ]
        : [],
    });
  });
  await page.goto("/console");
  await expect(
    page.getByRole("heading", { name: "Workspace", exact: true }),
  ).toBeVisible();
  const metrics = page.getByRole("group", { name: "Current workspace counts" });
  await expect(
    metrics.getByText("Online machines").locator(".."),
  ).toContainText("2");
  await expect(
    metrics.getByText("Available machines").locator(".."),
  ).toContainText("1");
  await page
    .getByRole("button", { name: "New workload", exact: true })
    .last()
    .click();
  await expect(
    page.getByRole("heading", { name: "Prepare a job" }),
  ).toBeVisible();
  await page.keyboard.press("Escape");
  await expect(page.getByText("Lab PC")).toBeVisible();
  await page
    .getByRole("button", { name: "Link a machine", exact: true })
    .last()
    .click();
  await page.getByRole("button", { name: "Create pairing code" }).click();
  await expect(page.getByText(token)).toBeVisible();
  await expect(page.getByRole("button", { name: "Copy code" })).toBeVisible();
  redeemed = true;
  await expect(page.getByText("Redeemed", { exact: true })).toBeVisible({
    timeout: 10000,
  });
  await expect(page.getByText(token)).toHaveCount(0);
  await page.keyboard.press("Escape");
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBe(true);
  const audit = await new AxeBuilder({ page })
    .withTags(["wcag2a", "wcag2aa", "wcag21aa"])
    .analyze();
  expect(
    audit.violations.map(({ id, nodes }) => ({
      id,
      nodes: nodes.map(({ target, failureSummary }) => ({
        target,
        failureSummary,
      })),
    })),
  ).toEqual([]);
  await page.screenshot({
    path: testInfo.outputPath("workspace.png"),
    fullPage: true,
  });
  const menu = page.getByRole("button", { name: "Open navigation" });
  async function navigate(name: string) {
    if (await menu.isVisible()) await menu.click();
    await page
      .getByRole("navigation", { name: "Workspace sections" })
      .getByRole("link", { name, exact: true })
      .click();
    await expect(page.getByRole("heading", { level: 1 })).toHaveText(
      name === "Overview" ? "Workspace." : name,
    );
  }
  await navigate("Job activity");
  await page.getByRole("searchbox").fill("missing-job");
  await expect(page.getByText("No matching jobs")).toBeVisible();
  await page.getByRole("searchbox").clear();
  await page.getByRole("button", { name: /Approved test recipe/ }).click();
  await expect(page.getByRole("button", { name: "Cancel job" })).toBeVisible();
  await navigate("Recipes");
  await page.getByRole("button", { name: "Use recipe" }).click();
  await expect(page.getByLabel("Approved recipe", { exact: true })).toHaveValue(
    "r1",
  );
  await page.keyboard.press("Escape");
  await navigate("Machines");
  await expect(page.getByText("Lab PC")).toBeVisible();
  await navigate("Overview");
  await page.route("**/api/console/providers", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.route("**/api/console", (route) => route.fulfill({ status: 503 }));
  await page
    .getByRole("region", { name: "Provider machines" })
    .getByRole("button", { name: "Refresh" })
    .click();
  await page
    .getByRole("region", { name: "Activity" })
    .getByRole("button", { name: "Refresh" })
    .click();
  await expect(
    metrics.getByText("Online machines").locator(".."),
  ).toContainText("—");
  await expect(metrics.getByText("Submitted jobs").locator("..")).toContainText(
    "—",
  );
  await expect(page.getByText("Lab PC")).toHaveCount(0);
  await expect(page.getByText("No jobs yet.")).toHaveCount(0);
});
