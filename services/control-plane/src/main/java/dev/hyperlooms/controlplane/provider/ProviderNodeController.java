package dev.hyperlooms.controlplane.provider;

import java.util.List;

import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import io.swagger.v3.oas.annotations.security.SecurityRequirement;
import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@RequestMapping("/api/v1/providers")
@SecurityRequirement(name = "requesterBearer")
@ConditionalOnProperty(name = "hyperlooms.requester-api.enabled", havingValue = "true")
public class ProviderNodeController {

    private final ProviderNodeReadService reads;
    private final ProviderEnrollmentService enrollment;
    private final boolean onboardingEnabled;

    public ProviderNodeController(ProviderNodeReadService reads,
            ProviderEnrollmentService enrollment,
            @Value("${hyperlooms.provider-onboarding.enabled:false}") boolean onboardingEnabled) {
        this.reads = reads;
        this.enrollment = enrollment;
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

    @PostMapping("/invites")
    public ResponseEntity<ProviderEnrollmentInvite> invite(@AuthenticationPrincipal Jwt jwt) {
        if (!onboardingEnabled) {
            throw new ResponseStatusException(HttpStatus.NOT_FOUND);
        }
        try {
            ProviderEnrollmentInvite issued = enrollment.issueOwnerInvite(
                    RequesterIdentity.fromVerifiedJwt(jwt));
            return ResponseEntity.status(HttpStatus.CREATED)
                    .header("Cache-Control", "no-store")
                    .body(issued);
        } catch (OwnerInviteLimitExceededException exception) {
            throw new ResponseStatusException(HttpStatus.TOO_MANY_REQUESTS,
                    "Too many active invitations");
        }
    }
}
