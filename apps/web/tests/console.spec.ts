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

test("private digits only lists matching offers and downloads predictions", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  const recipeId = "50958fa2-6b6e-4b7d-90e6-7769e39a968c";
  const nodeId = "52dcb4ed-4505-4ff2-bd42-2c21e15a4652";
  const jobId = "ec05a24a-3b12-4de8-ba9b-384ebebdef32";
  const slot = {
    nodeId,
    displayName: "Metal PC",
    gpuModel: "Apple M2",
    gpuBackend: "native_digits",
    directMlRecipeId: recipeId,
    connectionState: "ONLINE",
    enrollmentState: "VERIFIED",
    availabilityState: "AVAILABLE",
    gpuVerificationState: "VERIFIED",
  };
  let posted: unknown;
  const now = new Date().toISOString();
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.route("**/api/console/**", (route) => {
    const url = route.request().url();
    if (url.endsWith("/providers"))
      return route.fulfill({
        json: [
          slot,
          {
            ...slot,
            nodeId: jobId,
            displayName: "Wrong recipe",
            directMlRecipeId: jobId,
          },
        ],
      });
    if (url.endsWith("/result"))
      return route.fulfill({
        json: { model: "digits-v1", predictions: [2, 5, 8] },
      });
    return route.fulfill({ json: [] });
  });
  await page.route("**/api/console", (route) => {
    if (route.request().method() === "POST") {
      posted = route.request().postDataJSON();
      return route.fulfill({ status: 201, json: { jobId } });
    }
    return route.fulfill({
      json: {
        recipes: [
          {
            recipeId,
            name: "native-digits-v1",
            executionBackend: "native_digits",
            maxRuntimeSeconds: 180,
            minVramBytes: 0,
          },
        ],
        jobs: posted
          ? [
              {
                jobId,
                recipeId,
                targetNodeId: nodeId,
                state: "SUCCEEDED",
                createdAt: now,
                updatedAt: now,
                stopRequested: false,
              },
            ]
          : [],
      },
    });
  });
  await page.goto("/console#overview");
  await page
    .getByRole("button", { name: "New workload", exact: true })
    .last()
    .click();
  const modal = page.getByRole("dialog");
  const choices = modal.getByLabel("Eligible machines");
  await expect(choices).toContainText("Metal PC");
  await expect(choices).not.toContainText("Wrong recipe");
  const queue = modal.getByRole("button", { name: "Queue workload" });
  await expect(queue).toBeDisabled();
  await choices.selectOption(nodeId);
  await expect(queue).toBeEnabled();
  await choices.selectOption("");
  await expect(queue).toBeDisabled();
  await choices.selectOption(nodeId);
  await modal.locator("input[type=file]").setInputFiles({
    name: "bad.json",
    mimeType: "application/json",
    buffer: Buffer.from('{"images":["0"]}'),
  });
  await expect(modal.getByRole("alert")).toContainText("35 binary pixels");
  await modal.getByRole("button", { name: "Reset", exact: true }).click();
  await modal.getByRole("button", { name: "Queue workload" }).click();
  await expect(page.getByText("Verified predictions")).toBeVisible();
  expect(posted).toMatchObject({
    recipeId,
    targetNodeId: nodeId,
    input: {
      images: [
        "01110100010000100010001000100011111",
        "11111100001000011110000010000111110",
        "01110100011000101110100011000101110",
      ],
    },
  });
  await expect(
    page.getByRole("link", { name: /Download CSV/ }),
  ).toHaveAttribute("download", "digits-" + jobId + ".csv");
});

