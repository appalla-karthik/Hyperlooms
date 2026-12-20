import { apiFetch, requireSameOrigin } from "@/lib/console-auth";

export const runtime = "nodejs";

type Context = { params: Promise<{ nodeId: string }> };

export async function PATCH(request: Request, context: Context) {
  if (!requireSameOrigin(request))
    return Response.json({ error: "Forbidden" }, { status: 403 });

  const { nodeId } = await context.params;
  if (!/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(nodeId))
    return Response.json({ error: "Invalid node ID" }, { status: 400 });

  let displayName: string;
  try {
    const body = await request.text();
    if (body.length > 512) throw new Error("Request too large");
    const parsed: unknown = JSON.parse(body);
    if (
      typeof parsed !== "object" ||
      parsed === null ||
      !("displayName" in parsed) ||
      typeof parsed.displayName !== "string" ||
      parsed.displayName.length > 128
    )
      throw new Error("Invalid machine name");
    displayName = parsed.displayName;
  } catch {
    return Response.json({ error: "Invalid machine name" }, { status: 400 });
  }

  try {
    const response = await apiFetch(`/api/v1/providers/${nodeId}/name`, {
      method: "PATCH",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ displayName }),
    });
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
