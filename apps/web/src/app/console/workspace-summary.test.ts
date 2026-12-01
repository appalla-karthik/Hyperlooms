import { describe, expect, it } from "vitest";
import { summarizeJobs, summarizeProviders } from "./workspace-summary";

describe("workspace operational summary", () => {
  it("counts only owner-scoped results supplied by the APIs", () => {
    expect(summarizeJobs({ jobs: [{}, {}], recipes: [{}] })).toEqual({
      submitted: 2,
      recipes: 1,
    });
  });

  it("does not equate online presence with available GPU capacity", () => {
    const base = {
      enrollmentState: "VERIFIED",
      connectionState: "ONLINE",
      availabilityState: "OFFLINE",
      gpuVerificationState: null,
    };
    expect(
      summarizeProviders([
        base,
        {
          ...base,
          availabilityState: "AVAILABLE",
          gpuVerificationState: "VERIFIED",
        },
        {
          ...base,
          connectionState: "OFFLINE",
          availabilityState: "AVAILABLE",
          gpuVerificationState: "VERIFIED",
        },
        {
          ...base,
          enrollmentState: "PENDING",
          availabilityState: "AVAILABLE",
          gpuVerificationState: "VERIFIED",
        },
      ]),
    ).toEqual({ online: 2, available: 1 });
  });
});
