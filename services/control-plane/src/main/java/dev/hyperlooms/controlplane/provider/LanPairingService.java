package dev.hyperlooms.controlplane.provider;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Path;
import java.util.HexFormat;
import java.util.UUID;
import java.util.concurrent.TimeUnit;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;

import static dev.hyperlooms.controlplane.provider.ProviderEnrollmentService.sha256;

/** Trusted, short-lived LAN preview only. Never receives the provider's private key. */
final class LanPairingService {
    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final ProviderEnrollmentService enrollment;
    private final ProviderIdentityService identities;
    private final OperatorCertificateVerifier verifier;
    private final Path helper;
    private final Path directory;
    private final String fingerprint;

    LanPairingService(JdbcTemplate jdbc, TransactionTemplate transactions,
            ProviderEnrollmentService enrollment, ProviderIdentityService identities,
            Path helper, Path directory, byte[] fingerprint) {
        this.jdbc = jdbc;
        this.transactions = transactions;
        this.enrollment = enrollment;
        this.identities = identities;
        this.helper = helper;
        this.directory = directory;
        this.verifier = new OperatorCertificateVerifier(directory.resolve("ca.pem").toString());
        this.fingerprint = HexFormat.of().formatHex(fingerprint);
    }

    ProviderEnrollmentInvite issue(String owner) {
        return transactions.execute(tx -> {
            var invite = enrollment.issueOwnerInvite(owner);
            jdbc.update("UPDATE provider_enrollment_invites SET pairing_server_sha256 = ? WHERE id = ?",
                    fingerprint, invite.inviteId());
            return invite;
        });
    }

    UUID lookup(String token) {
        return requireInvite(token, false).id();
    }

    private record Invite(UUID id, String csrHash, String leaf) { }

    private Invite requireInvite(String token, boolean lock) {
        if (token == null || !token.matches("[A-Za-z0-9_-]{43}")) {
            throw new EnrollmentDeniedException();
        }
        var rows = jdbc.query("""
                SELECT i.id, i.pairing_csr_sha256, i.pairing_leaf_pem
                FROM provider_enrollment_invites i
                WHERE i.token_sha256 = ? AND i.pairing_server_sha256 = ?
                  AND i.revoked_at IS NULL AND i.expires_at > clock_timestamp()
                  AND (i.consumed_at IS NULL OR EXISTS (
                    SELECT 1 FROM provider_nodes n JOIN provider_certificates c ON n.id = c.node_id
                    WHERE n.id = i.node_id AND n.enrollment_state = 'PENDING'
                      AND c.revoked_at IS NULL AND c.not_after > clock_timestamp()))
                """ + (lock ? " FOR UPDATE OF i" : ""), (rs, n) -> new Invite(
                rs.getObject(1, UUID.class), rs.getString(2), rs.getString(3)), sha256(token), fingerprint);
        if (rows.size() != 1) {
            throw new EnrollmentDeniedException();
        }
        return rows.get(0);
    }

    String activate(String token, String csr) {
        if (csr == null || csr.length() > 4096 || !csr.startsWith("-----BEGIN CERTIFICATE REQUEST-----")) {
            throw new EnrollmentDeniedException();
        }
        return transactions.execute(tx -> {
            Invite invite = requireInvite(token, true);
            String digest = sha256(csr);
            if (invite.leaf() != null) {
                if (!digest.equals(invite.csrHash())) {
                    throw new EnrollmentDeniedException();
                }
                return invite.leaf();
            }
            String leaf = sign(invite.id(), csr);
            var cert = verifier.verifyClientCertificate(
                    new ByteArrayInputStream(leaf.getBytes(StandardCharsets.US_ASCII)));
            var result = enrollment.redeemLocked(sha256(token), invite.id());
            if (result.replayed()) {
                throw new EnrollmentDeniedException();
            }
            identities.bindExpectedCertificate(invite.id(), cert);
            if (jdbc.update("""
                    UPDATE provider_enrollment_invites SET pairing_csr_sha256 = ?, pairing_leaf_pem = ?
                    WHERE id = ? AND expires_at > clock_timestamp() AND revoked_at IS NULL
                    """, digest, leaf, invite.id()) != 1) {
                throw new EnrollmentDeniedException();
            }
            return leaf;
        });
    }

    private String sign(UUID nodeId, String csr) {
        try {
            var command = new ProcessBuilder(helper.toString(), "sign-stdin", directory.toString(), nodeId.toString())
                    .redirectError(ProcessBuilder.Redirect.DISCARD);
            command.environment().keySet().removeIf(key -> key.startsWith("HYPERLOOMS_"));
            Process signer = command.start();
            try (var output = signer.getInputStream()) {
                try (var input = signer.getOutputStream()) {
                    input.write(csr.getBytes(StandardCharsets.US_ASCII));
                }
                if (!signer.waitFor(8, TimeUnit.SECONDS)) {
                    throw new IllegalStateException("LAN signer timed out");
                }
                if (signer.exitValue() != 0) {
                    throw new EnrollmentDeniedException();
                }
                return new String(output.readNBytes(4096), StandardCharsets.US_ASCII);
            } finally {
                if (signer.isAlive()) {
                    signer.destroyForcibly();
                }
            }
        } catch (InterruptedException ex) {
            Thread.currentThread().interrupt();
            throw new IllegalStateException("LAN signer interrupted", ex);
        } catch (IOException ex) {
            throw new IllegalStateException("LAN signer unavailable", ex);
        }
    }
}
