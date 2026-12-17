import { resolve } from "node:path";
import { expect, test } from "@playwright/test";

const assets = resolve(process.cwd(), "../../agents/provider/internal/health");

// Intercept the entire origin so this test never pairs or stops an installed agent.
test("provider distinguishes pairing, GPU readiness and loss of the local agent", async ({
  page,
}) => {
  const origin = "http://127.0.0.1:49091";
  const submissions: unknown[] = [];
  let offline = false;
  const errors: string[] = [];
  page.on("pageerror", (error) => errors.push(error.message));
  await page.route(origin + "/**", async (route) => {
    const request = route.request();
    const path = new URL(request.url()).pathname;
    if (["/", "/console.js", "/console.css", "/dm-sans.woff2"].includes(path)) {
      return route.fulfill({
        path: resolve(assets, path === "/" ? "console.html" : path.slice(1)),
      });
    }
    const paired = submissions.length > 0;
    switch (path) {
      case "/api/status":
        if (offline) return route.fulfill({ status: 503 });
        return route.fulfill({
          json: {
            agentId: "test-provider",
            version: "test",
            connection: paired ? "connected" : "not_configured",
            nodeId: paired ? "test-node" : undefined,
            gpus: [],
            events: [],
          },
        });
      case "/api/setup/progress":
        return route.fulfill({
          json: {
            steps: ["software", "identity", "network", "compute"].map((id) => ({
              id,
              title: id,
              detail: id,
              state:
                id === "compute"
                  ? "attention"
                  : id === "software" || paired
                    ? "complete"
                    : "pending",
            })),
          },
        });
      case "/api/setup/runtime":
        return route.fulfill({ json: { pythonPath: "" } });
      case "/api/setup/runtime/install":
        return route.fulfill({
          json: { state: "not_started", detail: "Not installed" },
        });
      case "/api/setup/check":
        return route.fulfill({
          json: {
            state: "complete",
            report: { localGpuSmokePass: false, checks: [] },
          },
        });
      case "/api/setup/pair":
        submissions.push(request.postDataJSON());
        return route.fulfill({ status: 202, json: { nodeId: "test-node" } });
      default:
        return route.fulfill({ status: 404 });
    }
  });

  await page.goto(origin);
  const connection = page.locator("#connection-label");
  await expect(connection).toHaveText("Not paired");
  await page.locator("#pair-code").fill("x".repeat(43));
  await page.locator("#pair-button").click();
  await expect(page.locator("#pair-status")).toContainText("manual invitation");
  expect(submissions).toHaveLength(0);
  const code = "HL1-" + "A".repeat(70);
  await page.locator("#pair-code").fill(code);
  await page.locator("#pair-button").click();
  await expect(connection).toHaveText("Connected", { timeout: 10000 });
  expect(submissions).toEqual([{ code }]);
  await expect(page.locator("#pair-code")).toHaveValue("");
  await expect(page.locator("#compute-label")).toHaveText("Needs review");
  offline = true;
  await expect(connection).toHaveText("Offline", { timeout: 10000 });
  await expect(page.locator("#pair-status")).toContainText("unavailable");
  if (await page.locator("#open-nav").isVisible())
    await page.locator("#open-nav").click();
  await page.locator('nav a[href="#hardware"]').click();
  await expect(page.locator("#gpu-list")).toBeVisible();
  expect(
    await page.evaluate(() => document.body.scrollWidth <= window.innerWidth),
  ).toBe(true);
  expect(errors).toEqual([]);
});