test("Circle sharing requires membership and keeps an explicit GPU pin", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  const id = "a2ea0123-a042-4433-bc48-b2566c234aaa";
  const board = {
    membership: "NONE",
    operator: true,
    reviews: [] as { revision: string; label: string; status: string }[],
    offers: [] as { id: string; model: string; vram: number }[],
  };
  const posts: Record<string, string>[] = [];
  let outage = false;
  await page.route("**/api/console/**", async (route) => {
    if (route.request().url().endsWith("/reviews"))
      return route.fulfill({
        json: { machines: [], operator: true, account: "tester" },
      });
    if (!route.request().url().endsWith("/circle"))
      return route.fulfill({ json: [] });
    if (route.request().method() === "POST") {
      const data = route.request().postDataJSON();
      posts.push(data);
      if (data.action === "JOIN") {
        board.membership = "PENDING";
        board.reviews = [{ revision: id, label: "tester", status: "PENDING" }];
      } else if (data.action === "APPROVE") {
        board.membership = "ACTIVE";
        board.reviews = [];
        board.offers = [{ id, model: "Intel UHD 620", vram: 0 }];
      } else if (data.action === "RUN") {
        if (posts.length === 3) return route.fulfill({ status: 503 });
        board.offers = [];
        return route.fulfill({ json: { status: "MATCHED", jobId: id } });
      }
      return route.fulfill({ json: { status: board.membership } });
    }
    if (outage) return route.fulfill({ status: 503 });
    return route.fulfill({ json: board });
  });
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.goto("/console#machines");
  await page.getByText("Request Circle access").click();
  await expect(page.getByText("Run Circle sample")).toHaveCount(0);
  await page.getByText("Review memberships", { exact: false }).click();
  await page.getByText("Approve member").click();
  await page.getByLabel("Circle GPU").selectOption(id);
  outage = true;
  await page.getByRole("button", { name: "Refresh Circle" }).click();
  await expect(page.getByText(/Could not refresh Circle/)).toBeVisible();
  await expect(page.getByText("Run Circle sample")).toHaveCount(0);
  outage = false;
  await page.getByRole("button", { name: "Refresh Circle" }).click();
  await expect(page.getByLabel("Circle GPU")).toHaveValue(id);
  await page.getByText("Run Circle sample").click();
  await page.getByText("Retry same request").click();
  await expect(
    page.getByText("View job a2ea0123", { exact: false }),
  ).toBeVisible();
  expect(posts[1]).toEqual({ action: "APPROVE", revision: id });
  expect(posts[2]).toEqual({
    action: "RUN",
    pin: id,
    requestId: expect.any(String),
  });
  expect(posts[3]).toEqual(posts[2]);
});

test("Multi-GPU batches reserve explicitly and recover a lost receipt without duplicate spend", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  const id = "a2ea0123-a042-4433-bc48-b2566c234aaa";
  const posts: Record<string, unknown>[] = [];
  await page.route("**/api/console**", async (route) => {
    const req = route.request();
    if (req.url().endsWith("/circle?view=pool"))
      return route.fulfill({
        json: {
          membership: "ACTIVE",
          enabled: true,
          truncated: false,
          offers: [],
        },
      });
    if (!req.url().endsWith("/circle/work")) return route.fulfill({ json: [] });
    if (req.method() === "POST") {
      posts.push(req.postDataJSON());
      return route.fulfill(
        posts.length === 1 ? { status: 503 } : { json: { batchId: id } },
      );
    }
    return route.fulfill({
      json: {
        capacity: 2,
        statement: [],
        passports: [],
        wallet: {
          allowance: 8,
          earned: 0,
          spent: posts.length ? 2 : 0,
          reserved: 0,
          available: posts.length ? 6 : 8,
        },
        batches: posts.length
          ? [
              {
                id,
                state: "SUCCEEDED",
                retryable: false,
                parts: [1, 2].map((number) => ({
                  number,
                  attempt: 1,
                  jobId: id.slice(0, -1) + number,
                  state: "SUCCEEDED",
                  model: "Radeon RX",
                })),
              },
            ]
          : [],
      },
    });
  });
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.goto("/console#network");
  await page.getByRole("button", { name: "Multi-GPU batches" }).click();
  await page.getByRole("button", { name: "4 GPUs" }).click();
  await expect(
    page.getByRole("button", { name: /Start batch/ }),
  ).toBeDisabled();
  await page.getByRole("button", { name: "2 GPUs" }).click();
  await page.getByRole("button", { name: "Start batch · 2 credits" }).click();
  await page.getByRole("button", { name: "Retry same request" }).click();
  await expect(
    page.getByText("Batch reserved.", { exact: false }),
  ).toBeVisible();
  expect(posts[0]).toEqual({
    action: "START",
    parts: 2,
    requestId: expect.any(String),
  });
  expect(posts[1]).toEqual(posts[0]);
  await expect(
    page.getByRole("link", { name: /Download combined report/ }),
  ).toHaveAttribute(
    "href",
    "/api/console/circle/work?batchId=" + id + "&result=true",
  );
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth - window.innerWidth,
    ),
  ).toBeLessThanOrEqual(1);
});

