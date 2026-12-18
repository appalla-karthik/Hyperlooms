// Loopback-only registration and recovery test. The Python harness deletes the test identity.
import { chromium } from "@playwright/test";
import { randomUUID } from "node:crypto";
import { setTimeout as pause } from "node:timers/promises";

const origin = process.env.HYPERLOOMS_SMOKE_BROWSER_BASE;
const username = process.env.HYPERLOOMS_SMOKE_USERNAME;
if (
  origin !== "http://localhost:3000" ||
  !/^hyperlooms-smoke-[a-f0-9]{12}-signup$/.test(username ?? "")
)
  throw new Error("Expected local account smoke configuration");
const email = username + "@example.invalid";
const mailbox = "http://127.0.0.1:8025/api/v1";
const browser = await chromium.launch({
  channel: process.env.PLAYWRIGHT_CHANNEL,
  headless: true,
});
let step = "open signup";
const mailIds = [];
async function receiveLink(subject) {
  let mailId;
  for (let n = 0; n < 30 && !mailId; n++) {
    const inbox = await (
      await fetch(
        mailbox + "/search?query=" + encodeURIComponent("to:" + email),
      )
    ).json();
    mailId = inbox.messages.find(
      (msg) =>
        !mailIds.includes(msg.ID) &&
        msg.To.some((recipient) => recipient.Address === email),
    )?.ID;
    if (!mailId) await pause(500);
  }
  if (!mailId) throw new Error();
  mailIds.push(mailId);
  const message = await (await fetch(mailbox + "/message/" + mailId)).json();
  const link = message.Text.match(
    /http:\/\/localhost:8180\/realms\/hyperlooms-dev\/login-actions\/action-token\?[^\s<>]+/,
  )?.[0];
  if (!link) throw new Error();
  if (message.Subject !== subject || !message.HTML.includes("Hyperlooms"))
    throw new Error();
  return link;
}
try {
  const page = await browser.newPage({
    viewport: { width: 1280, height: 800 },
  });
  page.setDefaultTimeout(25000);
  await page.goto(origin);
  await page.getByRole("link", { name: "Get started" }).click();
  await page.locator("#kc-register-form").waitFor();
  step = "register test user";
  const original = randomUUID();
  for (const [id, value] of Object.entries({
    username,
    email,
    firstName: "Preview",
    lastName: "Tester",
  }))
    await page.locator("#" + id).fill(value);
  await page.locator('#kc-register-form [type="submit"]').click();
  step = "require email ownership before granting access";
  await page.getByRole("heading", { name: "Check your inbox" }).waitFor();
  if ((await page.request.get(origin + "/api/console")).status() !== 401)
    throw new Error();
  step = "receive verification link in Mailpit";
  const verification = await receiveLink("Verify your Hyperlooms email");
  step = "verify and resume signup";
  await page.goto(verification);
  await page.locator("#password-new").fill(original);
  await page.locator("#password-confirm").fill(original);
  await page.locator("#kc-passwd-update-form #kc-submit").click();
  console.log("PASS: unverified user blocked and verification email delivered");
  step = "registration callback and session";
  await page.waitForURL(origin + "/console");
  await page.getByRole("heading", { name: "Workspace", exact: true }).waitFor();
  if (!(await page.request.get(origin + "/api/console")).ok())
    throw new Error();
  await page.goto(origin);
  await page.getByRole("link", { name: "Open workspace" }).first().click();
  await page.getByRole("button", { name: "Sign out" }).click();
  await page.getByRole("link", { name: "Sign in to console" }).waitFor();
  await page
    .getByText("You’ve signed out of your Hyperlooms workspace.")
    .waitFor();
  if ((await page.request.get(origin + "/api/console")).status() !== 401)
    throw new Error();
  console.log("PASS: registration, workspace, owner API and sign out");

  step = "request password reset";
  await page.goto(origin + "/auth/login");
  step = "find reset link on " + new URL(page.url()).pathname;
  await page.getByRole("link", { name: "Forgot password?" }).click();
  step = "find recovery form on " + new URL(page.url()).pathname;
  await page.locator("#kc-reset-password-form #username").fill(email);
  step = "submit recovery form";
  await page.locator("#kc-reset-password-form #kc-form-buttons").click();
  step = "receive password reset in Mailpit";
  const link = await receiveLink("Reset your Hyperlooms password");
  step = "choose new password";
  await page.goto(link);
  const updated = randomUUID();
  await page.locator("#password-new").fill(updated);
  await page.locator("#password-confirm").fill(updated);
  await page.locator("#kc-passwd-update-form #kc-submit").click();
  await page.locator("#kc-passwd-update-form").waitFor({ state: "detached" });
  step = "sign in with new password";
  const phone = await browser.newPage({
    viewport: { width: 390, height: 844 },
  });
  await phone.goto(origin + "/auth/login");
  await phone.locator("#username").fill(email);
  await phone.locator("#password").fill(updated);
  await phone.locator("#kc-login").click();
  await phone.waitForURL(origin + "/console");
  await phone
    .getByRole("heading", { name: "Workspace", exact: true })
    .waitFor();
  console.log("PASS: password reset via local SMTP and mobile login");
} catch {
  throw new Error("Account smoke failed at " + step);
} finally {
  await browser.close();
  if (mailIds.length)
    await fetch(mailbox + "/messages", {
      method: "DELETE",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ IDs: mailIds }),
    });
}
