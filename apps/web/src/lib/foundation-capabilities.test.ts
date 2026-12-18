import { describe, expect, it } from "vitest";
import { hardware } from "./foundation-capabilities";

describe("hardware support", () => {
  it("distinguishes a test target from qualified GPU execution", () => {
    expect(hardware.find((row) => row.name.includes("6500M"))?.status).toBe(
      "DirectML test target",
    );
    expect(hardware.find((row) => row.name.includes("Jetson"))?.status).toBe(
      "Local CUDA checks",
    );
  });
});
