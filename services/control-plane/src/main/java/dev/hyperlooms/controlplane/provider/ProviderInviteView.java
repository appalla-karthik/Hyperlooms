package dev.hyperlooms.controlplane.provider;

import java.time.Instant;
import java.util.UUID;

/** Owner-visible invitation metadata. The token and its hash are never returned. */
public record ProviderInviteView(UUID inviteId, Instant createdAt, Instant expiresAt,
        String state, UUID nodeId) { }