test("GPU lobby keeps filtered runs pinned and never substitutes an expired selection", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  const intel = {
    id: "a2ea0123-a042-4433-bc48-b2566c234aaa",
    model: "Intel(R) UHD Graphics 620",
    backend: "windows_directml",
    state: "AVAILABLE",
    vram: 0,
    freshMs: 30000,
    remainingMs: 500000,
  };
  const amd = {
    ...intel,
    id: "e2784512-9124-4344-8ede-ca09c13c26c0",
    model: "AMD Radeon RX 6600",
    vram: 8 * 2 ** 30,
  };
  const board = {
    membership: "ACTIVE",
    enabled: true,
    truncated: false,
    offers: [amd, intel],
  };
  const posts: Record<string, string>[] = [];
  let disconnected = false;
  await page.route("**/api/console**", async (route) => {
    const request = route.request();
    if (request.url().endsWith("/circle?view=pool"))
      return route.fulfill(disconnected ? { status: 503 } : { json: board });
    if (request.url().endsWith("/circle") && request.method() === "POST") {
      posts.push(request.postDataJSON());
      return route.fulfill({ json: { status: "MATCHED", jobId: "sample" } });
    }
    return route.fulfill({ json: [] });
  });
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.goto("/console#network");
  const run = page.getByRole("button", { name: "Run Circle sample" });
  const refresh = page.getByRole("button", { name: "Refresh GPU pool" });
  await page.getByRole("button", { name: /AMD Radeon/ }).click();
  disconnected = true;
  await refresh.click();
  await expect(page.getByText(/Showing the last snapshot/)).toBeVisible();
  await expect(run).toBeDisabled();
  disconnected = false;
  board.offers = [intel];
  await refresh.click();
  await expect(page.getByText("Offer closed", { exact: true })).toBeVisible();
  await expect(run).toBeDisabled();
  await page.getByRole("button", { name: "Use auto" }).click();
  board.offers = [amd, intel];
  await refresh.click();
  await expect(page.getByRole("button", { name: /AMD Radeon/ })).toBeVisible();
  await page.getByLabel("GPU memory").selectOption("shared");
  await run.click();
  await expect(page.getByText(/GPU reserved/)).toBeVisible();
  expect(posts).toEqual([
    { action: "RUN", pin: intel.id, requestId: expect.any(String) },
  ]);
});

test("Explore network reconciles activity, narrows offers and hides revoked inventory", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  const hours = [
    1, 2, 0, 0, 1, 0, 0, 2, 3, 1, 0, 1, 3, 4, 2, 2, 4, 2, 3, 6, 5, 2, 4, 1,
  ];
  const board = {
    membership: "ACTIVE",
    enabled: true,
    truncated: false,
    sharingActivity: false,
    activity: [{ minutesAgo: 7, completed: 1 }],
    hourlyCompletions: hours,
    offers: [
      ["Intel(R) UHD Graphics 620", 0, "AVAILABLE", 220],
      ["AMD Radeon RX 6600", 8, "AVAILABLE", 730],
      ["AMD Radeon RX 6800 XT", 16, "AVAILABLE", 470],
      ["AMD Radeon RX 6600", 8, "BUSY", 501],
      ["AMD Radeon RX 6800 XT", 16, "RESERVED", 480],
      ["Intel(R) UHD Graphics 620", 0, "BUSY", 350],
    ].map(([model, memory, state, left], i) => ({
      id: i + "1234567-aa12-4123-a345-123456789abc",
      model,
      state,
      backend: "windows_directml",
      freshMs: 30000,
      remainingMs: Number(left) * 1000,
      vram: Number(memory) * 2 ** 30,
    })),
  };
  let offline = false;
  const posts: unknown[] = [];
  await page.route("**/api/console**", async (route) => {
    const req = route.request();
    if (req.url().endsWith("/circle?view=pool"))
      return route.fulfill(offline ? { status: 503 } : { json: board });
    if (req.method() === "POST") {
      posts.push(req.postDataJSON());
      return route.fulfill({ json: { status: "MATCHED", jobId: "sample" } });
    }
    return route.fulfill({ json: [] });
  });
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.goto("/console#network");
  const open = page.getByRole("button", { name: "Explore network" });
  const refresh = page.getByRole("button", { name: "Refresh GPU pool" });
  const offers = page.getByRole("group", { name: "Circle GPU offers" });
  const view = page.getByRole("region", { name: "Explore network" });
  await open.click();
  await expect(view.getByText("3 visible")).toBeVisible();
  await expect(
    view.getByText(hours.reduce((a, b) => a + b, 0) + " shared in 24h"),
  ).toBeVisible();
  await view.getByRole("button", { name: "Last hour, 1 completed" }).focus();
  await expect(view.getByText("Last hour 1")).toBeVisible();
  await expect(
    view.locator("button").filter({ hasText: "Radeon RX 6600" }),
  ).toHaveCount(1);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= window.innerWidth,
    ),
  ).toBeTruthy();
  offline = true;
  await refresh.click();
  await expect(view).toHaveCount(0);
  await expect(page.getByText(/Network totals will return/)).toBeVisible();
  offline = false;
  await refresh.click();
  await view.getByRole("button", { name: /Radeon RX 6600/ }).click();
  await expect(
    offers.getByRole("button", { name: /Radeon RX 6600/ }),
  ).toHaveCount(2);
  await expect(offers.getByText(/Intel/)).toHaveCount(0);
  await page.getByRole("button", { name: "Reset", exact: true }).click();
  await page.getByLabel("Sort GPU offers").selectOption("memory");
  await expect(offers.getByRole("button").nth(1)).toContainText("6800");
  await offers.getByRole("button", { name: /Available.*Intel/ }).click();
  await page.getByLabel("Minimum sharing time left").selectOption("5");
  const run = page.getByRole("button", { name: "Run Circle sample" });
  await expect(run).toBeDisabled();
  await page.getByRole("button", { name: "Use auto" }).click();
  await run.click();
  await expect(page.getByText(/GPU reserved/)).toBeVisible();
  expect(posts).toEqual([
    { action: "RUN", pin: board.offers[1]!.id, requestId: expect.any(String) },
  ]);
  await open.click();
  board.membership = "REVOKED";
  await refresh.click();
  await expect(
    page.getByRole("heading", { name: "Join Preview Circle" }),
  ).toBeVisible();
  await expect(view).toHaveCount(0);
  await expect(page.getByText(/Radeon/)).toHaveCount(0);
});

