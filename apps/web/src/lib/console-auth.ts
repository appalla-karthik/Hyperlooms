import "server-only";

import { createCipheriv, createDecipheriv, randomBytes } from "node:crypto";
import { cookies } from "next/headers";
import * as oidc from "openid-client";

const sessionCookie = "hl_session";
const logoutCookie = "hl_logout";
const logoutPath = "/auth/logout";
const signedOutCookie = "hl_signed_out";

export async function recentlySignedOut() {
  return (await cookies()).get(signedOutCookie)?.value === "1";
}
export const transactionCookie = "hl_oidc";

type Envelope = { accessToken?: string; sessionId?: string; expiresAt: number };
type Session = {
  accessToken: string;
  refreshToken: string;
  subject: string;
  issuer: string;
  clientId: string;
  origin: string;
  renewAt: number;
  expiresAt: number;
  retryAt: number;
  pending?: Promise<string | null>;
};

// One Node process serves this private preview. Share the cache across Next
// route bundles. The browser only gets an encrypted, random session handle.
// A restart signs out these sessions. Never fall back to an expired token.
const web = globalThis as typeof globalThis & {
  hyperloomsSessions?: Map<string, Session>;
};
const sessions = (web.hyperloomsSessions ??= new Map<string, Session>());
const maxSessionAge = 8 * 60 * 60;
const maxSessions = 512;

function removeExpired() {
  const now = Date.now();
  for (const [id, session] of sessions) {
    if (session.expiresAt <= now) sessions.delete(id);
  }
}

function validFor(seconds: number) {
  if (!Number.isFinite(seconds) || seconds <= 0)
    throw new Error("Invalid token lifetime");
  return Math.min(Math.floor(seconds), 3600);
}

function renewAt(seconds: number) {
  const lifetime = validFor(seconds);
  return Date.now() + (lifetime - Math.min(45, lifetime / 4)) * 1000;
}
export type LoginTransaction = {
  origin: string;
  issuer: string;
  clientId: string;
  verifier: string;
  state: string;
  nonce: string;
  expiresAt: number;
};

export function signupEnabled() {
  const enabled = process.env.HYPERLOOMS_WEB_SIGNUP_ENABLED;
  if (enabled !== undefined) return enabled === "true";
  return (
    process.env.HYPERLOOMS_WEB_ALLOW_INSECURE_LOCAL === "true" &&
    /^http:\/\/(localhost|127\.0\.0\.1)(:\d+)?$/.test(
      process.env.HYPERLOOMS_WEB_ORIGIN ?? "",
    )
  );
}

export function settings() {
  const origin = process.env.HYPERLOOMS_WEB_ORIGIN;
  const issuer = process.env.HYPERLOOMS_WEB_OIDC_ISSUER;
  const clientId = process.env.HYPERLOOMS_WEB_OIDC_CLIENT_ID;
  const api = process.env.HYPERLOOMS_WEB_API_ORIGIN || undefined;
  if (!origin || !issuer || !clientId) {
    throw new Error("Requester console is not configured");
  }
  key();
  for (const address of [origin, issuer, ...(api ? [api] : [])]) {
    const url = new URL(address);
    const local = ["localhost", "127.0.0.1"].includes(url.hostname);
    if (
      url.username ||
      url.password ||
      url.search ||
      url.hash ||
      (address !== issuer && url.origin !== address) ||
      (url.protocol !== "https:" &&
        !(
          url.protocol === "http:" &&
          local &&
          process.env.HYPERLOOMS_WEB_ALLOW_INSECURE_LOCAL === "true"
        ))
    ) {
      throw new Error(
        "Console endpoints must use HTTPS, except explicit loopback development",
      );
    }
  }
  return { origin, issuer, clientId, api };
}

// Behind TLS termination Next.js can see an internal URL. Never construct
// redirect targets from forwarded headers or accept a different site's cookie.
export function matchesWebHost(request: Request, origin: string) {
  const host = request.headers.get("host") ?? new URL(request.url).host;
  return host.toLowerCase() === new URL(origin).host;
}

function key(): Buffer {
  const encoded = process.env.HYPERLOOMS_WEB_SESSION_KEY;
  const decoded = encoded ? Buffer.from(encoded, "base64") : Buffer.alloc(0);
  if (decoded.length !== 32)
    throw new Error(
      "HYPERLOOMS_WEB_SESSION_KEY must be 32 random base64 bytes",
    );
  return decoded;
}

export function seal(value: object): string {
  const iv = randomBytes(12);
  const cipher = createCipheriv("aes-256-gcm", key(), iv);
  const body = Buffer.concat([
    cipher.update(JSON.stringify(value), "utf8"),
    cipher.final(),
  ]);
  return Buffer.concat([iv, cipher.getAuthTag(), body]).toString("base64url");
}

export function unseal<T>(encoded: string | undefined): T | null {
  if (!encoded || encoded.length > 6000) return null;
  try {
    const raw = Buffer.from(encoded, "base64url");
    if (raw.length < 29) return null;
    const decipher = createDecipheriv(
      "aes-256-gcm",
      key(),
      raw.subarray(0, 12),
    );
    decipher.setAuthTag(raw.subarray(12, 28));
    return JSON.parse(
      Buffer.concat([
        decipher.update(raw.subarray(28)),
        decipher.final(),
      ]).toString(),
    ) as T;
  } catch {
    return null;
  }
}

export async function oidcConfig(httpsTimeoutSeconds = 65) {
  const config = settings();
  const issuer = new URL(config.issuer);
  return oidc.discovery(
    issuer,
    config.clientId,
    undefined,
    oidc.None(),
    issuer.protocol === "http:"
      ? { execute: [oidc.allowInsecureRequests], timeout: 10 }
      : { timeout: httpsTimeoutSeconds },
  );
}

