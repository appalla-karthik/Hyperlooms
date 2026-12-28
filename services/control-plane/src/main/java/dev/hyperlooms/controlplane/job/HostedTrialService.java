package dev.hyperlooms.controlplane.job;

import java.io.IOException;
import java.util.List;
import java.util.UUID;

import dev.hyperlooms.controlplane.job.HostedTrialController.Packet;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.Scheduled;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

/** One signed grant, one reviewed adapter and one pinned workload. No general command delivery. */
@Service
@Profile("mariadb")
@ConditionalOnProperty(name = {"hyperlooms.hosted-pairing.enabled", "hyperlooms.requester-api.enabled"},
        havingValue = "true")
public class HostedTrialService {
    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final JobPlacement placement;
    private final SchedulerClaimService scheduler;
    private final MariaDbObjectStore objects;
    private final LeaseRuntimeService runtime;
    private final VerifiedResultService results;
    private final JobCancellationService cancellation;

    public HostedTrialService(JdbcTemplate jdbc, TransactionTemplate transactions, JobPlacement placement,
            SchedulerClaimService scheduler, MariaDbObjectStore objects, LeaseRuntimeService runtime,
            VerifiedResultService results, JobCancellationService cancellation) {
        this.jdbc = jdbc;
        this.transactions = transactions;
        this.placement = placement;
        this.scheduler = scheduler;
        this.objects = objects;
        this.runtime = runtime;
        this.results = results;
        this.cancellation = cancellation;
    }

    public record Reply(String status, UUID leaseId, long token, byte[] input, String sha256) {
        static Reply status(String status) {
            return new Reply(status, null, 0, null, null);
        }
    }

    boolean enabled() {
        return placement.hostedTrial();
    }

    Reply exchange(UUID node, Packet p) {
        if (p == null || p.action() == null || p.grantId() == null || p.gpu() == null
                || !enabled()) {
            throw new LeaseExecutionDeniedException();
        }
        return transactions.execute(tx -> {
            if (jdbc.queryForList("""
                    SELECT h.node_id FROM hosted_reviews h
                    JOIN provider_nodes n ON n.id = h.node_id AND n.owner_subject = h.owner_subject
                    JOIN provider_gpus g ON g.node_id = n.id AND g.gpu_uuid = h.gpu_uuid
                    WHERE h.node_id = ? AND h.gpu_uuid = ? AND h.digest = ?
                      AND h.circle_id = 'preview' AND h.decision = 'APPROVED' AND n.enrollment_state = 'VERIFIED'
                      AND g.verification_state = 'VERIFIED' AND g.driver_version = ? AND h.runtime_versions = ?
                      AND g.model = ? AND g.vram_bytes = ? FOR UPDATE
                    """, UUID.class, node, p.gpu(), p.digest(), p.driver(), p.runtime(), p.model(), p.vram()).isEmpty()) {
                throw new LeaseExecutionDeniedException();
            }
            if (p.circle() != null && (!"preview".equals(p.circle()) || jdbc.queryForList("""
                    SELECT m.subject FROM preview_members m JOIN provider_nodes n ON n.owner_subject = m.subject
                    WHERE n.id = ? AND m.status = 'ACTIVE' FOR UPDATE
                    """, String.class, node).isEmpty())) {
                throw new LeaseExecutionDeniedException();
            }
            if (!"open".equals(p.action()) && jdbc.queryForList("""
                    SELECT node_id FROM hosted_trials WHERE node_id = ? AND grant_id = ? AND gpu_uuid = ?
                      AND circle_id <=> ? AND batch_capable=? FOR UPDATE
                    """, UUID.class, node, p.grantId(), p.gpu(), p.circle(), p.batch()).isEmpty()) {
                throw new LeaseExecutionDeniedException();
            }
            return exchangeApproved(node, p);
        });
    }

