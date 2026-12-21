package dev.hyperlooms.controlplane.job;

import java.nio.charset.StandardCharsets;
import java.util.List;
import java.util.UUID;

import dev.hyperlooms.controlplane.provider.HostedRegistrationController;
import dev.hyperlooms.controlplane.provider.HostedReviewController;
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

/** One moderated Circle. Clients cannot supply a workload, provider identity or node ID. */
@RestController
@Profile("mariadb")
@RequestMapping("/api/v1/circles/preview")
@ConditionalOnProperty(name = {"hyperlooms.hosted-pairing.enabled", "hyperlooms.requester-api.enabled"},
        havingValue = "true")
public class PreviewCircleController {
    private final JdbcTemplate jdbc;
    private final JobPlacement placement;
    private final JobSubmissionService submissions;
    private final InputStagingService staging;
    private final JobInputQueueService queue;

    public PreviewCircleController(JdbcTemplate jdbc, JobPlacement placement, JobSubmissionService submissions,
            InputStagingService staging, JobInputQueueService queue) {
        this.jdbc = jdbc;
        this.placement = placement;
        this.submissions = submissions;
        this.staging = staging;
        this.queue = queue;
    }

    public record Member(UUID revision, String label, String status) { }
    public record Offer(UUID id, String model, long vram) { }
    public record Board(String membership, boolean operator, List<Member> reviews, List<Offer> offers) { }
    public record Command(String action, UUID revision, UUID pin, UUID requestId) { }
    public record Receipt(String status, UUID jobId) { }

    @GetMapping
    @Transactional(readOnly = true)
    public Board list(@AuthenticationPrincipal Jwt jwt) {
        String actor = RequesterIdentity.fromVerifiedJwt(jwt);
        boolean operator = HostedReviewController.operator(jwt);
        String status = membership(actor, false);
        List<Member> members = operator ? jdbc.query("""
                SELECT revision, label, status FROM preview_members WHERE status <> 'REVOKED'
                ORDER BY status DESC, label
                """, (rs, row) -> new Member(rs.getObject(1, UUID.class), rs.getString(2), rs.getString(3)))
                : List.of();
        List<Offer> offers = "ACTIVE".equals(status) && placement.hostedTrial()
                ? jdbc.query("SELECT t.offer_id, g.model, g.vram_bytes " + READY + ORDER + " LIMIT 50",
                        (rs, row) -> new Offer(rs.getObject(1, UUID.class), rs.getString(2), rs.getLong(3)), actor)
                : List.of();
        return new Board(status, operator, members, offers);
    }

    private String membership(String actor, boolean lock) {
        return jdbc.queryForList("SELECT status FROM preview_members WHERE subject = ?" + (lock ? " FOR UPDATE" : ""),
                String.class, actor).stream().findFirst().orElse("NONE");
    }

    @PostMapping
    @Transactional
    public Receipt act(@AuthenticationPrincipal Jwt jwt, @RequestBody Command command) {
        String actor = RequesterIdentity.fromVerifiedJwt(jwt);
        UUID revision = UUID.randomUUID();
        String subject = actor;
        String status;
        switch (command.action() == null ? "" : command.action()) {
            case "RUN" -> {
                if (command.requestId() == null) throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
                if (!"ACTIVE".equals(membership(actor, true))) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
                return match(actor, command);
            }
            case "JOIN" -> {
                String current = membership(actor, true);
                if ("ACTIVE".equals(current) || "PENDING".equals(current)) return new Receipt(current, null);
                status = "PENDING";
                jdbc.update("""
                        INSERT INTO preview_members (subject, label, revision, status) VALUES (?, ?, ?, 'PENDING')
                        ON DUPLICATE KEY UPDATE label = VALUES(label), revision = VALUES(revision), status = 'PENDING'
                        """, actor, HostedRegistrationController.label(jwt), revision);
            }
            case "LEAVE", "APPROVE", "REVOKE" -> {
                boolean approve = "APPROVE".equals(command.action());
                if (!"LEAVE".equals(command.action())) {
                    if (!HostedReviewController.operator(jwt)) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
                    subject = jdbc.queryForList("SELECT subject FROM preview_members WHERE revision = ? FOR UPDATE",
                            String.class, command.revision()).stream().findFirst()
                            .orElseThrow(() -> new ResponseStatusException(HttpStatus.CONFLICT));
                }
                status = approve ? "ACTIVE" : "REVOKED";
                if (jdbc.update("""
                        UPDATE preview_members SET revision = ?, status = ?
                        WHERE subject = ? AND (status = 'PENDING' OR (status = 'ACTIVE' AND ? = 'REVOKED'))
                        """, revision, status, subject, status) != 1) {
                    throw new ResponseStatusException(HttpStatus.CONFLICT);
                }
                if (!approve) {
                    jdbc.update("""
                            UPDATE hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
                            LEFT JOIN jobs j ON j.id = t.job_id SET t.deadline = CURRENT_TIMESTAMP
                            WHERE t.circle_id = 'preview' AND (n.owner_subject = ? OR j.requester_subject = ?)
                            """, subject, subject);
                }
            }
            default -> throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
        }
        jdbc.update("INSERT INTO preview_membership_history (revision, subject, actor, status) VALUES (?, ?, ?, ?)",
                revision, subject, actor, status);
        return new Receipt(status, null);
    }

