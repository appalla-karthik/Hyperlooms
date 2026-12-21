import { apiFetch, requireSameOrigin } from "@/lib/console-auth";

export const runtime = "nodejs";
const headers = { "Cache-Control": "private, no-store" };

async function forward(path: string, body?: object) {
  try {
    const res = await apiFetch(
      "/api/v1/providers/" + path,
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
    return Response.json(await res.json(), { headers });
  } catch {
    return new Response(null, { status: 503, headers });
  }
}

export async function GET() {
  return forward("reviews");
}

export async function POST(request: Request) {
  if (!requireSameOrigin(request)) return new Response(null, { status: 403 });
  if (!request.headers.get("Content-Type")?.startsWith("application/json"))
    return new Response(null, { status: 415 });
  const body = await request.json().catch(() => null);
  if (
    typeof body?.challenge === "string" &&
    /^[a-f0-9]{64}$/.test(body.challenge)
  )
    return forward("authorize", { challenge: body.challenge });
  if (
    typeof body?.node !== "string" ||
    typeof body.revision !== "string" ||
    !["APPROVED", "REJECTED", "SUSPENDED", "REVOKED"].includes(body.decision) ||
    typeof body.reason !== "string" ||
    body.reason.length > 200
  )
    return new Response(null, { status: 400 });
  const { node, revision, decision, reason } = body;
  return forward("reviews", { node, revision, decision, reason });
}
