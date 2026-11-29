package dev.hyperlooms.controlplane.provider;

import java.util.List;
import java.util.UUID;
import java.util.regex.Pattern;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;
import org.springframework.transaction.support.TransactionTemplate;

/** Local operator-only setup for one private DirectML test; never exposed via HTTP. */
@Service
public final class WindowsDirectMlTestOperatorService {
    private static final String RECIPE_NAME = "windows-directml-linear-regression-v1-test";
    private static final String REPOSITORY = "builtin.hyperlooms/windows-directml-linear-regression-v1";
    private static final Pattern DIGEST = Pattern.compile("^sha256:[0-9a-f]{64}$");
    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final boolean enabled;

    public WindowsDirectMlTestOperatorService(JdbcTemplate jdbc, TransactionTemplate transactions,
            @Value("${hyperlooms.windows-directml-test.enabled:false}") boolean enabled) {
        this.jdbc = jdbc;
        this.transactions = transactions;
        this.enabled = enabled;
    }

    public UUID registerRecipe(String embeddedDigest) {
        requireEnabled();
        if (embeddedDigest == null || !DIGEST.matcher(embeddedDigest).matches()) {
            throw new IllegalArgumentException("invalid embedded DirectML recipe digest");
        }
        return transactions.execute(status -> {
            List<Recipe> existing = jdbc.query("""
                    SELECT id, image_repository, image_digest, execution_backend, state,
                           max_runtime_seconds, min_vram_bytes, approved_at
                    FROM workload_recipes WHERE name = ? FOR UPDATE
                    """, (rs, row) -> new Recipe(rs.getObject("id", UUID.class),
                    rs.getString("image_repository"), rs.getString("image_digest"),
                    rs.getString("execution_backend"), rs.getString("state"),
                    rs.getInt("max_runtime_seconds"), rs.getLong("min_vram_bytes"),
                    rs.getTimestamp("approved_at") != null), RECIPE_NAME);
            if (!existing.isEmpty()) {
                Recipe current = existing.get(0);
                if (!REPOSITORY.equals(current.repository()) || !embeddedDigest.equals(current.digest())
                        || !"windows_directml".equals(current.backend()) || !"APPROVED".equals(current.state())
                        || current.maxRuntimeSeconds() != 180 || current.minVramBytes() != 1073741824L
                        || !current.approved()) {
                    throw new IllegalStateException("existing DirectML test recipe differs; do not overwrite it");
                }
                return current.id();
            }
            UUID id = UUID.randomUUID();
            jdbc.update("""
                    INSERT INTO workload_recipes
                        (id, name, image_repository, image_digest, execution_backend,
                         max_runtime_seconds, min_vram_bytes, state, approved_at)
                    VALUES (?, ?, ?, ?, 'windows_directml', 180, 1073741824,
                            'APPROVED', CURRENT_TIMESTAMP)
                    """, id, RECIPE_NAME, REPOSITORY, embeddedDigest);
            return id;
        });
    }

    public void enableNode(UUID nodeId, String gpuUuid) {
        requireEnabled();
        if (nodeId == null || gpuUuid == null || gpuUuid.isBlank()) {
            throw new IllegalArgumentException("node and GPU identity are required");
        }
        transactions.executeWithoutResult(status -> {
            List<String> candidates = jdbc.query("""
                    SELECT g.gpu_uuid FROM provider_nodes n
                    JOIN provider_gpus g ON g.node_id = n.id
                    WHERE n.id = ? AND g.gpu_uuid = ?
                      AND n.enrollment_state = 'VERIFIED'
                      AND n.availability_state = 'OFFLINE'
                      AND n.last_seen_at > clock_timestamp() - INTERVAL '90 seconds'
                      AND g.execution_backend = 'windows_directml'
                      AND g.verification_state = 'VERIFIED'
                      AND EXISTS (
                          SELECT 1 FROM provider_certificates c
                          WHERE c.node_id = n.id AND c.activated_at IS NOT NULL
                            AND c.revoked_at IS NULL AND c.not_after > clock_timestamp()
                      )
                      AND NOT EXISTS (
                          SELECT 1 FROM gpu_leases l WHERE l.node_id = n.id
                            AND l.state IN ('ISSUED', 'ACKNOWLEDGED')
                      )
                    FOR UPDATE OF n, g
                    """, (rs, row) -> rs.getString(1), nodeId, gpuUuid);
            if (candidates.size() != 1 || jdbc.update("""
                    UPDATE provider_nodes SET availability_state = 'AVAILABLE', updated_at = CURRENT_TIMESTAMP
                    WHERE id = ? AND availability_state = 'OFFLINE'
                    """, nodeId) != 1) {
                throw new IllegalStateException("DirectML test node is not freshly verified and idle");
            }
        });
    }

    private void requireEnabled() {
        if (!enabled) {
            throw new IllegalStateException("Windows DirectML operator test commands are disabled");
        }
    }

    private record Recipe(UUID id, String repository, String digest, String backend,
            String state, int maxRuntimeSeconds, long minVramBytes, boolean approved) { }
}
