package dev.hyperlooms.controlplane.provider;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertThrows;

import java.util.UUID;

import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.annotation.Transactional;
import org.springframework.transaction.support.TransactionTemplate;

@Tag("integration")
@SpringBootTest
@Transactional
class WindowsDirectMlTestOperatorIntegrationTest {
    @Autowired JdbcTemplate jdbc;
    @Autowired TransactionTemplate transactions;

    @Test
    void registersPinnedRecipeAndRequiresVerifiedFreshIdleNode() {
        var operator = new WindowsDirectMlTestOperatorService(jdbc, transactions, true);
        String digest = "sha256:" + "c".repeat(64);
        UUID recipeId = operator.registerRecipe(digest);
        assertEquals(recipeId, operator.registerRecipe(digest));
        assertEquals("windows_directml", jdbc.queryForObject(
                "SELECT execution_backend FROM workload_recipes WHERE id = ?", String.class, recipeId));
        assertThrows(IllegalStateException.class,
                () -> operator.registerRecipe("sha256:" + "d".repeat(64)));

        UUID nodeId = UUID.randomUUID();
        String gpuUuid = "GPU-" + nodeId;
        jdbc.update("""
                INSERT INTO provider_nodes
                    (id, owner_subject, enrollment_state, availability_state,
                     protocol_version, last_seen_at)
                VALUES (?, ?, 'VERIFIED', 'OFFLINE', 1, CURRENT_TIMESTAMP)
                """, nodeId, "directml-operator-test:" + nodeId);
        jdbc.update("""
                INSERT INTO provider_certificates
                    (id, node_id, certificate_sha256, not_after, activated_at)
                VALUES (?, ?, ?, CURRENT_TIMESTAMP + INTERVAL '1 day', CURRENT_TIMESTAMP)
                """, UUID.randomUUID(), nodeId, nodeId.toString().replace("-", "").repeat(2));
        jdbc.update("""
                INSERT INTO provider_gpus
                    (node_id, gpu_uuid, model, vram_bytes, driver_version,
                     cuda_version, execution_backend, runtime_version,
                     verification_state, verified_at)
                VALUES (?, ?, 'AMD Radeon RX 6500M', 4294967296, 'test-driver',
                        '', 'windows_directml', 'test-runtime', 'REPORTED', NULL)
                """, nodeId, gpuUuid);
        assertThrows(IllegalStateException.class, () -> operator.enableNode(nodeId, gpuUuid));
        jdbc.update("""
                UPDATE provider_gpus SET verification_state = 'VERIFIED',
                    verified_at = CURRENT_TIMESTAMP WHERE node_id = ? AND gpu_uuid = ?
                """, nodeId, gpuUuid);
        operator.enableNode(nodeId, gpuUuid);
        assertEquals("AVAILABLE", jdbc.queryForObject(
                "SELECT availability_state FROM provider_nodes WHERE id = ?", String.class, nodeId));
        assertThrows(IllegalStateException.class, () -> operator.enableNode(nodeId, gpuUuid));
    }
}
