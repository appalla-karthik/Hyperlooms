import { beforeEach, expect, it, vi } from "vitest";

vi.mock("@/lib/console-auth", () => ({
  apiFetch: vi.fn(),
  requireSameOrigin: vi.fn(),
}));
import { apiFetch, requireSameOrigin } from "@/lib/console-auth";
import { GET, POST } from "./route";

const call = vi.mocked(apiFetch);
const id = "a2ea0123-a042-4433-bc48-b2566c234aaa";
const origin = "https://example.test/api/console/circle/work";
function post(body: object) {
  return POST(
    new Request(origin, {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify(body),
    }),
  );
}

beforeEach(() => {
  vi.resetAllMocks();
  vi.mocked(requireSameOrigin).mockReturnValue(true);
});

it("rejects cross-origin writes and invalid commands before contacting the API", async () => {
  vi.mocked(requireSameOrigin).mockReturnValueOnce(false);
  expect((await post({ action: "STOP", batchId: id })).status).toBe(403);
  for (const body of [
    { action: "START", requestId: id, parts: 5 },
    { action: "RETRY", batchId: id },
    { action: "STOP", batchId: "../foo" },
  ]) {
    expect((await post(body)).status).toBe(400);
  }
  expect(call).not.toHaveBeenCalled();
});

it("forwards only the selected public batch size and replay key", async () => {
  call.mockResolvedValue(Response.json({ batchId: id }));
  const allowed = { action: "START", parts: 3, requestId: id };
  const res = await post({
    ...allowed,
    provider: "forged",
    credit: "forged",
    input: "forged",
  });
  expect(res.status).toBe(200);
  expect(res.headers.get("cache-control")).toContain("no-store");
  expect(call).toHaveBeenCalledWith(
    "/api/v1/circles/preview/work",
    expect.objectContaining({
      body: JSON.stringify({ action: "START", requestId: id, parts: 3 }),
    }),
  );
});

it("requires a session and isolates error bodies", async () => {
  call
    .mockResolvedValueOnce(null)
    .mockResolvedValueOnce(new Response("private", { status: 422 }));
  expect((await GET(new Request(origin))).status).toBe(401);
  const res = await post({ action: "START", parts: 2, requestId: id });
  expect(res.status).toBe(422);
  expect(await res.text()).toBe("");
});

it("downloads only the exact combined report", async () => {
  const query = origin + "?batchId=" + id + "&result=true";
  call
    .mockResolvedValueOnce(Response.json({ batchId: "other", fits: [] }))
    .mockResolvedValueOnce(Response.json({ batchId: id, fits: [{}, {}] }));
  expect((await GET(new Request(query))).status).toBe(503);
  const res = await GET(new Request(query));
  expect(res.headers.get("content-disposition")).toBe(
    'attachment; filename="hyperlooms-' + id + '.json"',
  );
  expect(res.headers.get("cache-control")).toContain("no-store");
});
