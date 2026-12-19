// Exercise both branded forms. Stop at the broker redirect, before provider consent.
import { chromium } from "@playwright/test";
import { createHash, randomBytes } from "node:crypto";
import assert from "node:assert/strict";

const realm = process.argv[2];
assert.match(realm, /^hl-broker-smoke-[a-f0-9]{32}$/);
const issuer = "http://localhost:8180/realms/" + realm;
const browser = await chromium.launch({
  channel: process.env.PLAYWRIGHT_CHANNEL,
});
try {
  for (const prompt of ["login", "create"]) {
    const page = await browser.newPage();
    const errors = [];
    page.on("pageerror", (err) => errors.push(err.name));
    await page.route("**/*", (route) =>
      new URL(route.request().url()).origin === "http://localhost:8180"
        ? route.continue()
        : route.abort(),
    );
    const authorize = new URL(issuer + "/protocol/openid-connect/auth");
    authorize.search = new URLSearchParams({
      client_id: "smoke",
      response_type: "code",
      scope: "openid",
      prompt,
      redirect_uri: "http://localhost:3000/auth/callback",
      code_challenge_method: "S256",
      code_challenge: createHash("sha256")
        .update(randomBytes(32))
        .digest("base64url"),
    }).toString();
    for (const [name, endpoint] of Object.entries({
      google: "https://accounts.google.com",
      github: "https://github.com",
    })) {
      // Keycloak consumes the login transaction on the first broker redirect.
      await page.goto(authorize.href);
      const link = page.locator("#social-" + name);
      assert.ok(
        await link.isVisible(),
        prompt + " missing " + name + " button",
      );
      assert.match(
        await link.getAttribute("aria-label"),
        new RegExp(name, "i"),
      );
      assert.ok(
        await link.locator("img").evaluate((icon) => icon.naturalWidth > 0),
        prompt + " missing " + name + " icon",
      );
      const broker = new URL(await link.getAttribute("href"), issuer);
      assert.equal(broker.origin, "http://localhost:8180");
      const result = await page.request.get(broker.href, { maxRedirects: 0 });
      assert.ok(
        [302, 303].includes(result.status()),
        prompt + " broker response " + result.status(),
      );
      const location = new URL(result.headers().location);
      assert.equal(location.origin, endpoint);
      assert.equal(location.searchParams.get("client_id"), "smoke-" + name);
      assert.equal(
        location.searchParams.get("redirect_uri"),
        issuer + "/broker/" + name + "/endpoint",
      );
      assert.ok(location.searchParams.get("state"));
      const scopes = location.searchParams.get("scope")?.split(/[ ,]+/) ?? [];
      assert.ok(scopes.includes(name === "github" ? "user:email" : "email"));
      assert.ok(!location.searchParams.has("client_secret"));
    }
    await page.evaluate(() => document.fonts.ready);
    for (const [width, height] of [
      [390, 844],
      [1310, 652],
    ]) {
      await page.setViewportSize({ width, height });
      const google = await page.locator("#social-google").boundingBox();
      const github = await page.locator("#social-github").boundingBox();
      assert.equal(google.y, github.y, prompt + " provider buttons stacked");
      assert.ok(
        google.x + google.width <= github.x,
        "provider buttons overlap",
      );
      assert.equal(
        await page.locator("#kc-social-providers a > span:visible").count(),
        0,
        "provider links should show only their icons",
      );
      for (const box of [google, github]) {
        assert.ok(box.width >= 100 && box.height >= 44);
        assert.ok(box.y + box.height <= height, prompt + " provider offscreen");
      }
      assert.ok(
        await page.evaluate(
          () => document.documentElement.scrollHeight <= innerHeight,
        ),
        prompt + " page overflows at " + width + "x" + height,
      );
    }
    const art = page.locator(".tapestry");
    assert.equal(
      await art.getAttribute("data-scene"),
      prompt === "create" ? "dawn" : "dusk",
    );
    await page.emulateMedia({ reducedMotion: "no-preference" });
    const canvas = art.locator("canvas");
    await art.getByRole("button", { name: "Pause animation" }).waitFor();
    // The central mountains stay still until the pointer passes over them.
    const initial = await canvas.evaluate((el) =>
      Array.from(
        el
          .getContext("2d")
          .getImageData(el.width / 2 - 10, el.height / 2 - 10, 20, 20).data,
      ),
    );
    await canvas.hover();
    await page.waitForFunction(
      (pixels) => {
        const el = document.querySelector(".tapestry canvas");
        return el
          .getContext("2d")
          .getImageData(el.width / 2 - 10, el.height / 2 - 10, 20, 20)
          .data.some((value, i) => value !== pixels[i]);
      },
      initial,
      { timeout: 5000 },
    );
    await page.setViewportSize({ width: 390, height: 844 });
    await art.getByRole("button", { name: "Pause animation" }).click();
    await art.getByRole("button", { name: "Play animation" }).click();
    await page.emulateMedia({ reducedMotion: "reduce" });
    await art.locator("button").waitFor({ state: "hidden" });
    assert.deepEqual(errors, []);
    assert.ok(
      await page.evaluate(() => document.body.scrollWidth <= innerWidth),
    );
    console.log(
      "PASS: " +
        prompt +
        " Google and GitHub authorization redirects (no external consent)",
    );
    await page.close();
  }
} finally {
  await browser.close();
}