test("browser confirms only the agent challenge and an operator approves the exact report", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  const challenge = "a".repeat(64);
  const report = {
    node: "pc-1",
    revision: "review-1",
    model: "Intel UHD 620",
    checked: new Date().toISOString(),
    decision: "PENDING",
    verified: true,
    own: false,
    ownerRef: "provider",
    driver: "31.1",
    runtime: "2.4/0.2",
    gpu: "GPU-01",
    digest: "sha256:fixture",
    vram: 0,
  };
  let operator = false;
  const posts: unknown[] = [];
  await page.route("**/api/console/**", async (route) => {
    if (!route.request().url().endsWith("/reviews"))
      return route.fulfill({ json: [] });
    if (route.request().method() === "POST") {
      const body = route.request().postDataJSON();
      posts.push(body);
      if (body.decision) report.decision = body.decision;
    }
    await route.fulfill({
      json: {
        account: "preview-user",
        operator,
        machines: operator ? [report] : [],
      },
    });
  });
  await page.goto("/register#" + challenge);
  await expect(page.getByText("AAAAAAAAAA")).toBeVisible();
  await page.getByRole("button", { name: "Confirm account" }).click();
  await expect(page.getByText("Return to your PC")).toBeVisible();
  expect(posts).toEqual([{ challenge }]);
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  await page.goto("/console#machines");
  await expect(
    page.getByRole("heading", { name: "My GPU reviews" }),
  ).toBeVisible();
  await expect(page.getByRole("button", { name: "Approve" })).toHaveCount(0);
  operator = true;
  await page.getByRole("button", { name: "Refresh GPU reviews" }).click();
  await page.getByRole("button", { name: "Approve", exact: true }).click();
  await page
    .getByRole("dialog")
    .getByRole("button", { name: "Approve", exact: true })
    .click();
  await expect(page.getByText("approved", { exact: true })).toBeVisible();
  expect(posts[1]).toEqual({
    node: "pc-1",
    revision: "review-1",
    decision: "APPROVED",
    reason: "",
  });
});

