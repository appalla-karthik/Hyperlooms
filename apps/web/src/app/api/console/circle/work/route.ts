import { apiFetch, requireSameOrigin } from "@/lib/console-auth";

export const runtime = "nodejs";
const path = "/api/v1/circles/preview/work";
const uuid = /^[0-9a-f]{8}-(?:[0-9a-f]{4}-){3}[0-9a-f]{12}$/i;
const valid = (value: unknown): value is string =>
  typeof value === "string" && uuid.test(value);

async function forward(query: string, body?: object, file?: string) {
  const headers = new Headers({ "Cache-Control": "private, no-store" });
  try {
    const response = await apiFetch(
      path + query,
      body
        ? {
            method: "POST",
            headers: { "Content-Type": "application/json" },
            body: JSON.stringify(body),
          }
        : {},
    );
    if (!response?.ok)
      return new Response(null, { status: response?.status ?? 401, headers });
    const data = await response.json();
    if (file) {
      if (data.batchId !== file || !Array.isArray(data.fits)) throw new Error();
      headers.set(
        "Content-Disposition",
        `attachment; filename="hyperlooms-${file}.json"`,
      );
    }
    return Response.json(data, { headers });
  } catch {
    return new Response(null, { status: 503, headers });
  }
}

export async function GET(request: Request) {
  const params = new URL(request.url).searchParams;
  const id = params.get("batchId");
  if (id === null && !params.has("result")) return forward("");
  if (!valid(id)) return new Response(null, { status: 400 });
  return params.get("result") === "true"
    ? forward(`?batchId=${id}&result=true`, undefined, id)
    : forward(`?batchId=${id}`);
}

export async function POST(request: Request) {
  if (!requireSameOrigin(request)) return new Response(null, { status: 403 });
  if (!request.headers.get("Content-Type")?.startsWith("application/json"))
    return new Response(null, { status: 415 });
  const { action, batchId, requestId, parts } =
    (await request.json().catch(() => null)) ?? {};
  if (action === "START" && valid(requestId) && [2, 3, 4].includes(parts))
    return forward("", { action, requestId, parts });
  if (action === "RETRY" && valid(requestId) && valid(batchId))
    return forward("", { action, requestId, batchId });
  if (action === "STOP" && valid(batchId))
    return forward("", { action, batchId });
  return new Response(null, { status: 400 });
}
