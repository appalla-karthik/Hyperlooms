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
    public record PoolEntry(UUID id, String model, long vram, String backend, String state,
                            long remainingMs, long freshMs, String phase, long phaseAgeMs) { }
    public record Activity(long minutesAgo, long completed) { }
    public record Pool(String membership, boolean enabled, boolean truncated, List<PoolEntry> offers,
                       boolean sharingActivity, List<Activity> activity, String mostUsedModel,
                       long[] hourlyCompletions) { }
    private record Usage(String model, long completed) { }
    private static final int POOL_LIMIT = 100;

    // Only this single-use offer ID is visible to other members. Even operators
    // get no membership labels, device identifiers or job details in this view.
    @GetMapping(params = "view=pool")
    @Transactional(readOnly = true)
    public Pool pool(@AuthenticationPrincipal Jwt jwt) {
        String actor = RequesterIdentity.fromVerifiedJwt(jwt);
        String status = membership(actor, false);
        boolean enabled = placement.hostedTrial();
        if (!"ACTIVE".equals(status)) return new Pool(status, enabled, false, List.of(), false, List.of(), null, null);
        boolean sharing = Boolean.TRUE.equals(jdbc.queryForObject(
                "SELECT activity_since IS NOT NULL FROM preview_members WHERE subject = ?", Boolean.class, actor));
        if (!enabled) return new Pool(status, false, false, List.of(), sharing, List.of(), null, null);
        var rows = jdbc.query(POOL_SQL, (rs, row) -> new PoolEntry(rs.getObject(1, UUID.class),
                rs.getString(2), rs.getLong(3), rs.getString(4), rs.getString(5), rs.getLong(6),
                rs.getLong(7), rs.getString(8), rs.getLong(9)), actor, POOL_LIMIT + 1);
        boolean more = rows.size() > POOL_LIMIT;
        var visible = more ? rows.subList(0, POOL_LIMIT) : rows;
        var activity = jdbc.query("""
                SELECT TIMESTAMPDIFF(MINUTE,j.updated_at,NOW(6)) AS age_minutes, COUNT(*)
                """ + SHARED_RUNS + """
                AND j.updated_at > NOW(6) - INTERVAL 1 DAY
                GROUP BY age_minutes ORDER BY age_minutes
                """, (rs, row) -> new Activity(rs.getLong(1), rs.getLong(2)));
        // Same snapshot and consent rules as the feed. Bucket zero is the
        // oldest hour. Return only the 12 latest minute groups in detail.
        long[] hourly = new long[24];
        for (var bucket : activity) {
            hourly[23 - (int) (bucket.minutesAgo() / 60)] += bucket.completed();
        }
        List<Usage> usage = rows.isEmpty() ? List.of() : jdbc.query("""
                SELECT pa.model, COUNT(*) AS total
                """ + SHARED_RUNS + """
                AND j.updated_at >= NOW(6) - INTERVAL 7 DAY
                GROUP BY pa.model ORDER BY total DESC, pa.model LIMIT 2
                """, (rs, row) -> new Usage(rs.getString(1), rs.getLong(2)));
        String leader = null;
        if (usage.size() == 2 && usage.get(0).completed() > usage.get(1).completed()
                && visible.stream().anyMatch(o -> o.model().equals(usage.get(0).model()))) {
            leader = usage.get(0).model();
        }
        return new Pool(status, true, more, visible, sharing, activity.stream().limit(12).toList(), leader, hourly);
    }

    // Only both parties' ongoing permission can publish a completed sample.
    // Never use owner-only jobs or expose an inactive GPU model in the lobby.
    private static final String SHARED_RUNS = """
            FROM jobs j JOIN preview_allocations pa ON pa.job_id = j.id
            JOIN preview_members p ON p.subject = pa.provider AND p.status = 'ACTIVE'
            JOIN preview_members q ON q.subject = pa.requester AND q.status = 'ACTIVE'
            WHERE j.state = 'SUCCEEDED' AND j.updated_at <= NOW(6) - INTERVAL 1 MINUTE
              AND pa.model IS NOT NULL AND j.requester_subject = pa.requester
              AND j.created_at >= p.activity_since AND j.created_at >= q.activity_since
            """;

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

    String membership(String actor, boolean lock) {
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
            case "SHARE_ACTIVITY", "HIDE_ACTIVITY" -> {
                if (!"ACTIVE".equals(membership(actor, true))) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
                jdbc.update("""
                        UPDATE preview_members SET activity_since =
                          IF(?, COALESCE(activity_since, NOW(6)), NULL) WHERE subject = ?
                        """, "SHARE_ACTIVITY".equals(command.action()), actor);
                return new Receipt(command.action(), null);
            }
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
                        UPDATE preview_members SET revision = ?, status = ?, activity_since = NULL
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

    private static final String SOURCES = """
            FROM hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
            JOIN preview_members m ON m.subject = n.owner_subject AND m.status = 'ACTIVE'
            JOIN provider_gpus g ON g.node_id = n.id AND g.gpu_uuid = t.gpu_uuid
            JOIN hosted_reviews h ON h.node_id = n.id AND h.gpu_uuid = g.gpu_uuid AND h.owner_subject = m.subject
            JOIN workload_recipes r ON r.image_digest = h.digest AND r.execution_backend = g.execution_backend
            """;
    private static final String ELIGIBLE = """
            WHERE n.owner_subject <> ? AND t.circle_id = 'preview' AND t.deadline > clock_timestamp()
              AND n.enrollment_state = 'VERIFIED'
              AND n.last_seen_at > clock_timestamp() - INTERVAL '90 seconds'
              AND h.circle_id = 'preview' AND h.decision = 'APPROVED' AND g.verification_state = 'VERIFIED'
              AND g.vram_bytes >= r.min_vram_bytes AND
            """ + JobPlacement.PINNED;
    private static final String OPEN = """
            t.job_id IS NULL AND t.poll_until > clock_timestamp() AND n.availability_state = 'AVAILABLE'
            AND NOT EXISTS (SELECT 1 FROM gpu_leases busy WHERE busy.node_id = t.node_id AND busy.active_slot = 1)
            """;
    static final String READY = SOURCES + ELIGIBLE + " AND " + OPEN;
    private static final String ORDER = " ORDER BY t.opened_at, t.offer_id";

    // Waiting and queued offers need a recent poll. Once the GPU is busy the
    // signed lease takes over. Return relative lifetimes to avoid client clock skew.
    private static final String POOL_SQL = """
            SELECT t.offer_id, g.model, g.vram_bytes, g.execution_backend,
              CASE WHEN t.job_id IS NULL THEN 'AVAILABLE'
                   WHEN j.state = 'QUEUED' THEN 'RESERVED' ELSE 'BUSY' END,
              TIMESTAMPDIFF(MICROSECOND, NOW(6), t.deadline) DIV 1000,
              TIMESTAMPDIFF(MICROSECOND, NOW(6), LEAST(t.deadline, n.last_seen_at + INTERVAL 90 SECOND,
                IF(n.availability_state = 'BUSY', l.expires_at, t.poll_until))) DIV 1000,
              CASE WHEN t.job_id IS NULL THEN 'OPEN'
                   WHEN j.state = 'QUEUED' THEN 'RESERVED'
                   WHEN j.state = 'UPLOADING_RESULTS' THEN 'RETURNING'
                   WHEN j.state = 'RUNNING' THEN 'TRAINING' ELSE 'STARTING' END,
              GREATEST(0,TIMESTAMPDIFF(SECOND, COALESCE(j.updated_at, t.opened_at), NOW(6))) * 1000
            """ + SOURCES + """
            LEFT JOIN preview_allocations pa ON pa.job_id = t.job_id AND pa.offer_id = t.offer_id
              AND pa.provider = n.owner_subject AND pa.node_id = n.id
            LEFT JOIN preview_members requester ON requester.subject = pa.requester AND requester.status = 'ACTIVE'
            LEFT JOIN jobs j ON j.id = pa.job_id AND j.requester_subject = requester.subject AND j.recipe_id = r.id
            LEFT JOIN job_attempts a ON a.job_id = j.id AND a.node_id = n.id AND a.active_slot = 1
            LEFT JOIN gpu_leases l ON l.attempt_id = a.id AND l.node_id = n.id
              AND l.gpu_uuid = t.gpu_uuid AND l.active_slot = 1
            """ + ELIGIBLE + " AND ((" + OPEN + """
            ) OR (j.stop_requested_at IS NULL AND j.target_node_id IS NULL AND (
              (j.state = 'QUEUED' AND n.availability_state = 'AVAILABLE' AND t.poll_until > clock_timestamp())
              OR (j.state IN ('LEASED','STARTING','RUNNING','UPLOADING_RESULTS')
                AND n.availability_state = 'BUSY' AND l.expires_at > clock_timestamp())
            )))
            ORDER BY t.job_id IS NOT NULL, t.opened_at, t.offer_id LIMIT ?
            """;
    record Slot(UUID offer, UUID node, String provider, UUID recipe, String model, long vram) { }

    // Keep explicit pins exact. Prefer a full training window and give a
    // well-established pattern of execution failures lower priority. Sparse
    // histories, cancellations and lost leases do not count against a device.
    static final String PREFERENCE = """
            ORDER BY t.deadline < NOW(6) + INTERVAL 180 SECOND,
              (SELECT COUNT(*) >= 5 AND SUM(a.state='FAILED') * 2 > COUNT(*)
               FROM job_attempts a JOIN preview_allocations pa ON pa.job_id=a.job_id
               WHERE a.node_id=n.id AND pa.node_id=n.id AND pa.provider=n.owner_subject
                 AND a.completed_at >= NOW(6) - INTERVAL 30 DAY
                 AND a.state IN ('SUCCEEDED','FAILED')),
              t.opened_at, t.offer_id
            """;
    static final String SLOT_SQL = "SELECT t.offer_id, n.id, m.subject, r.id, g.model, g.vram_bytes " + READY;
    static final org.springframework.jdbc.core.RowMapper<Slot> SLOT = (rs, row) -> new Slot(
            rs.getObject(1, UUID.class), rs.getObject(2, UUID.class), rs.getString(3),
            rs.getObject(4, UUID.class), rs.getString(5), rs.getLong(6));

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
        var slots = jdbc.query(SLOT_SQL + (pin ? " AND t.offer_id = ?" + ORDER : PREFERENCE) + " LIMIT 1 FOR UPDATE", SLOT,
                pin ? new Object[]{actor, command.pin()} : new Object[]{actor});
        if (slots.isEmpty()) return new Receipt(pin ? "OFFER_EXPIRED" : "NO_AVAILABLE", null);
        return new Receipt("MATCHED", reserve(actor, slots.get(0), command.requestId(), pin, 2));
    }

    UUID reserve(String actor, Slot slot, UUID requestId, boolean pin, int part) {
        byte[] file = IntelTrial.sample(part);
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
                INSERT INTO preview_allocations (job_id, offer_id, node_id, provider, requester, request_id, pinned, model)
                VALUES (?, ?, ?, ?, ?, ?, ?, ?)
                """, job, slot.offer(), slot.node(), slot.provider(), actor, requestId, pin, slot.model());
        staging.stageManifest(job, actor, manifest);
        staging.stageFile(job, actor, "request.json", file);
        queue.queueVerifiedInput(job, actor);
        return job;
    }
}
