import { randomBytes } from "node:crypto";
import { NextResponse } from "next/server";
import {
  clearSession,
  oidcConfig,
  requireSameOrigin,
  settings,
} from "@/lib/console-auth";

export async function POST(request: Request) {
  if (!requireSameOrigin(request))
    return new Response("Forbidden", { status: 403 });
  const hint = await clearSession();
  const { origin, issuer } = settings();
  const back = new URL("/console", origin).href;
  const localLogout = () => NextResponse.redirect(back, { status: 303 });
  if (!hint || !/^[A-Za-z0-9_.-]+$/.test(hint)) return localLogout();
  try {
    const endpoint = (await oidcConfig()).serverMetadata().end_session_endpoint;
    if (!endpoint || new URL(endpoint).origin !== new URL(issuer).origin)
      return localLogout();
    // POST keeps the ID token out of browser history and URL logs.
    const nonce = randomBytes(18).toString("base64");
    const target = new URL(endpoint);
    const escape = (url: string) =>
      url.replaceAll("&", "&amp;").replaceAll('"', "&quot;");
    return new Response(
      `<!doctype html><html lang="en"><meta charset="utf-8">
      <meta name="color-scheme" content="dark"><title>Signing out - Hyperlooms</title>
      <form method="post" action="${escape(target.href)}">
        <input type="hidden" name="id_token_hint" value="${hint}">
        <input type="hidden" name="post_logout_redirect_uri" value="${escape(back)}">
        <noscript><button>Finish signing out</button></noscript>
      </form><script nonce="${nonce}">document.forms[0].submit()</script></html>`,
      {
        headers: {
          "Content-Type": "text/html; charset=utf-8",
          "Cache-Control": "no-store",
          "Referrer-Policy": "no-referrer",
          "Content-Security-Policy": `default-src 'none'; base-uri 'none'; frame-ancestors 'none'; form-action ${target.origin} 'self'; script-src 'nonce-${nonce}'`,
        },
      },
    );
  } catch {
    // The app session must close even if the identity service is unavailable.
    return localLogout();
  }
}
