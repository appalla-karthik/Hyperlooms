import { cookies } from "next/headers";
import { NextResponse } from "next/server";
import * as oidc from "openid-client";
import { consoleError } from "../console-redirect";
import {
  LoginTransaction,
  matchesWebHost,
  oidcConfig,
  setSession,
  settings,
  transactionCookie,
  unseal,
} from "@/lib/console-auth";

export const runtime = "nodejs";

export async function GET(request: Request) {
  const saved = unseal<LoginTransaction>(
    (await cookies()).get(transactionCookie)?.value,
  );
  (await cookies()).delete({ name: transactionCookie, path: "/auth" });
  if (
    !saved ||
    !saved.verifier ||
    !saved.state ||
    !saved.nonce ||
    saved.expiresAt <= Date.now()
  ) {
    return consoleError("expired");
  }
  try {
    const config = settings();
    const incoming = new URL(request.url);
    if (
      !matchesWebHost(request, config.origin) ||
      incoming.pathname !== "/auth/callback" ||
      saved.origin !== config.origin ||
      saved.issuer !== config.issuer ||
      saved.clientId !== config.clientId
    ) {
      return NextResponse.json(
        { error: "Invalid callback origin" },
        { status: 400 },
      );
    }
    const callback = new URL("/auth/callback", config.origin);
    callback.search = incoming.search;
    const tokens = await oidc.authorizationCodeGrant(
      await oidcConfig(),
      callback,
      {
        pkceCodeVerifier: saved.verifier,
        expectedState: saved.state,
        expectedNonce: saved.nonce,
        idTokenExpected: true,
      },
    );
    if (
      !tokens.claims()?.sub ||
      !tokens.id_token ||
      !tokens.access_token ||
      !tokens.expires_in
    ) {
      throw new Error("Identity token is incomplete");
    }
    await setSession(
      tokens.access_token,
      tokens.expires_in,
      tokens.id_token,
      tokens.refresh_token,
      tokens.claims()?.sub,
    );
    return NextResponse.redirect(new URL("/console", config.origin), {
      status: 303,
      headers: {
        "Cache-Control": "no-store",
        "Referrer-Policy": "no-referrer",
      },
    });
  } catch {
    return consoleError("failed");
  }
}
