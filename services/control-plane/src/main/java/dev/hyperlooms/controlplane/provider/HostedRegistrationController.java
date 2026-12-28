package dev.hyperlooms.controlplane.provider;

import java.io.IOException;
import java.time.Instant;
import java.util.Base64;
import java.util.UUID;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.ObjectMapper;
import dev.hyperlooms.controlplane.job.JobPlacement;
import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.dao.DuplicateKeyException;
import org.springframework.http.HttpStatus;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.annotation.AuthenticationPrincipal;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.web.bind.annotation.RestController;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestBody;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.ResponseStatus;

import static dev.hyperlooms.controlplane.provider.ProviderEnrollmentService.sha256;

@RestController
@Profile("mariadb")
@ConditionalOnProperty(name = {"hyperlooms.hosted-pairing.enabled", "hyperlooms.requester-api.enabled"},
        havingValue = "true")
public class HostedRegistrationController {
    private static final ObjectMapper JSON = new ObjectMapper()
            .enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS)
            .disable(DeserializationFeature.ACCEPT_FLOAT_AS_INT);
    private final JdbcTemplate jdbc;

    public HostedRegistrationController(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    public record Challenge(String challenge) { }
    public record Confirmation(UUID nodeId, String account, String owner) { }
    public record Report(int version, long checked, boolean passed, int values, String gpu, String model,
                         long vram, String driver, String runtime, String digest) { }

    public static String label(Jwt jwt) {
        String name = jwt.getClaimAsString("preferred_username");
        return name != null && !name.isBlank() && name.length() <= 180 ? name
                : RequesterIdentity.fromVerifiedJwt(jwt).substring(0, 17);
    }

    @PostMapping("/api/v1/providers/authorize")
    @Transactional
    public Challenge authorize(@AuthenticationPrincipal Jwt jwt, @RequestBody Challenge request) {
        String owner = RequesterIdentity.fromVerifiedJwt(jwt);
        String challenge = request.challenge();
        require(challenge != null && challenge.matches("[0-9a-f]{64}"));
        jdbc.update("DELETE FROM provider_authorizations WHERE expires_at < CURRENT_TIMESTAMP LIMIT 100");
        require(jdbc.queryForObject("""
                SELECT COUNT(*) FROM provider_authorizations
                WHERE owner_subject = ? AND expires_at > CURRENT_TIMESTAMP
                """, Integer.class, owner) < 10);
        jdbc.update("""
                INSERT INTO provider_authorizations (challenge, owner_subject, account_label, expires_at)
                VALUES (?,?,?,CURRENT_TIMESTAMP + INTERVAL 10 MINUTE)
                """, challenge, owner, label(jwt));
        return request;
    }

    // The browser sees only a commitment to the device key and a fresh nonce.
    // A second, account-bound signature is required after local confirmation.
    @PostMapping("/api/v1/presence/register")
    @Transactional
    public Confirmation register(@RequestHeader("X-HL-Key") String key, @RequestHeader("X-HL-Nonce") String nonce,
            @RequestHeader("X-HL-Owner") String owner, @RequestHeader("X-HL-Report") String encoded,
            @RequestHeader("X-HL-Proof") String proof) {
        require(nonce.matches("[a-f0-9]{64}") && encoded.length() <= 2048 && key.matches("[\\w-]{59}"));
        byte[] pub = HostedPresenceController.decode(key, 44);
        String challenge = sha256(key + "/" + nonce);
        HostedPresenceController.verify(pub, proof, "HL3/register/" + challenge + "/" + owner + "/" + encoded);
        Report report;
        try {
            report = JSON.readValue(Base64.getUrlDecoder().decode(encoded), Report.class);
        } catch (IllegalArgumentException | IOException e) {
            throw new EnrollmentDeniedException();
        }
        validate(report);
        var rows = jdbc.query("""
                SELECT node_id, account_label, owner_subject FROM provider_authorizations
                WHERE challenge = ? AND expires_at > CURRENT_TIMESTAMP FOR UPDATE
                """, (rs, i) -> new Confirmation(rs.getObject(1, UUID.class), rs.getString(2), rs.getString(3)), challenge);
        require(rows.size() == 1);
        var ticket = rows.get(0);
        if ("check".equals(owner)) {
            require(ticket.nodeId() == null);
            return ticket;
        }
        require(owner.equals(ticket.owner()));
        if (ticket.nodeId() != null) {
            // A lost response can only recover the original binding, never reapply a report.
            require(jdbc.queryForObject("""
                    SELECT COUNT(*) FROM hosted_device_keys k JOIN provider_nodes n ON k.node_id = n.id
                    WHERE k.node_id = ? AND k.public_key = ? AND n.enrollment_state <> 'REVOKED'
                    """, Integer.class, ticket.nodeId(), pub) == 1);
            return ticket;
        }
        var existing = jdbc.queryForList("SELECT node_id FROM hosted_device_keys WHERE public_key = ? FOR UPDATE",
                UUID.class, pub);
        UUID node = existing.isEmpty() ? UUID.randomUUID() : existing.get(0);
        if (existing.isEmpty()) {
            jdbc.update("""
                    INSERT INTO provider_nodes (id, owner_subject, enrollment_state, availability_state)
                    VALUES (?, ?, 'PENDING', 'OFFLINE')
                    """, node, owner);
            jdbc.update("INSERT INTO hosted_device_keys (node_id, public_key) VALUES (?, ?)", node, pub);
        }
        require(!jdbc.queryForList("""
                SELECT id FROM provider_nodes WHERE id = ? AND owner_subject = ? AND enrollment_state <> 'REVOKED'
                AND availability_state = 'OFFLINE' FOR UPDATE
                """, UUID.class, node, owner).isEmpty());
        submit(node, owner, report, encoded);
        jdbc.update("UPDATE provider_authorizations SET node_id = ? WHERE challenge = ?", node, challenge);
        return new Confirmation(node, ticket.account(), owner);
    }

    private void validate(Report r) {
        long now = System.currentTimeMillis();
        boolean digits = r != null && JobPlacement.DIGITS_DIGEST.equals(r.digest());
        require(r != null && r.version() == 1 && r.passed() && r.values() == (digits ? 640 : 256)
                && r.checked() >= now - 900000 && r.checked() <= now + 60000
                && r.gpu() != null && r.gpu().matches("GPU-[a-f0-9]{8}(?:-[a-f0-9]{4}){3}-[a-f0-9]{12}")
                && r.model() != null && r.model().length() <= 150
                && r.driver() != null && r.driver().matches("[\\w.+-]{1,100}")
                && r.runtime() != null && r.runtime().matches("[\\w.+-]{1,64}/[\\w.+-]{1,64}"));
        if (digits) require(r.runtime().matches("((windows|linux)-amd64-(cuda|opencl)|linux-amd64-hip|linux-arm64-cuda|darwin-arm64-metal)/digits-v1")
                && r.model().matches("[a-zA-Z0-9 ()_.+-]{1,150}") && !r.model().isBlank());
        boolean shared = digits || JobPlacement.INTEL_MODEL.equals(r.model());
        require(shared ? r.vram() == 0 : r.model().matches("(?i)[\\w ()-]*Radeon[\\w ()-]* RX [0-9]{3,5}[A-Z]*[\\w ()-]*")
                && r.vram() >= (1L << 30) && r.vram() <= (64L << 30) && r.vram() % (1L << 30) == 0);
        require(jdbc.queryForList("SELECT r.id FROM workload_recipes r WHERE r.image_digest = ? AND "
                + (digits ? JobPlacement.DIGITS_PIN : shared ? JobPlacement.INTEL_PIN : JobPlacement.AMD_PIN), UUID.class, r.digest()).size() == 1);
    }

    private void submit(UUID node, String owner, Report r, String encoded) {
        String evidence = sha256(String.join("/", r.gpu(), r.model(), Long.toString(r.vram()), r.driver(),
                r.runtime(), r.digest()));
        var current = jdbc.queryForList("SELECT evidence FROM hosted_reviews WHERE node_id = ? FOR UPDATE",
                String.class, node);
        if (current.contains(evidence)) {
            return;
        }
        // A fresh report cannot clear an operator suspension or rejection.
        require(jdbc.queryForList("""
                SELECT node_id FROM hosted_reviews WHERE node_id = ? AND decision IN ('SUSPENDED','REJECTED','REVOKED')
                """, UUID.class, node).isEmpty());
        jdbc.update("""
                UPDATE provider_gpus SET verification_state = 'REPORTED', verified_at = NULL
                WHERE node_id = ? AND execution_backend IN ('windows_directml','native_digits')
                """, node);
        jdbc.update("""
                INSERT INTO provider_gpus (node_id,gpu_uuid,model,vram_bytes,driver_version,cuda_version,execution_backend)
                VALUES (?,?,?,?,?,'n/a',?)
                ON DUPLICATE KEY UPDATE model = VALUES(model), vram_bytes = VALUES(vram_bytes),
                    execution_backend = VALUES(execution_backend),
                    driver_version = VALUES(driver_version), reported_at = CURRENT_TIMESTAMP,
                    verification_state = 'REPORTED', verified_at = NULL
                """, node, r.gpu(), r.model(), r.vram(), r.driver(),
                JobPlacement.DIGITS_DIGEST.equals(r.digest()) ? "native_digits" : "windows_directml");
        jdbc.update("""
                INSERT INTO hosted_reviews
                  (node_id,owner_subject,gpu_uuid,digest,runtime_versions,evidence,report,checked_at,revision,decision)
                VALUES (?,?,?,?,?,?,?,?,?,'PENDING')
                ON DUPLICATE KEY UPDATE gpu_uuid = VALUES(gpu_uuid), digest = VALUES(digest),
                  runtime_versions = VALUES(runtime_versions), evidence = VALUES(evidence), report = VALUES(report),
                  checked_at = VALUES(checked_at), revision = VALUES(revision), decision = 'PENDING', reason = ''
                """, node, owner, r.gpu(), r.digest(), r.runtime(), evidence, encoded,
                java.sql.Timestamp.from(Instant.ofEpochMilli(r.checked())), UUID.randomUUID());
        audit(jdbc, node, owner);
    }

    static void audit(JdbcTemplate jdbc, UUID node, String actor) {
        jdbc.update("""
                INSERT INTO hosted_review_history (revision,node_id,circle_id,actor,owner_subject,decision,reason,evidence,report)
                SELECT revision,node_id,circle_id,?,owner_subject,decision,reason,evidence,report
                FROM hosted_reviews WHERE node_id = ?
                """, actor, node);
    }

    static void require(boolean ok) {
        if (!ok) {
            throw new EnrollmentDeniedException();
        }
    }

    @ExceptionHandler({EnrollmentDeniedException.class, DuplicateKeyException.class})
    @ResponseStatus(HttpStatus.FORBIDDEN)
    void denied() { }
}
