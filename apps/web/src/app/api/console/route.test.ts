import { beforeEach, expect, it, vi } from "vitest";
import { apiFetch, requireSameOrigin } from "@/lib/console-auth";
import { POST } from "./route";

vi.mock("@/lib/console-auth", () => ({
  apiFetch: vi.fn(),
  requireSameOrigin: vi.fn(),
}));
const api = vi.mocked(apiFetch);
const recipeId = "00000000-0000-4000-8000-000000000001";
const targetNodeId = "00000000-0000-4000-8000-000000000002";
function send(node: unknown) {
  return POST(
    new Request("http://localhost/api/console", {
      method: "POST",
      headers: { "content-type": "application/json" },
      body: JSON.stringify({
        recipeId,
        targetNodeId: node,
        input: { epochs: 20 },
      }),
    }),
  );
}
beforeEach(() => {
  api.mockReset();
  vi.mocked(requireSameOrigin).mockReturnValue(true);
});
it("preserves the target when creating and staging a private job", async () => {
  const jobId = "00000000-0000-4000-8000-000000000003";
  api
    .mockResolvedValueOnce(Response.json({ jobId }))
    .mockImplementation(async () => new Response(null, { status: 200 }));
  expect((await send(targetNodeId)).status).toBe(201);
  expect(JSON.parse(String(api.mock.calls[0]?.[1]?.body))).toMatchObject({
    recipeId,
    targetNodeId,
  });
  expect(api.mock.calls.map(([path]) => path)).toEqual([
    "/api/v1/jobs",
    "/api/v1/jobs/" + jobId + "/inputs/manifest",
    "/api/v1/jobs/" + jobId + "/inputs/files?path=request.json",
    "/api/v1/jobs/" + jobId + "/queue",
  ]);
});
it("never retries a rejected target as a shared job", async () => {
  expect((await send(null)).status).toBe(400);
  expect(api).not.toHaveBeenCalled();
  api.mockResolvedValueOnce(new Response(null, { status: 404 }));
  expect((await send(targetNodeId)).status).toBe(409);
  expect(api).toHaveBeenCalledTimes(1);
});
