import { requireSameOrigin, settings } from "@/lib/console-auth";

// Only the configured control plane may be probed. Never proxy the health
// document, forward browser credentials or depend on a signed-in session.
export async function POST(request: Request) {
  if (!requireSameOrigin(request)) return new Response(null, { status: 403 });
  const { api } = settings();
  if (!api) return new Response(null, { status: 404 });
  try {
    const response = await fetch(new URL("/actuator/health", api), {
      signal: AbortSignal.timeout(10000),
      cache: "no-store",
      redirect: "error",
    });
    if (response.ok && (await response.json()).status === "UP")
      return new Response(null, { status: 204 });
  } catch {
    // A slow wake-up and a network outage look the same from the website.
  }
  return new Response(null, { status: 503 });
}
