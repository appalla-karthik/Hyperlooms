package dev.hyperlooms.controlplane.provider;

import java.util.List;

import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import io.swagger.v3.oas.annotations.security.SecurityRequirement;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

@RestController
@RequestMapping("/api/v1/providers")
@SecurityRequirement(name = "requesterBearer")
@ConditionalOnProperty(name = "hyperlooms.requester-api.enabled", havingValue = "true")
public class ProviderNodeController {

    private final ProviderNodeReadService reads;

    public ProviderNodeController(ProviderNodeReadService reads) {
        this.reads = reads;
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
}
