export type JobOverview = { submitted: number; recipes: number };
export type ProviderOverview = { online: number; available: number };

export function summarizeJobs(snapshot: {
  jobs: readonly unknown[];
  recipes: readonly unknown[];
}): JobOverview {
  return { submitted: snapshot.jobs.length, recipes: snapshot.recipes.length };
}

export function summarizeProviders(
  providers: readonly {
    connectionState: string;
    enrollmentState: string;
    availabilityState: string;
    gpuVerificationState: string | null;
  }[],
): ProviderOverview {
  return {
    online: providers.filter(
      (provider) =>
        provider.connectionState === "ONLINE" &&
        provider.enrollmentState === "VERIFIED",
    ).length,
    available: providers.filter(
      (provider) =>
        provider.connectionState === "ONLINE" &&
        provider.enrollmentState === "VERIFIED" &&
        provider.availabilityState === "AVAILABLE" &&
        provider.gpuVerificationState === "VERIFIED",
    ).length,
  };
}