test("a machine-specific job stays on the selected PC and displays its returned result", async ({
  page,
}) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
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
  const nodeId = "cafe0000-0000-4000-8000-000000000001";
  const recipeId = "cafe0000-0000-4000-8000-000000000002";
  const jobId = "cafe0000-0000-4000-8000-000000000003";
  const provider = {
    nodeId,
    displayName: "Studio PC",
    enrollmentState: "VERIFIED",
    connectionState: "ONLINE",
    availabilityState: "AVAILABLE",
    gpuModel: "RX 6500M",
    gpuVerificationState: "VERIFIED",
    directMlRecipeId: recipeId,
    history: {
      completed: 3,
      succeeded: 2,
      canceled: 0,
      interrupted: 1,
      failed: 0,
      lastSuccess: new Date().toISOString(),
    },
  };
  let state = "";
  let submitted: unknown;
  const now = new Date().toISOString();
  await page.route("**/api/console/providers", (route) =>
    route.fulfill({
      json: [
        provider,
        {
          ...provider,
          nodeId: jobId,
          displayName: "Presence only",
          directMlRecipeId: null,
          availabilityState: "OFFLINE",
        },
      ],
    }),
  );
  await page.route("**/api/console/providers/invites", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/console", (route) => {
    if (route.request().method() === "POST") {
      submitted = route.request().postDataJSON();
      state = "QUEUED";
      return route.fulfill({ status: 201, json: { jobId, state } });
    }
    return route.fulfill({
      json: {
        recipes: [
          {
            recipeId,
            name: "Windows test",
            executionBackend: "windows_directml",
            maxRuntimeSeconds: 180,
            minVramBytes: 1073741824,
          },
        ],
        jobs: state
          ? [
              {
                jobId,
                recipeId,
                state,
                targetNodeId: nodeId,
                createdAt: now,
                updatedAt: now,
                stopRequested: false,
              },
            ]
          : [],
      },
    });
  });
  await page.route("**/api/console/jobs/" + jobId + "/result", (route) =>
    route.fulfill({
      json: {
        schemaVersion: 1,
        device: "directml",
        weights: [1.937],
        bias: 0.06,
        epochs: 20,
        meanSquaredError: 0.0031,
      },
    }),
  );
  await page.goto("/console#machines");
  const send = page.getByRole("button", { name: "Send job" });
  await page
    .getByText(/Compute Passport/)
    .first()
    .click();
  await expect(page.getByText(/2 succeeded out of 3/).first()).toBeVisible();
  await expect(send).toHaveCount(1);
  await send.click();
  const modal = page.getByRole("dialog");
  await expect(modal).toContainText("Studio PC");
  await modal.getByRole("button", { name: "Send job" }).click();
  await expect(page.getByText(/Waiting for this PC/)).toBeVisible();
  expect(submitted).toMatchObject({
    recipeId,
    targetNodeId: nodeId,
    input: { epochs: 20 },
  });
  await expect(
    page.getByRole("link", { name: /Download verified/ }),
  ).toHaveCount(0);
  state = "SUCCEEDED";
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(
    page.getByRole("region", { name: "Training result" }),
  ).toContainText("0.0031");
  await expect(
    page.getByRole("link", { name: /Download verified/ }),
  ).toHaveAttribute("href", "/api/console/jobs/" + jobId + "/result");
  expect(
    await page.evaluate(() => document.body.scrollWidth <= innerWidth),
  ).toBe(true);
});

test("a lost stop reply refreshes the job and terminal status wins", async ({
  page,
}) => {
  test.skip(Boolean(process.env.PLAYWRIGHT_BASE_URL), "Local preview only");
  await page.context().addCookies([
    {
      name: "hl_session",
      value: testSessionCookie(),
      url: "http://127.0.0.1:3100",
      httpOnly: true,
      sameSite: "Lax",
    },
  ]);
  const jobId = "11223344-0000-4000-8000-000000000001";
  const now = new Date().toISOString();
  const job = {
    jobId,
    recipeId: "r1",
    state: "RUNNING",
    stopRequested: false,
    createdAt: now,
    updatedAt: now,
  };
  await page.route("**/api/console", (route) =>
    route.fulfill({ json: { recipes: [], jobs: [job] } }),
  );
  await page.route("**/api/console/jobs/" + jobId + "/cancel", (route) => {
    job.stopRequested = true;
    return route.abort();
  });
  await page.goto("/console#jobs");
  await page.getByText("11223344", { exact: true }).click();
  page.once("dialog", (dialog) => dialog.accept());
  await page.getByRole("button", { name: "Cancel job" }).click();
  await expect(page.getByText("Stopping", { exact: true })).toBeVisible();
  await expect(page.getByText("Cancel job")).toHaveCount(0);
  job.state = "CANCELED";
  await page.getByRole("button", { name: "Refresh", exact: true }).click();
  await expect(
    page
      .getByText("canceled", { exact: true })
      .filter({ visible: true })
      .first(),
  ).toBeVisible();
  await expect(page.getByText("Stopping", { exact: true })).toHaveCount(0);
});

