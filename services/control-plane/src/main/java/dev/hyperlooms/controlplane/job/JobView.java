package dev.hyperlooms.controlplane.job;

import java.time.Instant;
import java.util.UUID;

/** Only the owner's explicit target is visible. Shared pool assignments stay private. */
public record JobView(UUID jobId, UUID recipeId, JobState state,
        Instant createdAt, Instant updatedAt, boolean stopRequested, UUID targetNodeId) {
}
