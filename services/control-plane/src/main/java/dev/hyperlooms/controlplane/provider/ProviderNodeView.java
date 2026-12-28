package dev.hyperlooms.controlplane.provider;

import java.time.Instant;
import java.util.UUID;

/** Owner-visible liveness is distinct from approval and scheduling availability. */
public record ProviderNodeView(UUID nodeId, String connectionState, String enrollmentState,
        String availabilityState, Instant lastSeenAt, String gpuModel,
        String gpuVerificationState, String gpuBackend, String displayName, UUID directMlRecipeId, History history) {
    /** Owner-only, completed attempts. Counts never imply fault or affect scheduling. */
    public record History(int completed, int succeeded, int canceled, int interrupted, int failed,
            Instant lastSuccess) { }
}
