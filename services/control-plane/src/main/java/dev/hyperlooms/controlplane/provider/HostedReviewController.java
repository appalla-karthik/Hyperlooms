package dev.hyperlooms.controlplane.provider;

import java.time.Instant;
import java.util.Collection;
import java.util.List;
import java.util.Map;
import java.util.UUID;

import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.GetMapping;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.server.ResponseStatusException;

@RestController
@Profile("mariadb")
@RequestMapping("/api/v1/providers/reviews")
@ConditionalOnProperty(name = {"hyperlooms.hosted-pairing.enabled", "hyperlooms.requester-api.enabled"},
        havingValue = "true")
public class HostedReviewController {
    private final JdbcTemplate jdbc;

    public HostedReviewController(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public record Review(UUID node, UUID revision, String decision, String reason, boolean own, String model,
                         String gpu, long vram, String driver, String runtime, String digest, Instant checked,
                         String alias, String ownerRef, boolean verified) { }
    public record Queue(String account, boolean operator, List<Review> machines) { }
    public record Decision(UUID node, UUID revision, String decision, String reason) { }

    // Membership in the single preview Circle grants review rights only. No access to another user's jobs.
    private boolean operator(Jwt jwt) {
        return jwt.getClaim("realm_access") instanceof Map<?, ?> access
                && access.get("roles") instanceof Collection<?> roles && roles.contains("hyperlooms-operator");
    }

    @GetMapping
    public Queue list(@AuthenticationPrincipal Jwt jwt) {
        String subject = RequesterIdentity.fromVerifiedJwt(jwt);
        boolean reviewer = operator(jwt);
        return new Queue(HostedRegistrationController.label(jwt), reviewer, jdbc.query("""
                SELECT h.node_id, h.revision, h.decision, h.reason, h.owner_subject, g.model, h.gpu_uuid,
                    g.vram_bytes, g.driver_version, h.runtime_versions, h.digest, h.checked_at, n.display_name,
                    n.enrollment_state
                FROM hosted_reviews h JOIN provider_nodes n ON n.id = h.node_id AND h.owner_subject = n.owner_subject
                JOIN provider_gpus g ON g.node_id = n.id AND g.gpu_uuid = h.gpu_uuid
                WHERE h.circle_id = 'preview' AND (h.owner_subject = ? OR ?)
                ORDER BY h.decision = 'PENDING' DESC, h.checked_at DESC LIMIT 100
                """, (rs, i) -> new Review(rs.getObject(1, UUID.class), rs.getObject(2, UUID.class),
                rs.getString(3), rs.getString(4), subject.equals(rs.getString(5)), rs.getString(6),
                rs.getString(7), rs.getLong(8), rs.getString(9), rs.getString(10), rs.getString(11),
                rs.getTimestamp(12).toInstant(), rs.getString(13), rs.getString(5).substring(5, 17),
                "VERIFIED".equals(rs.getString(14))), subject, reviewer));
    }

    @PostMapping
    @Transactional
    public Queue decide(@AuthenticationPrincipal Jwt jwt, @RequestBody Decision input) {
        String actor = RequesterIdentity.fromVerifiedJwt(jwt);
        String action = input.decision();
        boolean withdraw = "REVOKED".equals(action);
        if (!withdraw && !operator(jwt)) {
            throw new ResponseStatusException(HttpStatus.FORBIDDEN);
        }
        String reason = input.reason() == null ? "" : input.reason().strip();
        if (reason.length() > 200 || action == null || (!withdraw && !"APPROVED".equals(action) && reason.isEmpty())) {
            throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
        }
        var prior = jdbc.queryForList("""
                SELECT h.decision FROM hosted_reviews h JOIN provider_nodes n ON n.id = h.node_id
                WHERE h.node_id = ? AND h.revision = ? AND h.circle_id = 'preview'
                  AND n.owner_subject = h.owner_subject AND (h.owner_subject = ? OR ?)
                  AND (n.enrollment_state = 'VERIFIED' OR ?) FOR UPDATE
                """, String.class, input.node(), input.revision(), actor, !withdraw, withdraw);
        if (prior.isEmpty() || !allowed(prior.get(0), action)) {
            throw new ResponseStatusException(HttpStatus.CONFLICT);
        }
        jdbc.update("UPDATE hosted_reviews SET decision = ?, revision = ?, reason = ? WHERE node_id = ?",
                action, UUID.randomUUID(), reason, input.node());
        boolean approved = "APPROVED".equals(action);
        jdbc.update("""
                UPDATE provider_gpus g JOIN hosted_reviews h ON h.node_id = g.node_id AND h.gpu_uuid = g.gpu_uuid
                SET g.verification_state = ?, g.verified_at = IF(?,CURRENT_TIMESTAMP,NULL) WHERE h.node_id = ?
                """, approved ? "VERIFIED" : "REJECTED", approved, input.node());
        if (!approved) {
            // Burn the grant, including when a reviewer immediately re-approves.
            jdbc.update("UPDATE hosted_trials SET deadline = CURRENT_TIMESTAMP WHERE node_id = ?", input.node());
        }
        if (withdraw) {
            jdbc.update("UPDATE provider_nodes SET enrollment_state = 'REVOKED' WHERE id = ?", input.node());
        }
        HostedRegistrationController.audit(jdbc, input.node(), actor);
        return list(jwt);
    }

    private boolean allowed(String prior, String next) {
        return switch (next) {
            case "APPROVED" -> List.of("PENDING", "SUSPENDED", "REJECTED").contains(prior);
            case "REJECTED" -> "PENDING".equals(prior);
            case "SUSPENDED" -> "APPROVED".equals(prior);
            case "REVOKED" -> !"REVOKED".equals(prior);
            default -> false;
        };
    }
}
