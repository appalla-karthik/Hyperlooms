package dev.hyperlooms.controlplane.job;

import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

import com.fasterxml.jackson.databind.ObjectMapper;
import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.*;
import org.springframework.web.server.ResponseStatusException;

/** One bounded public calibration batch. No client-supplied code, provider IDs or data. */
@RestController
@Profile("mariadb")
@RequestMapping("/api/v1/circles/preview/work")
@ConditionalOnProperty(name = {"hyperlooms.hosted-pairing.enabled", "hyperlooms.requester-api.enabled"},
        havingValue = "true")
public class CircleWorkController {
    private static final ObjectMapper JSON = new ObjectMapper();
    private final JdbcTemplate jdbc;
    private final PreviewCircleController circle;
    private final CircleAccount account;
    private final JobCancellationService cancellation;
    private final VerifiedResultService results;
    private final JobPlacement placement;

    public CircleWorkController(JdbcTemplate jdbc, PreviewCircleController circle, JobCancellationService cancellation,
            VerifiedResultService results, JobPlacement placement) {
        this.jdbc = jdbc;
        this.circle = circle;
        this.cancellation = cancellation;
        this.results = results;
        this.placement = placement;
        this.account = new CircleAccount(jdbc);
    }

    public record Action(String action, UUID requestId, UUID batchId, Integer parts) { }
    public record Receipt(UUID batchId) { }
    public record Part(int number, int attempt, UUID jobId, String state, String model) {
        boolean missing() { return List.of("FAILED", "CANCELED", "EXPIRED", "RETRY_WAIT").contains(state); }
        boolean done() { return "SUCCEEDED".equals(state); }
        boolean active() { return !done() && !missing(); }
    }
    public record Batch(UUID id, String state, List<Part> parts, boolean retryable) { }
    public record Overview(CircleAccount.Wallet wallet, List<CircleAccount.Entry> statement,
            List<CircleAccount.Passport> passports, List<Batch> batches, int capacity) { }
    public record Fit(int number, double weight, double bias, double meanSquaredError) { }
    public record Report(UUID batchId, List<Fit> fits, double meanSquaredError) { }

    private String member(Jwt jwt, boolean lock) {
        String actor = RequesterIdentity.fromVerifiedJwt(jwt);
        if (!"ACTIVE".equals(circle.membership(actor, lock))) throw new ResponseStatusException(HttpStatus.FORBIDDEN);
        return actor;
    }

    // The first wave requires distinct nodes. Only slope 2 fits the Intel executable.
    private static final String BATCH_READY = " AND t.batch_capable AND t.deadline >= NOW(6) + INTERVAL 180 SECOND ";

    @GetMapping
    @Transactional(readOnly = true)
    public Overview overview(@AuthenticationPrincipal Jwt jwt) {
        String actor = member(jwt, false);
        int capacity = placement.hostedTrial() ? jdbc.queryForObject(
                "SELECT LEAST(4,COUNT(DISTINCT t.node_id),1+COUNT(DISTINCT IF(g.vram_bytes>0,t.node_id,NULL))) "
                + PreviewCircleController.READY + BATCH_READY, Integer.class, actor) : 0;
        return new Overview(account.wallet(actor), account.statement(actor), account.passports(actor),
                batches(actor, null), capacity < 2 ? 0 : capacity);
    }

    private Batch batch(String actor, UUID id) {
        return batches(actor, id).stream().findFirst()
                .orElseThrow(() -> new ResponseStatusException(HttpStatus.NOT_FOUND));
    }

    // One round trip for up to 48 current parts, including after reconnect.
    private List<Batch> batches(String actor, UUID id) {
        record Header(UUID id, boolean stopped, int size) { }
        var groups = new java.util.LinkedHashMap<Header,List<Part>>();
        jdbc.query("""
                SELECT cp.part_no, cp.attempt, cp.job_id, j.state, pa.model, b.stopped_at, b.id, b.parts
                FROM (SELECT id, requester, stopped_at, created_at, parts FROM circle_batches
                      WHERE requester=? AND (? IS NULL OR id=?)
                      ORDER BY created_at DESC, id LIMIT 12) b JOIN circle_parts cp ON cp.batch_id=b.id
                JOIN preview_allocations pa ON pa.job_id=cp.job_id AND pa.requester=b.requester
                JOIN jobs j ON j.id=cp.job_id AND j.requester_subject=b.requester
                WHERE NOT EXISTS (
                  SELECT 1 FROM circle_parts newer WHERE newer.batch_id=b.id
                  AND newer.part_no=cp.part_no AND newer.attempt>cp.attempt)
                ORDER BY b.created_at DESC,b.id,cp.part_no
                """, (rs, row) -> {
                    var header = new Header(rs.getObject(7, UUID.class), rs.getTimestamp(6) != null, rs.getInt(8));
                    groups.computeIfAbsent(header, key -> new ArrayList<>()).add(new Part(rs.getInt(1),
                            rs.getInt(2), rs.getObject(3, UUID.class), rs.getString(4), rs.getString(5)));
                    return header;
                }, actor, id, id);
        List<Batch> list = new ArrayList<>();
        groups.forEach((header, parts) -> {
            if (header.size() != parts.size()) throw new ResponseStatusException(HttpStatus.CONFLICT);
            list.add(summarize(header.id(), header.stopped(), parts));
        });
        return list;
    }

