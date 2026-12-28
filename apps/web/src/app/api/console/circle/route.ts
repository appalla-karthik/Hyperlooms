import { apiFetch, requireSameOrigin } from "@/lib/console-auth";

export const runtime = "nodejs";
const headers = { "Cache-Control": "private, no-store" };

async function forward(body?: object, pool = false) {
  try {
    const res = await apiFetch(
      "/api/v1/circles/preview" + (pool ? "?view=pool" : ""),
      body
        ? {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(body),
          }
        : {},
    );
    if (!res?.ok)
      return new Response(null, { status: res?.status ?? 401, headers });
    const data = await res.json();
    // Older cores ignore the view parameter and may return the operator board.
    if (pool && (typeof data?.enabled !== "boolean" || "reviews" in data))
      return new Response(null, { status: 503, headers });
    return Response.json(data, { headers });
  } catch {
    return new Response(null, { status: 503, headers });
  }
}

export async function GET(request: Request) {
  return forward(
    undefined,
    new URL(request.url).searchParams.get("view") === "pool",
  );
}

const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;

export async function POST(request: Request) {
  if (!requireSameOrigin(request)) return new Response(null, { status: 403 });
  if (!request.headers.get("Content-Type")?.startsWith("application/json"))
    return new Response(null, { status: 415 });
  const { action, revision, requestId, pin } =
    (await request.json().catch(() => null)) ?? {};
  if (
    action === "JOIN" ||
    action === "LEAVE" ||
    action === "SHARE_ACTIVITY" ||
    action === "HIDE_ACTIVITY"
  )
    return forward({ action });
  if (
    (action === "APPROVE" || action === "REVOKE") &&
    typeof revision === "string" &&
    uuid.test(revision)
  )
    return forward({ action, revision });
  if (
    action === "RUN" &&
    typeof requestId === "string" &&
    uuid.test(requestId) &&
    (pin == null || (typeof pin === "string" && uuid.test(pin)))
  )
    return forward({ action, requestId, pin });
  return new Response(null, { status: 400 });
}