test("requester console explains its gated state without leaking a fake job", async ({
  page,
}) => {
  await page.goto("/console");
  await expect(page.getByRole("heading", { level: 1 })).toContainText(
    /Workspace preview|Sign in to your workspace/,
  );
  await expect(page.getByText("No jobs yet.")).toHaveCount(0);
  await expect(
    page.getByText(
      /This preview isn’t connected|Manage your machines, run approved AI jobs/,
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

test("hosted pairing hides a redeemed code and waits for verified presence", async ({
  page,
}) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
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
  const id = "cafe0000-0000-4000-8000-000000000099";
  const invite = {
    inviteId: id,
    token: "HL2-" + "A".repeat(43),
    expiresAt: new Date(Date.now() + 900000).toISOString(),
  };
  let redeemed = false;
  let online = false;
  await page.route("**/api/console/providers", (route) =>
    route.fulfill({
      json: online
        ? [
            {
              nodeId: id,
              connectionState: "ONLINE",
              enrollmentState: "VERIFIED",
              availabilityState: "OFFLINE",
              gpuModel: null,
              gpuVerificationState: null,
            },
          ]
        : [],
    }),
  );
  await page.route("**/api/console/providers/invites", (route) =>
    route.fulfill({
      json:
        route.request().method() === "POST"
          ? invite
          : redeemed
            ? [{ inviteId: id, nodeId: id, state: "OPERATOR_REDEEMED" }]
            : [],
    }),
  );
  await page.goto("/console");
  await expect(page.getByText("No machines linked")).toBeVisible();
  await page
    .getByRole("button", { name: "Link a machine", exact: true })
    .last()
    .click();
  await page.getByRole("button", { name: "Create pairing code" }).click();
  await expect(page.getByText(invite.token)).toBeVisible();
  redeemed = true;
  await expect(page.getByText("Code accepted", { exact: true })).toBeVisible({
    timeout: 15000,
  });
  await expect(page.getByText(invite.token)).toHaveCount(0);
  online = true;
  await expect(page.getByText("PC online", { exact: true })).toBeVisible({
    timeout: 15000,
  });
  await page.getByRole("button", { name: "Done", exact: true }).click();
  await expect(page.getByRole("dialog")).toHaveCount(0);
});

test("service outages retry without asking for login, while expired sessions need sign-in", async ({
  page,
}) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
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
  let status = 503;
  await page.route("**/api/console/providers", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/console/providers/invites", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/console", (route) =>
    route.fulfill({ status, json: { recipes: [], jobs: [] } }),
  );
  await page.goto("/console");
  await expect(page.getByText(/Retrying automatically/)).toBeVisible();
  await expect(page.getByRole("link", { name: /sign in again/i })).toHaveCount(
    0,
  );
  status = 200;
  await page.getByTitle("Refresh jobs").click();
  await expect(page.getByText("API connected")).toBeVisible();
  status = 401;
  await page.getByTitle("Refresh jobs").click();
  await expect(
    page.getByRole("link", { name: /sign in again/i }),
  ).toBeVisible();
});

test("sleeping compute recovers without a second login", async ({ page }) => {
  test.setTimeout(60000);
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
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
  let status = 503;
  await page.route("**/api/console/providers/invites", (route) =>
    route.fulfill({ json: [] }),
  );
  await page.route("**/api/console/providers", (route) =>
    route.fulfill({ status, json: [] }),
  );
  await page.route("**/api/console", (route) =>
    route.fulfill({ status, json: { jobs: [], recipes: [] } }),
  );
  await page.goto("/console");
  const waking = page.getByText("Waking up your workspace");
  await expect(waking).toBeVisible();
  await expect(page.getByText("Sign in again", { exact: true })).toHaveCount(0);
  await page.screenshot({ path: test.info().outputPath("compute.png") });
  status = 200;
  await expect(page.getByText("API connected", { exact: true })).toBeVisible({
    timeout: 14000,
  });
  await expect(waking).toHaveCount(0);
  status = 401;
  await page
    .getByRole("region", { name: "Activity" })
    .getByRole("button", { name: "Refresh" })
    .click();
  await expect(page.getByText("Sign in again", { exact: true })).toBeVisible();
  await expect(waking).toHaveCount(0);
});