    private static Batch summarize(UUID id, boolean stopped, List<Part> parts) {
        boolean running = parts.stream().anyMatch(Part::active);
        String state = parts.stream().allMatch(Part::done) ? "SUCCEEDED"
                : stopped ? (running ? "STOPPING" : "STOPPED") : running ? "IN_PROGRESS" : "INCOMPLETE";
        return new Batch(id, state, parts, state.equals("INCOMPLETE") &&
                parts.stream().noneMatch(p -> p.missing() && p.attempt() >= 3));
    }

    @GetMapping(params = "batchId")
    @Transactional(readOnly = true)
    public Batch detail(@AuthenticationPrincipal Jwt jwt, @RequestParam UUID batchId) {
        return batch(member(jwt, false), batchId);
    }

    @GetMapping(params = {"batchId", "result=true"})
    @Transactional(readOnly = true)
    public Report report(@AuthenticationPrincipal Jwt jwt, @RequestParam UUID batchId) {
        String actor = member(jwt, false);
        var batch = batch(actor, batchId);
        if (!batch.state().equals("SUCCEEDED")) throw new ResponseStatusException(HttpStatus.CONFLICT);
        List<Fit> fits = new ArrayList<>();
        for (Part part : batch.parts()) {
            byte[] data = results.readOwned(part.jobId(), actor);
            IntelTrial.checkResult(data, part.number());
            try {
                var result = JSON.readTree(data);
                fits.add(new Fit(part.number(), result.path("weights").get(0).doubleValue(),
                        result.path("bias").doubleValue(), result.path("meanSquaredError").doubleValue()));
            } catch (java.io.IOException invalid) {
                throw new ResponseStatusException(HttpStatus.CONFLICT);
            }
        }
        return new Report(batchId, fits, fits.stream().mapToDouble(Fit::meanSquaredError).average().orElseThrow());
    }

    @PostMapping
    @Transactional
    public Receipt act(@AuthenticationPrincipal Jwt jwt, @RequestBody Action command) {
        String actor = member(jwt, true);
        if ("START".equals(command.action())) {
            if (command.requestId() == null || command.batchId() != null || command.parts() == null
                    || command.parts() < 2 || command.parts() > 4) throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
            var prior = jdbc.query("SELECT id, parts FROM circle_batches WHERE requester=? AND request_id=?",
                    (rs, row) -> {
                        if (command.parts() != rs.getInt(2)) throw new ResponseStatusException(HttpStatus.CONFLICT);
                        return new Receipt(rs.getObject(1, UUID.class));
                    }, actor, command.requestId());
            if (!prior.isEmpty()) return prior.get(0);
            UUID id = UUID.randomUUID();
            jdbc.update("INSERT INTO circle_batches (id,requester,request_id,parts) VALUES (?,?,?,?)",
                    id, actor, command.requestId(), command.parts());
            List<Part> needed = new ArrayList<>();
            for (int n = 1; n <= command.parts(); n++) needed.add(new Part(n, 0, null, null, null));
            allocate(actor, id, needed);
            return new Receipt(id);
        }
        UUID id = command.batchId();
        if (id == null || command.parts() != null) throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
        var current = batch(actor, id);
        if ("STOP".equals(command.action())) {
            if ("SUCCEEDED".equals(current.state())) return new Receipt(id);
            jdbc.update("UPDATE circle_batches SET stopped_at=COALESCE(stopped_at,NOW(6)) WHERE id=? AND requester=?", id, actor);
            for (Part part : current.parts()) {
                if (part.active()) cancellation.cancelUnleased(part.jobId(), actor);
            }
        } else if ("RETRY".equals(command.action()) && command.requestId() != null) {
            if (!jdbc.queryForList("SELECT batch_id FROM circle_retries WHERE batch_id=? AND request_id=?",
                    UUID.class, id, command.requestId()).isEmpty()) return new Receipt(id);
            if (!current.retryable()) throw new ResponseStatusException(HttpStatus.CONFLICT);
            jdbc.update("INSERT INTO circle_retries(batch_id,request_id) VALUES (?,?)", id, command.requestId());
            allocate(actor, id, current.parts().stream().filter(Part::missing).toList());
        } else throw new ResponseStatusException(HttpStatus.BAD_REQUEST);
        return new Receipt(id);
    }

    private void allocate(String actor, UUID batch, List<Part> needed) {
        if (!placement.hostedTrial()) throw new ResponseStatusException(HttpStatus.SERVICE_UNAVAILABLE);
        if (account.wallet(actor).available() < needed.size()) throw new ResponseStatusException(HttpStatus.UNPROCESSABLE_CONTENT);
        // Assign the most constrained parts first. Each reservation removes that
        // node from READY. Any miss rolls back the entire wave, including inputs.
        for (Part part : needed.stream().sorted(java.util.Comparator.comparing(p -> p.number()==2)).toList()) {
            var slots = jdbc.query(PreviewCircleController.SLOT_SQL + BATCH_READY
                    + (part.number() == 2 ? "" : " AND g.vram_bytes>0 ")
                    + PreviewCircleController.PREFERENCE + " LIMIT 1 FOR UPDATE", PreviewCircleController.SLOT, actor);
            if (slots.isEmpty()) throw new ResponseStatusException(HttpStatus.CONFLICT);
            UUID job = circle.reserve(actor, slots.get(0), UUID.randomUUID(), false, part.number());
            jdbc.update("INSERT INTO circle_parts(job_id,batch_id,part_no,attempt) VALUES (?,?,?,?)",
                    job, batch, part.number(), part.attempt()+1);
        }
    }
}
