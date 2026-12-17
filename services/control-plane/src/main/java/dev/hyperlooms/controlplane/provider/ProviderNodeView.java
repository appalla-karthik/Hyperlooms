package dev.hyperlooms.controlplane.provider;

import java.time.Instant;
import java.util.UUID;

/** Owner-visible liveness is distinct from approval and scheduling availability. */
public record ProviderNodeView(UUID nodeId, String connectionState, String enrollmentState,
        String availabilityState, Instant lastSeenAt, String gpuModel,
        String gpuVerificationState, String displayName, UUID directMlRecipeId) {
}
