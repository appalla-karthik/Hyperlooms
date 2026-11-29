package dev.hyperlooms.controlplane.provider;

public final class OwnerInviteLimitExceededException extends RuntimeException {
    public OwnerInviteLimitExceededException() {
        super("Too many active provider invitations");
    }
}