async function readSession() {
  const stored = unseal<Envelope>((await cookies()).get(sessionCookie)?.value);
  if (
    !stored ||
    !Number.isFinite(stored.expiresAt) ||
    stored.expiresAt <= Date.now()
  )
    return null;
  if (!stored.sessionId) {
    // Existing access-only cookies remain usable until the original expiry.
    return typeof stored.accessToken === "string" &&
      stored.expiresAt > Date.now() + 5000
      ? { token: stored.accessToken }
      : null;
  }
  const session = sessions.get(stored.sessionId);
  if (!session || session.expiresAt <= Date.now()) return null;
  const config = settings();
  if (
    session.issuer !== config.issuer ||
    session.clientId !== config.clientId ||
    session.origin !== config.origin
  )
    return null;
  return { id: stored.sessionId, session };
}

// Rendering a page must not mutate cookies or depend on a warm identity service.
export async function hasSession() {
  return Boolean(await readSession());
}

async function renew(id: string, session: Session) {
  try {
    const tokens = await oidc.refreshTokenGrant(
      await oidcConfig(),
      session.refreshToken,
    );
    // Logout and replacement must win over a late grant.
    if (sessions.get(id) !== session || session.expiresAt <= Date.now())
      return null;
    if (tokens.id_token && tokens.claims()?.sub !== session.subject) {
      sessions.delete(id);
      return null;
    }
    if (!tokens.access_token || !tokens.expires_in)
      throw new Error("Incomplete refresh response");
    session.renewAt = renewAt(tokens.expires_in);
    session.accessToken = tokens.access_token;
    session.refreshToken = tokens.refresh_token || session.refreshToken;
    session.retryAt = 0;
    return session.accessToken;
  } catch (error) {
    if (
      error instanceof oidc.ResponseBodyError &&
      error.error === "invalid_grant"
    ) {
      sessions.delete(id);
      return null;
    }
    // A timeout or a temporary upstream error is not a sign-out.
    session.retryAt = Date.now() + 8000;
    throw new Error("Session renewal temporarily unavailable");
  } finally {
    session.pending = undefined;
  }
}

export async function sessionToken(): Promise<string | null> {
  const stored = await readSession();
  if (!stored) return null;
  if (!stored.session) return stored.token;
  const { id, session } = stored;
  if (session.renewAt > Date.now()) return session.accessToken;
  if (session.retryAt > Date.now())
    throw new Error("Session renewal temporarily unavailable");
  // Jobs, recipes and machines poll together. Rotate the token only once.
  return (session.pending ??= renew(id, session));
}

export async function setSession(
  accessToken: string,
  expiresIn: number,
  idToken: string,
  refreshToken?: string,
  subject?: string,
) {
  const config = settings();
  const jar = await cookies();
  const secure = new URL(config.origin).protocol === "https:";
  const previous = unseal<Envelope>(jar.get(sessionCookie)?.value);
  const renewable = Boolean(refreshToken && subject);
  const age = renewable ? maxSessionAge : validFor(expiresIn) - 15;
  if (age <= 0) throw new Error("Identity provider returned an expired token");
  const expiresAt = Date.now() + age * 1000;
  let envelope: Envelope = { accessToken, expiresAt };
  if (refreshToken && subject) {
    removeExpired();
    if (
      sessions.size >= maxSessions &&
      !sessions.has(previous?.sessionId ?? "")
    ) {
      throw new Error("Session capacity reached");
    }
    const sessionId = randomBytes(32).toString("base64url");
    sessions.set(sessionId, {
      issuer: config.issuer,
      clientId: config.clientId,
      origin: config.origin,
      subject,
      accessToken,
      refreshToken,
      expiresAt,
      renewAt: renewAt(expiresIn),
      retryAt: 0,
    });
    envelope = { sessionId, expiresAt };
  }
  if (previous?.sessionId) sessions.delete(previous.sessionId);
  jar.delete({ name: signedOutCookie, path: "/console" });
  jar.set(sessionCookie, seal(envelope), {
    httpOnly: true,
    secure,
    sameSite: "lax",
    path: "/",
    maxAge: age,
  });
  // Keep the ID token separate from the API cookie and only send it on sign-out.
  jar.set(logoutCookie, seal({ idToken }), {
    httpOnly: true,
    secure,
    sameSite: "lax",
    path: logoutPath,
    maxAge: age,
  });
}

export async function clearSession() {
  const jar = await cookies();
  const hint = unseal<{ idToken: string }>(jar.get(logoutCookie)?.value);
  const stored = unseal<Envelope>(jar.get(sessionCookie)?.value);
  if (stored?.sessionId) sessions.delete(stored.sessionId);
  jar.delete(sessionCookie);
  jar.delete({ name: transactionCookie, path: "/auth" });
  jar.delete({ name: logoutCookie, path: logoutPath });
  // Brief UI feedback after the provider redirects back to the fixed console URL.
  jar.set(signedOutCookie, "1", {
    path: "/console",
    httpOnly: true,
    secure: new URL(settings().origin).protocol === "https:",
    sameSite: "lax",
    maxAge: 90,
  });
  return hint?.idToken;
}

export function requireSameOrigin(request: Request): boolean {
  try {
    return request.headers.get("origin") === settings().origin;
  } catch {
    return false;
  }
}

export async function apiFetch(path: string, init: RequestInit = {}) {
  const token = await sessionToken();
  if (!token) return null;
  const { api } = settings();
  if (!api) throw new Error("Compute API is not configured");
  return fetch(new URL(path, api), {
    ...init,
    cache: "no-store",
    signal: AbortSignal.timeout(15000),
    headers: { ...init.headers, Authorization: `Bearer ${token}` },
  });
}