    private Reply exchangeApproved(UUID node, Packet p) {
        return switch (p.action()) {
            case "open" -> open(node, p);
            case "poll" -> poll(node, p);
            case "stop" -> stop(node, p);
            case "running", "renew", "fail" -> {
                var action = switch (p.action()) {
                    case "running" -> LeaseRuntimeService.Action.RUNNING;
                    case "renew" -> LeaseRuntimeService.Action.RENEW;
                    default -> LeaseRuntimeService.Action.FAILED;
                };
                runtime.advanceAuthorized(node, p.leaseId(), action, () -> current(node, p));
                yield Reply.status("ok");
            }
            case "finish", "retry-finish" -> {
                if ("retry-finish".equals(p.action()) && alreadyStored(node, p)) {
                    yield new Reply("stored", null, 0, null, p.sha256());
                }
                results.completeAuthorized(node, p.leaseId(), p.result(), p.sha256(), () -> {
                    var candidate = current(node, p);
                    if (p.circle() != null || JobPlacement.INTEL_DIGEST.equals(p.digest())) {
                        IntelTrial.checkResult(p.result(), part(candidate.jobId(), p));
                    }
                    return candidate;
                });
                if (p.circle() != null && p.batch() && !jdbc.queryForList("""
                        SELECT cp.job_id FROM hosted_trials t JOIN circle_parts cp ON cp.job_id=t.job_id
                        WHERE t.node_id=? AND t.grant_id=?
                        """, UUID.class, node, p.grantId()).isEmpty()) {
                    // Same transaction as completion. A replay returns the existing receipt above.
                    int count = jdbc.update("""
                            INSERT INTO circle_transfers(job_id, batch_id, part_no, debit, credit)
                            SELECT a.job_id, cp.batch_id, cp.part_no, a.requester, a.provider
                            FROM hosted_trials t JOIN preview_allocations a ON a.job_id=t.job_id AND a.offer_id=t.offer_id
                            JOIN circle_parts cp ON cp.job_id=a.job_id
                            JOIN jobs j ON j.id=a.job_id AND j.state='SUCCEEDED'
                            WHERE t.node_id=? AND t.grant_id=? AND t.batch_capable
                            """, node, p.grantId());
                    if (count != 1) throw new LeaseExecutionDeniedException();
                }
                yield new Reply("stored", null, 0, null, p.sha256());
            }
            default -> throw new LeaseExecutionDeniedException();
        };
    }

    // The signed grant is locked in exchange(). Resolve its job server-side:
    // a provider may have stopped while a poll response was in flight.
    private Reply stop(UUID node, Packet p) {
        var rows = jdbc.query("""
                SELECT t.job_id, j.requester_subject FROM hosted_trials t
                JOIN provider_nodes n ON n.id = t.node_id
                LEFT JOIN jobs j ON j.id = t.job_id
                WHERE t.node_id = ? AND t.grant_id = ? AND n.availability_state IN ('AVAILABLE', 'BUSY')
                FOR UPDATE
                """, (rs, i) -> new Waiting(node, rs.getObject(1, UUID.class), rs.getString(2)),
                node, p.grantId());
        if (!rows.isEmpty()) {
            var row = rows.get(0);
            if (row.job() != null) {
                cancellation.cancelUnleased(row.job(), row.owner());
            }
            jdbc.update("""
                    UPDATE hosted_trials SET deadline = CURRENT_TIMESTAMP, poll_until = CURRENT_TIMESTAMP
                    WHERE node_id = ? AND grant_id = ?
                    """, node, p.grantId());
            // A busy lease remains occupied until the existing reconciler releases it.
            jdbc.update("""
                    UPDATE provider_nodes SET availability_state = 'OFFLINE'
                    WHERE id = ? AND availability_state = 'AVAILABLE'
                    """, node);
        }
        return Reply.status("stopped");
    }

