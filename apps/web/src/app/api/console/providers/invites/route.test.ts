import { beforeEach, describe, expect, it, vi } from "vitest";

vi.mock("@/lib/console-auth", () => ({
  apiFetch: vi.fn(),
  requireSameOrigin: vi.fn(),
}));

import { apiFetch, requireSameOrigin } from "@/lib/console-auth";
import { GET, POST } from "./route";

const mockedFetch = vi.mocked(apiFetch);
const mockedOrigin = vi.mocked(requireSameOrigin);
const request = new Request(
  "http://localhost:3000/api/console/providers/invites",
  {
    method: "POST",
    headers: { origin: "http://localhost:3000" },
  },
);

describe("provider invitation BFF", () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockedOrigin.mockReturnValue(true);
  });

  it("rejects cross-origin writes before contacting the control plane", async () => {
    mockedOrigin.mockReturnValue(false);
    expect((await POST(request)).status).toBe(403);
    expect(mockedFetch).not.toHaveBeenCalled();
  });

  it("requires an authenticated owner session", async () => {
    mockedFetch.mockResolvedValue(null);
    expect((await POST(request)).status).toBe(401);
  });

  it("returns the one-time invitation without caching it", async () => {
    const invite = { inviteId: "id", token: "secret", expiresAt: "tomorrow" };
    mockedFetch.mockResolvedValue(Response.json(invite, { status: 201 }));
    const response = await POST(request);
    expect(mockedFetch).toHaveBeenCalledWith("/api/v1/providers/invites", {
      method: "POST",
    });
    expect(response.status).toBe(201);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(await response.json()).toEqual(invite);
  });

  it("preserves default-off and quota statuses", async () => {
    for (const status of [404, 429]) {
      mockedFetch.mockResolvedValue(Response.json({}, { status }));
      expect((await POST(request)).status).toBe(status);
    }
  });

  it("reads owner invitation status without caching", async () => {
    const history = [{ inviteId: "id", state: "AWAITING_OPERATOR" }];
    mockedFetch.mockResolvedValue(Response.json(history));
    const response = await GET();
    expect(mockedFetch).toHaveBeenCalledWith("/api/v1/providers/invites");
    expect(response.status).toBe(200);
    expect(response.headers.get("Cache-Control")).toBe("no-store");
    expect(await response.json()).toEqual(history);
  });

  it("does not disclose owner invitation status without a session", async () => {
    mockedFetch.mockResolvedValue(null);
    expect((await GET()).status).toBe(401);
  });
});
