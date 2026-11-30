import { apiFetch, requireSameOrigin } from "@/lib/console-auth";

export const runtime = "nodejs";

export async function GET() {
  try {
    const response = await apiFetch("/api/v1/providers/invites");
    if (!response)
      return Response.json({ error: "Sign in required" }, { status: 401 });
    if (!response.ok)
      return Response.json(
        { error: `Control plane rejected the request (${response.status})` },
        { status: response.status },
      );
    return Response.json(await response.json(), {
      headers: { "Cache-Control": "no-store" },
    });
  } catch {
    return Response.json(
      { error: "Control plane unavailable" },
      { status: 503 },
    );
  }
}

export async function POST(request: Request) {
  if (!requireSameOrigin(request))
    return Response.json({ error: "Forbidden" }, { status: 403 });

  try {
    const response = await apiFetch("/api/v1/providers/invites", {
      method: "POST",
    });
    if (!response)
      return Response.json({ error: "Sign in required" }, { status: 401 });
    if (!response.ok)
      return Response.json(
        { error: `Control plane rejected the request (${response.status})` },
        { status: response.status },
      );
    return Response.json(await response.json(), {
      status: 201,
      headers: { "Cache-Control": "no-store" },
    });
  } catch {
    return Response.json(
      { error: "Control plane unavailable" },
      { status: 503 },
    );
  }
}
