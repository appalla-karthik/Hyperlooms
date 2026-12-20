import { test, expect } from "@playwright/test";

test("cold signup starts both services only after navigation and retries discovery", async ({
  page,
}) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
  );
  let attempts = 0;
  let compute = 0;
  let ready = false;
  await page.route("**/auth/login/start?mode=signup", (route) => {
    attempts++;
    return ready
      ? route.fulfill({
          json: { authorization: "https://identity.example/registration" },
        })
      : route.fulfill({ status: 503 });
  });
  await page.route("**/auth/login/compute", (route) => {
    compute++;
    return route.fulfill({ status: 204 });
  });
  await page.route("https://identity.example/**", (route) =>
    route.fulfill({ body: "Registration" }),
  );
  await page.goto("/");
  expect(attempts + compute).toBe(0);
  await page.goto("/auth/login?mode=signup");
  await expect(
    page.getByRole("heading", { name: "Someone hit snooze." }),
  ).toBeVisible();
  await expect(page.getByText("Ready", { exact: true })).toBeVisible();
  await expect(page.locator("main svg")).toHaveCount(1);
  expect(
    await page.evaluate(
      () => document.documentElement.scrollWidth <= innerWidth,
    ),
  ).toBe(true);
  await page.screenshot({ path: test.info().outputPath("auth.png") });
  ready = true;
  await expect(page).toHaveURL("https://identity.example/registration", {
    timeout: 12000,
  });
  expect(attempts).toBeGreaterThanOrEqual(2);
  expect(compute).toBe(1);
});

test("compute outage never holds up sign-in", async ({ page }) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
  );
  await page.route("**/auth/login/compute", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.route("**/auth/login/start", (route) =>
    route.fulfill({
      json: { authorization: "https://identity.example/login" },
    }),
  );
  await page.route("https://identity.example/**", (route) =>
    route.fulfill({ body: "Login" }),
  );
  await page.goto("/auth/login");
  await expect(page).toHaveURL("https://identity.example/login");
});

test("offers retry after bounded waiting and keeps signup intent", async ({
  page,
}) => {
  test.skip(
    Boolean(process.env.PLAYWRIGHT_BASE_URL),
    "Needs isolated local preview",
  );
  await page.clock.install();
  await page.route("**/auth/login/compute", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.route("**/auth/login/start?mode=signup", (route) =>
    route.fulfill({ status: 503 }),
  );
  await page.goto("/auth/login?mode=signup");
  await expect(page.getByText("Someone hit snooze.")).toBeVisible();
  await page.clock.fastForward(121000);
  await expect(page.getByRole("button", { name: /Try again/ })).toBeVisible();
  await page.getByRole("button", { name: /Try again/ }).click();
  await expect(page).toHaveURL(/auth\/login\?mode=signup/);
  await expect(page.getByRole("button", { name: /Try again/ })).toHaveCount(0);
});
