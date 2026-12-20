import { afterEach, beforeEach, expect, it, vi } from "vitest";
import { GET as login, POST as begin } from "./login/start/route";
import { GET as callback } from "./callback/route";
import { POST as logout } from "./logout/route";
import {
  apiFetch,
  seal,
  settings,
  signupEnabled,
  sessionToken,
  hasSession,
  clearSession,
  unseal,
} from "@/lib/console-auth";
import {
  authorizationCodeGrant,
  discovery,
  refreshTokenGrant,
  ResponseBodyError,
} from "openid-client";

const site = "https://site.example";
const issuer = "https://id.example/realms/hyperlooms";
const jar = new Map<string, string>();
vi.mock("server-only", () => ({}));
vi.mock("next/headers", () => ({
  cookies: async () => ({
    get: (name: string) => ({ value: jar.get(name) }),
    set: (name: string, value: string) => jar.set(name, value),
    delete: (key: string | { name: string }) =>
      jar.delete(typeof key === "string" ? key : key.name),
  }),
}));
vi.mock("openid-client", () => ({
  discovery: vi.fn(async () => ({
    serverMetadata: () => ({ end_session_endpoint: issuer + "/logout" }),
  })),
  None: () => undefined,
  randomPKCECodeVerifier: () => "verifier",
  randomState: () => "state",
  randomNonce: () => "nonce",
  calculatePKCECodeChallenge: async () => "challenge",
  buildAuthorizationUrl: (_config: unknown, options: Record<string, string>) =>
    new URL(issuer + "/auth?" + new URLSearchParams(options)),
  ResponseBodyError: class extends Error {
    error = "invalid_grant";
  },
  refreshTokenGrant: vi.fn(async () => ({
    access_token: "renewed",
    refresh_token: "rotated",
    expires_in: 300,
  })),
  authorizationCodeGrant: vi.fn(async () => ({
    claims: () => ({ sub: "subject" }),
    id_token: "test.id.token",
    access_token: "test-access",
    refresh_token: "original",
    expires_in: 300,
  })),
}));

beforeEach(() => {
  vi.stubEnv("HYPERLOOMS_WEB_ORIGIN", site);
  vi.stubEnv("HYPERLOOMS_WEB_OIDC_ISSUER", issuer);
  vi.stubEnv("HYPERLOOMS_WEB_OIDC_CLIENT_ID", "hyperlooms-web");
  vi.stubEnv("HYPERLOOMS_WEB_API_ORIGIN", undefined);
  vi.stubEnv("HYPERLOOMS_WEB_SIGNUP_ENABLED", undefined);
  vi.stubEnv(
    "HYPERLOOMS_WEB_SESSION_KEY",
    Buffer.alloc(32, 1).toString("base64"),
  );
  jar.set(
    "hl_oidc",
    seal({
      origin: site,
      issuer,
      clientId: "hyperlooms-web",
      state: "state",
      nonce: "nonce",
      verifier: "verifier",
      expiresAt: Date.now() + 60000,
    }),
  );
});
afterEach(() => {
  vi.useRealTimers();
  vi.unstubAllEnvs();
  vi.clearAllMocks();
  jar.clear();
});

it("keeps public signup closed by default on HTTPS", async () => {
  expect(signupEnabled()).toBe(false);
  const response = await login(new Request(site + "/auth/login?mode=signup"));
  expect(response.headers.get("location")).toBe("/console?auth=private");
  expect(discovery).not.toHaveBeenCalled();
});

it.each([
  ["", "login"],
  ["?mode=signup", "create"],
])(
  "allows a cold identity service to start for /auth/login%s",
  async (query, prompt) => {
    vi.stubEnv("HYPERLOOMS_WEB_SIGNUP_ENABLED", "true");
    const response = await login(new Request(site + "/auth/login" + query));
    expect(response.status).toBe(303);
    const redirect = new URL(response.headers.get("location")!);
    expect(redirect.searchParams.get("prompt")).toBe(prompt);
    expect(redirect.searchParams.get("redirect_uri")).toBe(
      site + "/auth/callback",
    );
    expect(vi.mocked(discovery).mock.calls[0]?.[4]?.timeout).toBe(120);
  },
);

it("uses the registered callback behind TLS termination and signs out without an API", async () => {
  const response = await callback(
    new Request("http://localhost:3000/auth/callback?code=a&state=state", {
      headers: { host: "site.example", "x-forwarded-host": "attacker.invalid" },
    }),
  );
  expect(vi.mocked(authorizationCodeGrant).mock.calls[0]?.[1].toString()).toBe(
    site + "/auth/callback?code=a&state=state",
  );
  expect(vi.mocked(discovery).mock.calls[0]?.[4]?.timeout).toBe(65);
  expect(response.headers.get("location")).toBe(site + "/console");
  expect(jar.has("hl_oidc")).toBe(false);
  expect(jar.has("hl_session")).toBe(true);
  await expect(apiFetch("/api/v1/jobs")).rejects.toThrow("Compute API");
  const forbidden = await logout(
    new Request(site + "/auth/logout", {
      method: "POST",
      headers: { origin: "https://attacker.invalid" },
    }),
  );
  expect(forbidden.status).toBe(403);
  expect(jar.has("hl_session")).toBe(true);
  const result = await logout(
    new Request(site + "/auth/logout", {
      method: "POST",
      headers: { origin: site },
    }),
  );
  expect(await result.text()).toContain(issuer + "/logout");
  expect(jar.has("hl_session")).toBe(false);
  expect(jar.has("hl_logout")).toBe(false);
});