    private static final String READY = """
            FROM hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
            JOIN preview_members m ON m.subject = n.owner_subject AND m.status = 'ACTIVE'
            JOIN provider_gpus g ON g.node_id = n.id AND g.gpu_uuid = t.gpu_uuid
            JOIN hosted_reviews h ON h.node_id = n.id AND h.gpu_uuid = g.gpu_uuid AND h.owner_subject = m.subject
            JOIN workload_recipes r ON r.image_digest = h.digest AND r.execution_backend = g.execution_backend
            WHERE n.owner_subject <> ? AND t.circle_id = 'preview' AND t.job_id IS NULL
              AND t.poll_until > clock_timestamp() AND t.deadline > clock_timestamp()
              AND n.enrollment_state = 'VERIFIED' AND n.availability_state = 'AVAILABLE'
              AND n.last_seen_at > clock_timestamp() - INTERVAL '90 seconds'
              AND h.circle_id = 'preview' AND h.decision = 'APPROVED' AND g.verification_state = 'VERIFIED'
              AND g.vram_bytes >= r.min_vram_bytes AND
            """ + JobPlacement.PINNED;
    private static final String ORDER = " ORDER BY t.opened_at, t.offer_id";
    private record Slot(UUID offer, UUID node, String provider, UUID recipe) { }

    private Receipt match(String actor, Command command) {
        var prior = jdbc.query("""
                SELECT job_id, offer_id, pinned FROM preview_allocations
                WHERE requester = ? AND request_id = ? FOR UPDATE
                """, (rs, row) -> {
                    if (rs.getBoolean(3) != (command.pin() != null)
                            || (command.pin() != null && !command.pin().equals(rs.getObject(2, UUID.class)))) {
                        throw new ResponseStatusException(HttpStatus.CONFLICT);
                    }
                    return new Receipt("MATCHED", rs.getObject(1, UUID.class));
                }, actor, command.requestId());
        if (!prior.isEmpty()) return prior.get(0);
        if (!placement.hostedTrial()) throw new ResponseStatusException(HttpStatus.SERVICE_UNAVAILABLE);
        boolean pin = command.pin() != null;
        var slots = jdbc.query("SELECT t.offer_id, n.id, m.subject, r.id " + READY
                        + (pin ? " AND t.offer_id = ?" : "") + ORDER + " LIMIT 1 FOR UPDATE",
                (rs, row) -> new Slot(rs.getObject(1, UUID.class), rs.getObject(2, UUID.class),
                        rs.getString(3), rs.getObject(4, UUID.class)),
                pin ? new Object[]{actor, command.pin()} : new Object[]{actor});
        if (slots.isEmpty()) return new Receipt(pin ? "OFFER_EXPIRED" : "NO_AVAILABLE", null);
        Slot slot = slots.get(0);
        byte[] file = IntelTrial.FIXED_INPUT.getBytes(StandardCharsets.UTF_8);
        byte[] manifest = ("""
                {"files":[{"path":"request.json","sha256":"%s","sizeBytes":%d}],"schemaVersion":1}
                """.strip().formatted(VerifiedResultService.sha256(file), file.length)).getBytes(StandardCharsets.UTF_8);
        var request = new JobRequestV1(slot.recipe(), InputManifestV1.parse(manifest).sha256());
        UUID job = submissions.insertEligible(new JobSubmissionCommand(actor, "preview-" + UUID.randomUUID(),
                request)).jobId();
        if (jdbc.update("""
                UPDATE hosted_trials SET job_id = ? WHERE offer_id = ? AND node_id = ?
                  AND circle_id = 'preview' AND job_id IS NULL
                  AND poll_until > clock_timestamp() AND deadline > clock_timestamp()
                """, job, slot.offer(), slot.node()) != 1) {
            throw new ResponseStatusException(HttpStatus.CONFLICT);
        }
        jdbc.update("""
                INSERT INTO preview_allocations (job_id, offer_id, node_id, provider, requester, request_id, pinned)
                VALUES (?, ?, ?, ?, ?, ?, ?)
                """, job, slot.offer(), slot.node(), slot.provider(), actor, command.requestId(), pin);
        staging.stageManifest(job, actor, manifest);
        staging.stageFile(job, actor, "request.json", file);
        queue.queueVerifiedInput(job, actor);
        return new Receipt("MATCHED", job);
    }
}
