import { resolve } from "node:path";
import { expect, test } from "@playwright/test";

const assets = resolve(process.cwd(), "../../agents/provider/internal/health");

test("self-registration stays locked until the GPU check passes", async ({
  page,
}) => {
  const origin = "http://127.0.0.1:49091";
  const actions: string[] = [];
  const challenge = "c".repeat(64);
  await page.route(origin + "/**", async (route) => {
    const req = route.request();
    const path = new URL(req.url()).pathname;
    if (["/", "/console.css", "/console.js", "/dm-sans.woff2"].includes(path))
      return route.fulfill({
        path: resolve(assets, path === "/" ? "console.html" : path.slice(1)),
      });
    if (path === "/api/status")
      return route.fulfill({
        json: {
          connection: "not_configured",
          trialSupported: true,
          events: [],
          gpus: [],
        },
      });
    if (path === "/api/setup/progress")
      return route.fulfill({ json: { steps: [] } });
    if (path === "/api/setup/check")
      return route.fulfill({
        json:
          req.method() === "POST"
            ? {
                localGpuSmokePass: true,
                sharedMemory: true,
                gpuUuid: "GPU-test",
                adapterName: "Intel UHD 620",
                checks: [],
              }
            : {
                state: "complete",
                report: { localGpuSmokePass: false, checks: [] },
              },
      });
    if (path === "/api/setup/register") {
      const body = req.postDataJSON();
      actions.push(body.action);
      expect(body.gpu).toBe("GPU-test");
      if (body.action !== "start") expect(body.challenge).toBe(challenge);
      return route.fulfill({ json: { challenge, account: "preview-user" } });
    }
    return route.fulfill({ json: { state: "selected" } });
  });
  await page.goto(origin + "/#setup");
  await expect(page.locator("#registration-start")).toBeDisabled();
  await page.locator("#setup-check-button").click();
  await page.locator("#registration-start").click();
  await expect(page.locator("#registration-login")).toHaveAttribute(
    "href",
    "https://hyperlooms.adrsk.com/register#" + challenge,
  );
  await page.locator("#registration-check").click();
  await expect(page.locator("#registration-status")).toContainText(
    "preview-user",
  );
  await page.locator("#registration-finish").click();
  await expect(page.locator("#registration-status")).toContainText(
    "Report submitted",
  );
  expect(actions).toEqual(["start", "check", "finish"]);
});

// Intercept the entire origin so this test never pairs or stops an installed agent.
test("provider distinguishes pairing, GPU readiness and loss of the local agent", async ({
  page,
}) => {
  const origin = "http://127.0.0.1:49091";
  const submissions: unknown[] = [];
  let offline = false;
  let consent: unknown;
  let paused = false;
  let passed = false;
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
            controlPlane: "https://hyperlooms-core-mariadb.onrender.com",
            version: "test",
            ready: paired,
            trialSupported: true,
            trialUntil: consent ? Math.floor(Date.now() / 1000) + 900 : 0,
            trialId: consent ? "current-offer" : undefined,
            trialAccepted: Boolean(consent),
            trialPauseId: paused ? "current-pause" : undefined,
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
                  ? passed
                    ? "complete"
                    : "attention"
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
        if (request.method() === "POST") {
          passed = true;
          return route.fulfill({
            json: {
              localGpuSmokePass: true,
              adapterName: "RX 6500M",
              gpuUuid: "GPU-test",
              checks: [],
            },
          });
        }
        return route.fulfill({
          json: {
            state: "complete",
            report: { localGpuSmokePass: false, checks: [] },
          },
        });
      case "/api/setup/trial/pause":
      case "/api/setup/trial/resume":
        expect(request.method()).toBe("POST");
        expect(request.headers()["x-hyperlooms-action"]).toBe(
          paused ? "resume-sharing" : "pause-sharing",
        );
        expect(request.headers()["x-hyperlooms-trial"]).toBe(
          paused ? "current-pause" : "current-offer",
        );
        paused = !paused;
        return route.fulfill({ status: 202 });
      case "/api/setup/trial/stop":
        expect(request.method()).toBe("POST");
        expect(request.headers()["x-hyperlooms-action"]).toBe("stop-sharing");
        expect(request.headers()["x-hyperlooms-trial"]).toBe("current-offer");
        consent = undefined;
        return route.fulfill({ status: 202 });
      case "/api/setup/trial":
        if (request.postDataJSON().circle) {
          expect(request.headers()["x-hyperlooms-action"]).toBe(
            "allow-one-circle-job",
          );
          expect(request.postDataJSON().circle).toBe("preview");
          return route.fulfill({
            status: 403,
            body: "Circle approval required",
          });
        }
        expect(request.headers()["x-hyperlooms-action"]).toBe("allow-one-job");
        consent = request.postDataJSON();
        return route.fulfill({ status: 202 });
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
  await expect(page.locator("#trial-form")).toBeHidden();
  await page.locator("#quick-check").click();
  await page.locator("#trial-vram").fill("4");
  await page.locator("#circle-start").click();
  await expect(page.locator("#confirm")).toContainText("AppContainer");
  await page.locator("#dismiss").click();
  expect(consent).toBeUndefined();
  await page.locator("#circle-start").click();
  await page.locator("#proceed").click();
  await expect(page.locator("#trial-message")).toContainText(
    "Circle approval required",
  );
  expect(consent).toBeUndefined();
  await page.locator("#trial-start").click();
  await page.locator("#dismiss").click();
  expect(consent).toBeUndefined();
  await page.locator("#trial-start").click();
  await page.locator("#proceed").click();
  await expect(page.locator("#trial-label")).toContainText("Allowed until");
  expect(consent).toEqual({
    nodeId: "test-node",
    gpuUuid: "GPU-test",
    vramGiB: 4,
  });
  await expect(page.locator("#trial-form")).toBeHidden();
  await page.getByRole("button", { name: "Pause after this job" }).click();
  await expect(page.locator("#trial-label")).toHaveText("Finishing one job");
  await page.locator("#stop-sharing").click();
  await expect(page.locator("#trial-label")).toHaveText("Paused");
  await expect(page.locator("#trial-form")).toBeHidden();
  await page.getByRole("button", { name: "Resume" }).click();
  await expect(page.locator("#trial-label")).toHaveText("Sharing off");
  await expect(page.locator("#stop-sharing")).toBeHidden();
  await expect(connection).toHaveText("Connected");
  expect(consent).toBeUndefined();
  await page.goto(origin + "#overview");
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
