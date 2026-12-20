import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import * as oidc from "openid-client";
import { consoleError } from "../console-redirect";
import {
  matchesWebHost,
  oidcConfig,
  seal,
  settings,
  signupEnabled,
  transactionCookie,
} from "@/lib/console-auth";

export const runtime = "nodejs";

export async function GET(request: Request) {
  try {
    const registering =
      new URL(request.url).searchParams.get("mode") === "signup";
    const config = settings();
    if (!matchesWebHost(request, config.origin)) return consoleError("origin");
    if (registering && !signupEnabled()) return consoleError("private");
    const verifier = oidc.randomPKCECodeVerifier();
    const state = oidc.randomState();
    const nonce = oidc.randomNonce();
    const challenge = await oidc.calculatePKCECodeChallenge(verifier);
    // Render Free can take over a minute to wake Keycloak on the first visit.
    // Only initial discovery gets the extra time, never token exchanges.
    const authorization = oidc.buildAuthorizationUrl(await oidcConfig(120), {
      redirect_uri: `${config.origin}/auth/callback`,
      scope: "openid jobs:read jobs:write",
      prompt: registering ? "create" : "login",
      code_challenge: challenge,
      code_challenge_method: "S256",
      state,
      nonce,
    });
    (await cookies()).set(
      transactionCookie,
      seal({
        origin: config.origin,
        issuer: config.issuer,
        clientId: config.clientId,
        verifier,
        state,
        nonce,
        expiresAt: Date.now() + 900000,
      }),
      {
        httpOnly: true,
        secure: new URL(config.origin).protocol === "https:",
        sameSite: "lax",
        path: "/auth",
        maxAge: 900,
      },
    );
    return NextResponse.redirect(authorization, {
      status: 303,
      headers: { "Cache-Control": "no-store" },
    });
  } catch {
    return consoleError("unavailable");
  }
}
