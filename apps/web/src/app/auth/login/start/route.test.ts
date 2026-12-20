import { expect, it, vi } from "vitest";
import { GET } from "./route";

vi.mock("@/lib/console-auth", () => ({
  settings: () => {
    throw new Error("Preview has no identity provider");
  },
}));

it.each(["", "?mode=signup"])(
  "keeps unconfigured auth%s on the preview domain",
  async (query) => {
    const response = await GET(
      new Request("http://localhost:3000/auth/login/start" + query, {
        headers: { "x-forwarded-host": "internal.invalid" },
      }),
    );
    expect(response.status).toBe(303);
    expect(response.headers.get("location")).toBe("/console?auth=unavailable");
    expect(response.headers.get("cache-control")).toBe("no-store");
  },
);
