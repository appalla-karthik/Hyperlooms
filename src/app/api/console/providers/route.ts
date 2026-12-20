import { apiFetch } from "@/lib/console-auth";

export const runtime = "nodejs";

export async function GET() {
  try {
    const response = await apiFetch("/api/v1/providers");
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
