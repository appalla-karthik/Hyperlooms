import { apiFetch, requireSameOrigin } from "@/lib/console-auth";

export const runtime = "nodejs";

type Context = { params: Promise<{ inviteId: string }> };

export async function DELETE(request: Request, context: Context) {
  if (!requireSameOrigin(request))
    return Response.json({ error: "Forbidden" }, { status: 403 });
  const { inviteId } = await context.params;
  if (!/^[0-9a-f]{8}(?:-[0-9a-f]{4}){3}-[0-9a-f]{12}$/i.test(inviteId))
    return Response.json({ error: "Invalid invitation ID" }, { status: 400 });
  try {
    const response = await apiFetch(`/api/v1/providers/invites/${inviteId}`, {
      method: "DELETE",
    });
    if (!response)
      return Response.json({ error: "Sign in required" }, { status: 401 });
    if (!response.ok)
      return Response.json(
        { error: `Control plane rejected the request (${response.status})` },
        { status: response.status },
      );
    return new Response(null, {
      status: 204,
      headers: { "Cache-Control": "no-store" },
    });
  } catch {
    return Response.json(
      { error: "Control plane unavailable" },
      { status: 503 },
    );
  }
}