    private Reply open(UUID node, Packet p) {
        if (p.batch() && p.circle() == null) throw new LeaseExecutionDeniedException();
        boolean digits = JobPlacement.DIGITS_DIGEST.equals(p.digest());
        if (digits && p.circle() != null) throw new LeaseExecutionDeniedException();
        boolean shared = digits || JobPlacement.INTEL_MODEL.equals(p.model());
        if (!p.gpu().matches("GPU-[a-f0-9-]{36}") || p.model() == null || p.model().isBlank()
                || p.model().length() > 150 || (shared ? p.vram() != 0 : p.vram() < (1L << 30) || p.vram() > (64L << 30))
                || jdbc.queryForList("SELECT r.id FROM workload_recipes r WHERE r.image_digest = ? AND "
                    + (digits ? JobPlacement.DIGITS_PIN : shared ? JobPlacement.INTEL_PIN : JobPlacement.AMD_PIN), UUID.class, p.digest()).size() != 1
                || jdbc.update("""
                    UPDATE provider_nodes SET availability_state = 'AVAILABLE', updated_at = CURRENT_TIMESTAMP
                    WHERE id = ? AND enrollment_state = 'VERIFIED' AND availability_state = 'OFFLINE'
                    AND NOT EXISTS (SELECT 1 FROM gpu_leases WHERE node_id = ? AND state IN ('ISSUED','ACKNOWLEDGED'))
                    """, node, node) != 1) {
            throw new LeaseExecutionDeniedException();
        }
        jdbc.update("DELETE FROM hosted_trials WHERE node_id = ?", node);
        jdbc.update("""
                INSERT INTO hosted_trials (node_id, gpu_uuid, grant_id, circle_id, offer_id, deadline, poll_until, batch_capable)
                VALUES (?, ?, ?, ?, ?, CURRENT_TIMESTAMP + INTERVAL 15 MINUTE, CURRENT_TIMESTAMP + INTERVAL 30 SECOND, ?)
                """, node, p.gpu(), p.grantId(), p.circle(), p.circle() == null ? null : UUID.randomUUID(),
                p.circle() != null && p.batch());
        return Reply.status("waiting");
    }

    private static final String BOUND_JOB = """
            JOIN jobs j ON j.id = t.job_id AND (
                (t.circle_id IS NULL AND j.target_node_id = n.id AND j.requester_subject = n.owner_subject)
                OR (t.circle_id = 'preview' AND j.target_node_id IS NULL AND EXISTS (
                    SELECT 1 FROM preview_allocations pa
                    JOIN preview_members m ON m.subject = pa.requester AND m.status = 'ACTIVE'
                    WHERE pa.job_id = j.id AND pa.offer_id = t.offer_id AND pa.node_id = n.id
                      AND pa.provider = n.owner_subject AND pa.requester = j.requester_subject
                )))
            """;

    // A lost response can hide a committed finish. A receipt never reopens a
    // lease or emits another success. Uncommitted uploads still need a live lease.
    private boolean alreadyStored(UUID node, Packet p) {
        if (p.result() == null || !VerifiedResultService.sha256(p.result()).equals(p.sha256())) {
            throw new LeaseExecutionDeniedException();
        }
        var hashes = jdbc.queryForList("""
                SELECT j.result_sha256 FROM hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
                """ + BOUND_JOB + """
                JOIN workload_recipes r ON r.id = j.recipe_id
                JOIN job_attempts a ON a.job_id = j.id AND a.node_id = n.id
                JOIN gpu_leases l ON l.attempt_id = a.id AND l.node_id = n.id AND l.gpu_uuid = t.gpu_uuid
                WHERE t.node_id = ? AND t.grant_id = ? AND t.gpu_uuid = ? AND r.image_digest = ?
                  AND l.id = ? AND l.fencing_token = ? AND l.state = 'COMPLETED'
                  AND a.state = 'SUCCEEDED' AND j.state = 'SUCCEEDED' AND j.stop_requested_at IS NULL
                  AND j.result_size_bytes = ? FOR UPDATE
                """, String.class, node, p.grantId(), p.gpu(), p.digest(), p.leaseId(), p.token(), p.result().length);
        return hashes.size() == 1 && p.sha256().equals(hashes.get(0));
    }

