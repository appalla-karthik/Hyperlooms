import { defineConfig, devices } from "@playwright/test";

const externalServer = process.env.PLAYWRIGHT_BASE_URL;
const localPreviewEnvironment = externalServer
  ? undefined
  : {
      HYPERLOOMS_WEB_ORIGIN: "http://127.0.0.1:3100",
      HYPERLOOMS_WEB_OIDC_ISSUER: "http://127.0.0.1:8180/realms/hyperlooms-dev",
      HYPERLOOMS_WEB_OIDC_CLIENT_ID: "hyperlooms-local-client",
      HYPERLOOMS_WEB_API_ORIGIN: "http://127.0.0.1:19000",
      // The runner and its test workers load this config independently. A
      // fixed, test-only key lets both seal the same loopback session cookie.
      HYPERLOOMS_WEB_SESSION_KEY: Buffer.alloc(32, 0x4c).toString("base64"),
      HYPERLOOMS_WEB_ALLOW_INSECURE_LOCAL: "true",
    };
if (localPreviewEnvironment)
  Object.assign(process.env, localPreviewEnvironment);

export default defineConfig({
  testDir: "./tests",
  fullyParallel: false,
  workers: 1,
  forbidOnly: Boolean(process.env.CI),
  retries: process.env.CI ? 1 : 0,
  reporter: "list",
  use: {
    baseURL: externalServer ?? "http://127.0.0.1:3100",
    trace: "retain-on-failure",
    screenshot: "only-on-failure",
    reducedMotion: "reduce",
    channel: process.env.PLAYWRIGHT_CHANNEL,
  },
  projects: [
    {
      name: "desktop",
      use: {
        ...devices["Desktop Chrome"],
        viewport: { width: 1440, height: 1000 },
      },
    },
    {
      name: "mobile",
      use: { ...devices["Pixel 7"], defaultBrowserType: "chromium" },
    },
  ],
  webServer: externalServer
    ? undefined
    : {
        command: "pnpm dev --hostname 127.0.0.1 --port 3100",
        url: "http://127.0.0.1:3100",
        env: localPreviewEnvironment,
        reuseExistingServer: !process.env.CI,
        timeout: 120_000,
      },
});
