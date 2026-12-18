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
    await page.setViewportSize({ width: 390, height: 844 });
    const art = page.locator(".sculpture");
    assert.equal(
      await art.getAttribute("data-shape"),
      prompt === "create" ? "bloom" : "knot",
    );
    await page.emulateMedia({ reducedMotion: "no-preference" });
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