it("rejects a foreign callback host before exchanging a code", async () => {
  const response = await callback(
    new Request("https://other.example/auth/callback?code=a", {
      headers: { "x-forwarded-host": "site.example" },
    }),
  );
  expect(response.status).toBe(400);
  expect(authorizationCodeGrant).not.toHaveBeenCalled();
});

it("rejects a callback if the issuer changed mid-login", async () => {
  vi.stubEnv("HYPERLOOMS_WEB_OIDC_ISSUER", issuer + "-dev");
  expect((await callback(new Request(site + "/auth/callback"))).status).toBe(
    400,
  );
  expect(authorizationCodeGrant).not.toHaveBeenCalled();
});

it("detects an invalid session key before sending the user to Keycloak", () => {
  vi.stubEnv("HYPERLOOMS_WEB_SESSION_KEY", "too-short");
  expect(settings).toThrow("SESSION_KEY");
});

async function signIn() {
  vi.useFakeTimers();
  const response = await callback(
    new Request(site + "/auth/callback?state=state&code=a"),
  );
  expect(response.status).toBe(303);
  expect(await hasSession()).toBe(true);
  expect(await sessionToken()).toBe("test-access");
}

it("renews simultaneous requests only once and uses the rotated grant next time", async () => {
  await signIn();
  expect(Object.keys(unseal<object>(jar.get("hl_session"))!).sort()).toEqual([
    "expiresAt",
    "sessionId",
  ]);
  vi.advanceTimersByTime(260000);
  expect(
    await Promise.all([sessionToken(), sessionToken(), sessionToken()]),
  ).toEqual(["renewed", "renewed", "renewed"]);
  expect(refreshTokenGrant).toHaveBeenCalledTimes(1);
  expect(vi.mocked(refreshTokenGrant).mock.calls[0]?.[1]).toBe("original");
  vi.advanceTimersByTime(301000);
  expect(await sessionToken()).toBe("renewed");
  expect(vi.mocked(refreshTokenGrant).mock.calls[1]?.[1]).toBe("rotated");
  vi.advanceTimersByTime(8 * 3600000);
  expect(await sessionToken()).toBeNull();
});

it("retains a session across temporary errors and backs off before retrying", async () => {
  await signIn();
  vi.advanceTimersByTime(301000);
  vi.mocked(refreshTokenGrant).mockRejectedValueOnce(new Error("offline"));
  await expect(sessionToken()).rejects.toThrow("temporarily unavailable");
  await expect(sessionToken()).rejects.toThrow("temporarily unavailable");
  expect(refreshTokenGrant).toHaveBeenCalledTimes(1);
  expect(await hasSession()).toBe(true);
  vi.advanceTimersByTime(9000);
  expect(await sessionToken()).toBe("renewed");
});

it("invalidates the session if Keycloak rejects the grant", async () => {
  await signIn();
  vi.advanceTimersByTime(301000);
  vi.mocked(refreshTokenGrant).mockRejectedValueOnce(
    Object.create(ResponseBodyError.prototype, {
      error: { value: "invalid_grant" },
    }),
  );
  expect(await sessionToken()).toBeNull();
  expect(await hasSession()).toBe(false);
});

it("does not revive a logged-out session when a renewal finishes late", async () => {
  await signIn();
  const cookie = jar.get("hl_session")!;
  vi.advanceTimersByTime(301000);
  vi.mocked(refreshTokenGrant).mockImplementationOnce(async () => {
    await clearSession();
    return { access_token: "late", expires_in: 300 } as Awaited<
      ReturnType<typeof refreshTokenGrant>
    >;
  });
  expect(await sessionToken()).toBeNull();
  jar.set("hl_session", cookie);
  expect(await hasSession()).toBe(false);
});

it("issues exactly one transaction after discovery recovers and preserves signup", async () => {
  vi.stubEnv("HYPERLOOMS_WEB_SIGNUP_ENABLED", "true");
  jar.clear();
  const request = () =>
    new Request(site + "/auth/login/start?mode=signup", {
      method: "POST",
      headers: { origin: site },
    });
  vi.mocked(discovery).mockRejectedValueOnce(new Error("cold"));
  expect((await begin(request())).status).toBe(503);
  expect(jar.has("hl_oidc")).toBe(false);
  const reply = await begin(request());
  expect(reply.headers.get("cache-control")).toBe("no-store");
  const url = new URL((await reply.json()).authorization);
  expect(url.searchParams.get("prompt")).toBe("create");
  expect(url.searchParams.get("redirect_uri")).toBe(site + "/auth/callback");
  expect(jar.has("hl_oidc")).toBe(true);
});

it("blocks cross-origin attempts to start sign-in", async () => {
  const response = await begin(
    new Request(site + "/auth/login/start", {
      method: "POST",
      headers: { origin: "https://other.example" },
    }),
  );
  expect(response.status).toBe(403);
  expect(discovery).not.toHaveBeenCalled();
});
