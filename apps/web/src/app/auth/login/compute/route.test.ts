import { afterEach, expect, it, vi } from "vitest";
import { POST } from "./route";

vi.mock("@/lib/console-auth", () => ({
  requireSameOrigin: (request: Request) =>
    request.headers.get("origin") === "https://web.example",
  settings: () => ({ api: "https://api.example" }),
}));

afterEach(() => vi.unstubAllGlobals());

it("only checks configured health and returns no upstream data", async () => {
  const fetcher = vi
    .fn()
    .mockResolvedValueOnce(Response.json({ status: "UP", details: "private" }))
    .mockResolvedValueOnce(Response.json({ status: "DOWN" }))
    .mockResolvedValueOnce(new Response("<html>Loading</html>"))
    .mockRejectedValueOnce(new Error("timeout"));
  vi.stubGlobal("fetch", fetcher);
  const check = (origin = "https://web.example") =>
    POST(
      new Request(
        "https://web.example/auth/login/compute?url=https://other.example",
        { method: "POST", headers: { origin } },
      ),
    );
  expect((await check("https://other.example")).status).toBe(403);
  expect(fetcher).not.toHaveBeenCalled();
  const ready = await check();
  expect(ready.status).toBe(204);
  expect(await ready.text()).toBe("");
  expect(fetcher.mock.calls[0]?.[0]?.href).toBe(
    "https://api.example/actuator/health",
  );
  for (let i = 0; i < 3; i++) expect((await check()).status).toBe(503);
});