    private Reply poll(UUID node, Packet p) {
        if (jdbc.update("""
                UPDATE hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
                SET t.poll_until = CURRENT_TIMESTAMP + INTERVAL 30 SECOND
                WHERE t.node_id = ? AND t.gpu_uuid = ? AND t.grant_id = ?
                  AND n.enrollment_state = 'VERIFIED' AND n.availability_state = 'AVAILABLE'
                  AND t.poll_until > clock_timestamp() AND t.deadline > clock_timestamp()
                """, node, p.gpu(), p.grantId()) != 1) {
            throw new LeaseExecutionDeniedException();
        }
        List<Input> inputs = jdbc.query("""
                SELECT j.id, j.input_artifact_prefix, j.verified_input_manifest_sha256, j.input_total_bytes
                FROM hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
                JOIN provider_gpus g ON g.node_id = n.id AND g.gpu_uuid = t.gpu_uuid
                """ + BOUND_JOB + """
                JOIN workload_recipes r ON r.id = j.recipe_id
                WHERE t.node_id = ? AND t.grant_id = ? AND j.state = 'QUEUED' AND j.stop_requested_at IS NULL
                  AND j.request_version = 1 AND j.input_verified_at IS NOT NULL AND j.input_file_count = 1
                  AND g.verification_state = 'VERIFIED' AND g.vram_bytes >= r.min_vram_bytes
                  AND g.execution_backend = r.execution_backend AND r.image_digest = ? AND
                """ + JobPlacement.PINNED + " FOR UPDATE",
                (rs, row) -> new Input(rs.getObject(1, UUID.class), rs.getString(2), rs.getString(3), rs.getLong(4)),
                node, p.grantId(), p.digest());
        if (inputs.isEmpty()) {
            // A canceled or invalid queued request consumes the grant. Never pick another job.
            if (!jdbc.queryForList("""
                    SELECT t.node_id FROM hosted_trials t JOIN jobs j ON j.id = t.job_id
                    WHERE t.node_id = ? AND j.state NOT IN ('CREATED','UPLOADING')
                    """, UUID.class, node).isEmpty()) {
                throw new LeaseExecutionDeniedException();
            }
            return Reply.status("waiting");
        }
        Input input = inputs.get(0);
        byte[] data = verifiedRequest(input);
        if (JobPlacement.DIGITS_DIGEST.equals(p.digest())) DigitClassifier.images(data);
        if (p.circle() != null || JobPlacement.INTEL_DIGEST.equals(p.digest())) {
            IntelTrial.checkInput(data, part(input.job(), p));
        }
        var lease = scheduler.allocateLocked(input.job(), node, p.gpu());
        jdbc.update("""
                UPDATE gpu_leases SET state = 'ACKNOWLEDGED', acknowledged_at = CURRENT_TIMESTAMP WHERE id = ?
                """, lease.leaseId());
        runtime.advanceAuthorized(node, lease.leaseId(), LeaseRuntimeService.Action.STARTING,
                () -> currentLocked(node, p, lease.leaseId(), lease.fencingToken()));
        return new Reply("start", lease.leaseId(), lease.fencingToken(), data, VerifiedResultService.sha256(data));
    }

    private record Input(UUID job, String prefix, String hash, long size) { }

    private int part(UUID job, Packet packet) {
        var parts = jdbc.queryForList("SELECT part_no FROM circle_parts WHERE job_id=?", Integer.class, job);
        if (parts.isEmpty()) return 2;
        int number = parts.get(0);
        if (!packet.batch() || packet.circle() == null ||
                (JobPlacement.INTEL_DIGEST.equals(packet.digest()) && number != 2)) {
            throw new LeaseExecutionDeniedException();
        }
        return number;
    }

