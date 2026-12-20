import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import * as oidc from "openid-client";
import { consoleError } from "../../console-redirect";
import {
  matchesWebHost,
  requireSameOrigin,
  oidcConfig,
  seal,
  settings,
  signupEnabled,
  transactionCookie,
} from "@/lib/console-auth";

export const runtime = "nodejs";

// The ordinary navigation remains available when JavaScript is disabled.
export function GET(request: Request) {
  return begin(request, false);
}

export async function POST(request: Request) {
  if (!requireSameOrigin(request)) return new Response(null, { status: 403 });
  return begin(request, true);
}

async function begin(request: Request, interactive: boolean) {
  const headers = { "Cache-Control": "no-store" };
  function failure(reason: Parameters<typeof consoleError>[0]) {
    if (!interactive) return consoleError(reason);
    return Response.json(
      { reason },
      { status: reason === "unavailable" ? 503 : 400, headers },
    );
  }
  try {
    const registering =
      new URL(request.url).searchParams.get("mode") === "signup";
    const config = settings();
    if (!matchesWebHost(request, config.origin)) return failure("origin");
    if (registering && !signupEnabled()) return failure("private");
    const verifier = oidc.randomPKCECodeVerifier();
    const state = oidc.randomState();
    const nonce = oidc.randomNonce();
    const challenge = await oidc.calculatePKCECodeChallenge(verifier);
    // Short attempts fit behind the hosting proxy. The waiting page can retry
    // discovery safely before a transaction is issued.
    const authorization = oidc.buildAuthorizationUrl(
      await oidcConfig(interactive ? 10 : 120),
      {
        redirect_uri: `${config.origin}/auth/callback`,
        scope: "openid jobs:read jobs:write",
        prompt: registering ? "create" : "login",
        code_challenge: challenge,
        code_challenge_method: "S256",
        state,
        nonce,
      },
    );
    if (authorization.origin !== new URL(config.issuer).origin)
      return failure("unavailable");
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
    return interactive
      ? Response.json({ authorization: authorization.href }, { headers })
      : NextResponse.redirect(authorization, { status: 303, headers });
  } catch {
    return failure("unavailable");
  }
}
