package dev.hyperlooms.controlplane.provider;

import java.util.List;
import java.util.UUID;

import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import io.swagger.v3.oas.annotations.security.SecurityRequirement;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.DeleteMapping;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PatchMapping;
import org.springframework.web.bind.annotation.PathVariable;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/v1/providers")
@SecurityRequirement(name = "requesterBearer")
@ConditionalOnProperty(name = "hyperlooms.requester-api.enabled", havingValue = "true")
public class ProviderNodeController {

    @Value("${hyperlooms.hosted-pairing.enabled:false}")
    private boolean hosted;

    private final ProviderNodeReadService reads;
    private final ProviderEnrollmentService enrollment;
    private final ProviderNodeNamingService naming;
    private final boolean onboardingEnabled;
    private final ObjectProvider<LanPairingServer> pairing;

    public ProviderNodeController(ProviderNodeReadService reads,
            ProviderEnrollmentService enrollment,
            ProviderNodeNamingService naming,
            ObjectProvider<LanPairingServer> pairing,
            @Value("${hyperlooms.provider-onboarding.enabled:false}") boolean onboardingEnabled) {
        this.reads = reads;
        this.enrollment = enrollment;
        this.naming = naming;
        this.pairing = pairing;
        this.onboardingEnabled = onboardingEnabled;
    }

    @GetMapping
    public List<ProviderNodeView> list(@AuthenticationPrincipal Jwt jwt) {
        return reads.recentOwned(RequesterIdentity.fromVerifiedJwt(jwt));
    }

    @GetMapping("/identity")
    public OwnerIdentity identity(@AuthenticationPrincipal Jwt jwt) {
        return new OwnerIdentity(RequesterIdentity.fromVerifiedJwt(jwt));
    }

    public record OwnerIdentity(String ownerSubject) { }

    public record NameUpdate(String displayName) { }

    public record NameResult(UUID nodeId, String displayName) { }

    @PatchMapping("/{nodeId}/name")
    public ResponseEntity<NameResult> rename(@AuthenticationPrincipal Jwt jwt,
            @PathVariable UUID nodeId, @RequestBody NameUpdate input) {
        try {
            String displayName = naming.renameOwned(RequesterIdentity.fromVerifiedJwt(jwt),
                    nodeId, input == null ? null : input.displayName());
            if (displayName == null) {
                throw new ResponseStatusException(HttpStatus.NOT_FOUND);
            }
            return ResponseEntity.ok().header("Cache-Control", "no-store")
                    .body(new NameResult(nodeId, displayName));
        } catch (IllegalArgumentException exception) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST, exception.getMessage());
        }
    }

    @PostMapping("/invites")
    public ResponseEntity<ProviderEnrollmentInvite> invite(@AuthenticationPrincipal Jwt jwt) {
        if (!onboardingEnabled) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND);
        }
        try {
            String owner = RequesterIdentity.fromVerifiedJwt(jwt);
            var server = pairing.getIfAvailable();
            ProviderEnrollmentInvite issued = server != null ? server.issue(owner)
                    : hosted ? enrollment.issueHostedInvite(owner) : enrollment.issueOwnerInvite(owner);
            return ResponseEntity.status(HttpStatus.CREATED)
                    .header("Cache-Control", "no-store")
                    .body(issued);
        } catch (OwnerInviteLimitExceededException exception) {
            throw new ResponseStatusException(HttpStatus.TOO_MANY_REQUESTS,
                    "Too many active invitations");
        }
    }

    @GetMapping("/invites")
    public ResponseEntity<List<ProviderInviteView>> invitations(@AuthenticationPrincipal Jwt jwt) {
        if (!onboardingEnabled) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND);
        }
        return ResponseEntity.ok().header("Cache-Control", "no-store")
                .body(enrollment.recentOwnerInvites(RequesterIdentity.fromVerifiedJwt(jwt)));
    }

    @DeleteMapping("/invites/{inviteId}")
    public ResponseEntity<Void> revokeInvitation(@AuthenticationPrincipal Jwt jwt,
            @PathVariable UUID inviteId) {
        if (!onboardingEnabled) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND);
        }
        if (!enrollment.revokeOwnerInvite(RequesterIdentity.fromVerifiedJwt(jwt), inviteId)) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND);
        }
        return ResponseEntity.noContent().header("Cache-Control", "no-store").build();
    }
}
