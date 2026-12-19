package dev.hyperlooms.controlplane.provider;

import java.nio.charset.StandardCharsets;
import java.security.GeneralSecurityException;
import java.security.KeyFactory;
import java.security.Signature;
import java.security.spec.X509EncodedKeySpec;
import java.time.Instant;
import java.util.Arrays;
import java.util.Base64;
import java.util.UUID;

import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RequestMapping;
import org.springframework.web.bind.annotation.RestController;

import static dev.hyperlooms.controlplane.provider.ProviderEnrollmentService.HOSTED_MARKER;
import static dev.hyperlooms.controlplane.provider.ProviderEnrollmentService.sha256;

/** Presence over HTTPS for hosts behind a TLS-terminating proxy. No job or certificate authority. */
@RestController
@Profile("mariadb")
@RequestMapping("/api/v1/presence")
@ConditionalOnProperty(name = "hyperlooms.hosted-pairing.enabled", havingValue = "true")
public class HostedPresenceController {
    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final ProviderEnrollmentService enrollment;

    public HostedPresenceController(JdbcTemplate jdbc, TransactionTemplate transactions,
            ProviderEnrollmentService enrollment) {
        this.jdbc = jdbc;
        this.transactions = transactions;
        this.enrollment = enrollment;
    }

    public record Paired(UUID nodeId) { }

    @PostMapping("/pair")
    public ResponseEntity<Paired> pair(@RequestHeader("X-HL-Code") String code,
            @RequestHeader("X-HL-Key") String key, @RequestHeader("X-HL-Proof") String proof) {
        if (!code.matches("HL2-[A-Za-z0-9_-]{43}")) {
            throw new EnrollmentDeniedException();
        }
        byte[] publicKey = decode(key, 44);
        String hash = sha256(code.substring(4));
        Paired paired = transactions.execute(tx -> {
            var ids = jdbc.queryForList("""
                    SELECT id FROM provider_enrollment_invites
                    WHERE token_sha256 = ? AND pairing_server_sha256 = ?
                      AND revoked_at IS NULL AND expires_at > clock_timestamp()
                    FOR UPDATE
                    """, UUID.class, hash, HOSTED_MARKER);
            if (ids.size() != 1) {
                throw new EnrollmentDeniedException();
            }
            verify(publicKey, proof, "HL2/pair/" + code);
            UUID node = ids.get(0);
            var result = enrollment.redeemLocked(hash, node);
            if (result.replayed()) {
                // A dropped response can be retried with the same local key until first contact.
                var keys = jdbc.queryForList("""
                        SELECT k.public_key FROM hosted_device_keys k JOIN provider_nodes n ON k.node_id = n.id
                        WHERE k.node_id = ? AND k.last_signed_ms = 0 AND n.enrollment_state = 'PENDING'
                        """, byte[].class, node);
                if (keys.size() != 1 || !Arrays.equals(keys.get(0), publicKey)) {
                    throw new EnrollmentDeniedException();
                }
            } else {
                jdbc.update("INSERT INTO hosted_device_keys (node_id, public_key) VALUES (?, ?)", node, publicKey);
            }
            return new Paired(node);
        });
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(paired);
    }

    @PostMapping("/heartbeat")
    public ResponseEntity<Void> heartbeat(@RequestHeader("X-HL-Node") UUID node,
            @RequestHeader("X-HL-Time") long signedMs, @RequestHeader("X-HL-Proof") String proof) {
        authenticate(node, signedMs, proof, "HL2/heartbeat/" + node + "/" + signedMs);
        return ResponseEntity.noContent().build();
    }

    public void authenticate(UUID node, long signedMs, String proof, String message) {
        long now = Instant.now().toEpochMilli();
        if (signedMs < now - 60_000 || signedMs > now + 60_000) {
            throw new EnrollmentDeniedException();
        }
        var keys = jdbc.queryForList("SELECT public_key FROM hosted_device_keys WHERE node_id = ?",
                byte[].class, node);
        if (keys.size() != 1) {
            throw new EnrollmentDeniedException();
        }
        verify(keys.get(0), proof, message);
        transactions.executeWithoutResult(tx -> {
            if (jdbc.update("""
                    UPDATE hosted_device_keys SET last_signed_ms = ?
                    WHERE node_id = ? AND public_key = ? AND last_signed_ms < ?
                    """, signedMs, node, keys.get(0), signedMs) != 1
                    || jdbc.update("""
                    UPDATE provider_nodes SET enrollment_state = 'VERIFIED',
                        last_seen_at = CURRENT_TIMESTAMP, updated_at = CURRENT_TIMESTAMP
                    WHERE id = ? AND enrollment_state IN ('PENDING','VERIFIED')
                    """, node) != 1) {
                throw new EnrollmentDeniedException();
            }
        });
    }

    private static byte[] decode(String encoded, int length) {
        try {
            byte[] data = Base64.getUrlDecoder().decode(encoded);
            if (data.length == length) {
                return data;
            }
        } catch (IllegalArgumentException ignored) {
            // Return the same denial as any other invalid proof.
        }
        throw new EnrollmentDeniedException();
    }

    private static void verify(byte[] encoded, String proof, String message) {
        try {
            var key = KeyFactory.getInstance("Ed25519").generatePublic(new X509EncodedKeySpec(encoded));
            var signature = Signature.getInstance("Ed25519");
            signature.initVerify(key);
            signature.update(message.getBytes(StandardCharsets.US_ASCII));
            if (signature.verify(decode(proof, 64))) {
                return;
            }
        } catch (GeneralSecurityException ignored) {
            // Never include credential material in the response.
        }
        throw new EnrollmentDeniedException();
    }

    @ExceptionHandler({EnrollmentDeniedException.class, org.springframework.dao.DuplicateKeyException.class})
    ResponseEntity<Void> denied() {
        return ResponseEntity.status(HttpStatus.FORBIDDEN).cacheControl(CacheControl.noStore()).build();
    }
}
