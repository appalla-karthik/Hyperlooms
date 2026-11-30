import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/console-auth", () => ({
  apiFetch: vi.fn(),
  requireSameOrigin: vi.fn(),
}));

import { apiFetch, requireSameOrigin } from "@/lib/console-auth";
import { DELETE } from "./route";

const mockedFetch = vi.mocked(apiFetch);
const mockedOrigin = vi.mocked(requireSameOrigin);
const inviteId = "cafe0000-0000-4000-8000-000000000001";
const request = new Request(
  `http://localhost:3000/api/console/providers/invites/${inviteId}`,
  {
    method: "DELETE",
    headers: { origin: "http://localhost:3000" },
  },
);

describe("provider invitation revoke BFF", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockedOrigin.mockReturnValue(true);
  });

  it("rejects cross-origin and invalid IDs before contacting the control plane", async () => {
    mockedOrigin.mockReturnValue(false);
    expect(
      (await DELETE(request, { params: Promise.resolve({ inviteId }) })).status,
    ).toBe(403);
    mockedOrigin.mockReturnValue(true);
    expect(
      (
        await DELETE(request, {
          params: Promise.resolve({ inviteId: "invalid" }),
        })
      ).status,
    ).toBe(400);
    expect(mockedFetch).not.toHaveBeenCalled();
  });

  it("revokes an owned invitation without caching", async () => {
    mockedFetch.mockResolvedValue(new Response(null, { status: 204 }));
    const response = await DELETE(request, {
      params: Promise.resolve({ inviteId }),
    });
    expect(mockedFetch).toHaveBeenCalledWith(
      `/api/v1/providers/invites/${inviteId}`,
      {
        method: "DELETE",
      },
    );
    expect(response.status).toBe(204);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
  });

  it("preserves owner-denial and missing-session responses", async () => {
    mockedFetch.mockResolvedValue(Response.json({}, { status: 404 }));
    expect(
      (await DELETE(request, { params: Promise.resolve({ inviteId }) })).status,
    ).toBe(404);
    mockedFetch.mockResolvedValue(null);
    expect(
      (await DELETE(request, { params: Promise.resolve({ inviteId }) })).status,
    ).toBe(401);
  });
});
