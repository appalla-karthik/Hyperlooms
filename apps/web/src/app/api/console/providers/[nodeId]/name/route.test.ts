import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/console-auth", () => ({
  apiFetch: vi.fn(),
  requireSameOrigin: vi.fn(),
}));

import { apiFetch, requireSameOrigin } from "@/lib/console-auth";
import { PATCH } from "./route";

const mockedFetch = vi.mocked(apiFetch);
const mockedOrigin = vi.mocked(requireSameOrigin);
const nodeId = "cafe0000-0000-4000-8000-000000000001";

function request(body: string) {
  return new Request(
    `http://localhost:3000/api/console/providers/${nodeId}/name`,
    {
      method: "PATCH",
      headers: { origin: "http://localhost:3000" },
      body,
    },
  );
}

const context = { params: Promise.resolve({ nodeId }) };

describe("owner provider name BFF", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockedOrigin.mockReturnValue(true);
  });

  it("rejects cross-origin and malformed writes before contacting the control plane", async () => {
    mockedOrigin.mockReturnValue(false);
    expect(
      (await PATCH(request('{"displayName":"Studio"}'), context)).status,
    ).toBe(403);
    mockedOrigin.mockReturnValue(true);
    expect((await PATCH(request("invalid"), context)).status).toBe(400);
    expect(
      (
        await PATCH(request('{"displayName":"Studio"}'), {
          params: Promise.resolve({ nodeId: "../other" }),
        })
      ).status,
    ).toBe(400);
    expect(mockedFetch).not.toHaveBeenCalled();
  });

  it("requires a signed-in owner", async () => {
    mockedFetch.mockResolvedValue(null);
    expect(
      (await PATCH(request('{"displayName":"Studio"}'), context)).status,
    ).toBe(401);
  });

  it("forwards the owner name and returns an uncached result", async () => {
    mockedFetch.mockResolvedValue(
      Response.json({ nodeId, displayName: "Studio" }),
    );
    const response = await PATCH(request('{"displayName":"Studio"}'), context);
    expect(mockedFetch).toHaveBeenCalledWith(
      `/api/v1/providers/${nodeId}/name`,
      {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: '{"displayName":"Studio"}',
      },
    );
    expect(response.status).toBe(200);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
  });

  it("preserves owner-scope and validation failures", async () => {
    for (const status of [400, 403, 404]) {
      mockedFetch.mockResolvedValue(Response.json({}, { status }));
      expect(
        (await PATCH(request('{"displayName":"Studio"}'), context)).status,
      ).toBe(status);
    }
  });
});