    private byte[] verifiedRequest(Input input) {
        if (input.size() < 1 || input.size() > 32768
                || !input.prefix().matches("jobs/" + input.job() + "/verified/[0-9a-f-]{36}/")) {
            throw new LeaseExecutionDeniedException();
        }
        try (var manifest = objects.get(input.prefix() + "manifest.json");
                var file = objects.get(input.prefix() + "files/request.json")) {
            var parsed = InputManifestV1.parse(manifest.readNBytes(InputManifestV1.MAX_BYTES + 1));
            byte[] data = file.readNBytes(32769);
            if (parsed.matchesDeclaredDigest(input.hash()) && input.size() == data.length
                    && parsed.files().equals(List.of(new InputManifestV1.Entry("request.json", data.length,
                        VerifiedResultService.sha256(data))))) {
                return data;
            }
        } catch (IOException | IllegalArgumentException | InputObjectMissingException e) {
            throw new LeaseExecutionDeniedException();
        }
        throw new LeaseExecutionDeniedException();
    }

    private LeaseRuntimeService.Candidate current(UUID node, Packet p) {
        return currentLocked(node, p, p.leaseId(), p.token());
    }

    private LeaseRuntimeService.Candidate currentLocked(UUID node, Packet p, UUID lease, long token) {
        var rows = jdbc.query("""
                SELECT j.id, a.id, j.state, a.state, l.expires_at, l.execution_started_at,
                       r.max_runtime_seconds, r.execution_backend
                FROM hosted_trials t JOIN provider_nodes n ON n.id = t.node_id
                JOIN provider_gpus g ON g.node_id = n.id AND g.gpu_uuid = t.gpu_uuid
                """ + BOUND_JOB + """
                JOIN workload_recipes r ON r.id = j.recipe_id
                JOIN job_attempts a ON a.job_id = j.id AND a.node_id = n.id
                JOIN gpu_leases l ON l.attempt_id = a.id AND l.node_id = n.id AND l.gpu_uuid = g.gpu_uuid
                WHERE t.node_id = ? AND t.grant_id = ? AND t.gpu_uuid = ? AND t.deadline > clock_timestamp()
                  AND l.id = ? AND l.fencing_token = ? AND l.state = 'ACKNOWLEDGED'
                  AND l.expires_at > clock_timestamp() AND j.stop_requested_at IS NULL
                  AND n.enrollment_state = 'VERIFIED' AND n.availability_state = 'BUSY'
                  AND g.verification_state = 'VERIFIED' AND g.vram_bytes >= r.min_vram_bytes
                  AND g.execution_backend = r.execution_backend AND r.image_digest = ? AND
                """ + JobPlacement.PINNED + " FOR UPDATE",
                (rs, i) -> new LeaseRuntimeService.Candidate(rs.getObject(1, UUID.class),
                        rs.getObject(2, UUID.class), rs.getString(3), rs.getString(4), rs.getTimestamp(5).toInstant(),
                        rs.getTimestamp(6) == null ? null : rs.getTimestamp(6).toInstant(),
                        rs.getInt(7), rs.getString(8)), node, p.grantId(), p.gpu(), lease, token, p.digest());
        if (rows.size() != 1) {
            throw new LeaseExecutionDeniedException();
        }
        return rows.get(0);
    }

    // Lost consent before pickup must not leave an apparently available PC or a runnable stale job.
    @Scheduled(fixedDelay = 10000)
    void expireWaiting() {
        transactions.executeWithoutResult(tx -> {
            var expired = jdbc.query("""
                    SELECT n.id, t.job_id, j.requester_subject FROM hosted_trials t
                    LEFT JOIN jobs j ON j.id = t.job_id
                    JOIN provider_nodes n ON n.id = t.node_id
                    WHERE n.availability_state = 'AVAILABLE'
                      AND (t.poll_until <= clock_timestamp() OR t.deadline <= clock_timestamp())
                    LIMIT 16 FOR UPDATE SKIP LOCKED
                    """, (rs, row) -> new Waiting(rs.getObject(1, UUID.class), rs.getObject(2, UUID.class),
                            rs.getString(3)));
            for (var row : expired) {
                if (row.job() != null) {
                    cancellation.cancelUnleased(row.job(), row.owner());
                }
                jdbc.update("UPDATE provider_nodes SET availability_state = 'OFFLINE' WHERE id = ?", row.node());
            }
        });
    }

    private record Waiting(UUID node, UUID job, String owner) { }
}
