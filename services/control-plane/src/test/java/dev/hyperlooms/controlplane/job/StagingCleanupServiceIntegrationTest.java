package dev.hyperlooms.controlplane.job;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;

import java.time.Duration;
import java.util.ArrayList;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Set;
import java.util.UUID;

import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;

@Tag("integration")
@SpringBootTest
class StagingCleanupServiceIntegrationTest {

    @Autowired private JdbcTemplate jdbc;
    @Autowired private TransactionTemplate transactions;

    private final List<UUID> recipes = new ArrayList<>();

    @AfterEach
    void tearDown() {
        for (UUID recipe : recipes) {
            jdbc.update("DELETE FROM jobs WHERE recipe_id = ?", recipe);
            jdbc.update("DELETE FROM workload_recipes WHERE id = ?", recipe);
        }
    }

    @Test
    void removesOnlyOldTerminalStagingAndMarksCompletedJob() {
        UUID canceled = job("CANCELED", 8);
        UUID queued = job("QUEUED", 8);
        UUID recent = job("FAILED", 0);
        MemoryCleaner store = new MemoryCleaner();
        String canceledPrefix = "jobs/" + canceled + "/";
        store.keys.add(canceledPrefix + "staging/manifest.json");
        store.keys.add(canceledPrefix + "staging/files/data.txt");
        store.keys.add(canceledPrefix + "verified/manifest.json");
        store.keys.add(canceledPrefix + "results/output.json");
        store.keys.add("jobs/" + queued + "/staging/manifest.json");
        store.keys.add("jobs/" + recent + "/staging/manifest.json");

        StagingCleanupService service = service(store);
        var result = service.cleanNext().orElseThrow();

        assertEquals(canceled, result.jobId());
        assertEquals(2, result.deleted());
        assertTrue(result.complete());
        assertFalse(store.keys.contains(canceledPrefix + "staging/manifest.json"));
        assertTrue(store.keys.contains(canceledPrefix + "verified/manifest.json"));
        assertTrue(store.keys.contains(canceledPrefix + "results/output.json"));
        assertTrue(store.keys.contains("jobs/" + queued + "/staging/manifest.json"));
        assertTrue(store.keys.contains("jobs/" + recent + "/staging/manifest.json"));
        assertEquals(1L, jdbc.queryForObject("SELECT COUNT(*) FROM jobs WHERE id = ? "
                + "AND staging_cleaned_at IS NOT NULL", Long.class, canceled));
        assertTrue(service.cleanNext().isEmpty());
    }

    @Test
    void retriesPartialDeletionAndNeverMarksFailedBatchComplete() {
        UUID failed = job("FAILED", 8);
        String prefix = "jobs/" + failed + "/staging/";
        MemoryCleaner store = new MemoryCleaner();
        store.keys.add(prefix + "manifest.json");
        store.keys.add(prefix + "files/data.txt");
        store.failOn = prefix + "files/data.txt";
        StagingCleanupService service = service(store);

        assertThrows(IllegalStateException.class, service::cleanNext);
        assertEquals(0L, jdbc.queryForObject("SELECT COUNT(*) FROM jobs WHERE id = ? "
                + "AND staging_cleaned_at IS NOT NULL", Long.class, failed));
        store.failOn = null;
        assertEquals(1, service.cleanNext().orElseThrow().deleted());
        assertTrue(store.keys.isEmpty());
    }

    @Test
    void largePrefixIsDrainedInBoundedPagesBeforeMarkingCompletion() {
        UUID succeeded = job("SUCCEEDED", 8);
        String prefix = "jobs/" + succeeded + "/staging/files/";
        MemoryCleaner store = new MemoryCleaner();
        for (int index = 0; index < 65; index++) {
            store.keys.add(prefix + index);
        }
        StagingCleanupService service = service(store);

        var first = service.cleanNext().orElseThrow();
        assertEquals(64, first.deleted());
        assertFalse(first.complete());
        assertEquals(0L, jdbc.queryForObject("SELECT COUNT(*) FROM jobs WHERE id = ? "
                + "AND staging_cleaned_at IS NOT NULL", Long.class, succeeded));

        var second = service.cleanNext().orElseThrow();
        assertEquals(1, second.deleted());
        assertTrue(second.complete());
        assertTrue(store.keys.isEmpty());
        assertTrue(service.cleanNext().isEmpty());
    }

    @Test
    void rejectsInvalidRetentionAndOutOfPrefixListing() {
        MemoryCleaner store = new MemoryCleaner();
        assertThrows(IllegalArgumentException.class, () -> new StagingCleanupService(
                jdbc, transactions, store, Duration.ofHours(23)));
        UUID expired = job("EXPIRED", 8);
        store.injectOutsidePrefix = true;
        assertThrows(IllegalStateException.class, () -> service(store).cleanNext());
        assertEquals(0L, jdbc.queryForObject("SELECT COUNT(*) FROM jobs WHERE id = ? "
                + "AND staging_cleaned_at IS NOT NULL", Long.class, expired));
    }

    private StagingCleanupService service(MemoryCleaner store) {
        return new StagingCleanupService(jdbc, transactions, store, Duration.ofDays(7));
    }

    private UUID job(String state, int daysAgo) {
        UUID recipe = UUID.randomUUID();
        recipes.add(recipe);
        jdbc.update("""
                INSERT INTO workload_recipes
                    (id, name, image_repository, image_digest, max_runtime_seconds,
                     min_vram_bytes, state, approved_at)
                VALUES (?, ?, 'registry.example.invalid/hyperlooms/test', ?,
                        60, 1073741824, 'APPROVED', CURRENT_TIMESTAMP)
                """, recipe, "cleanup-" + recipe, "sha256:" + "a".repeat(64));
        UUID id = UUID.randomUUID();
        jdbc.update("""
                INSERT INTO jobs
                    (id, requester_subject, recipe_id, state, idempotency_key,
                     request_sha256, updated_at)
                VALUES (?, ?, ?, ?, ?, ?, CURRENT_TIMESTAMP - (? * INTERVAL '1 day'))
                """, id, "cleanup-test:" + id, recipe, state, "cleanup-" + id,
                "a".repeat(64), daysAgo);
        return id;
    }

    private static final class MemoryCleaner implements StagingObjectCleaner {
        final Set<String> keys = new LinkedHashSet<>();
        String failOn;
        boolean injectOutsidePrefix;

        @Override
        public List<String> list(String prefix, int limit) {
            if (injectOutsidePrefix) {
                return List.of("jobs/other/staging/manifest.json");
            }
            return keys.stream().filter(key -> key.startsWith(prefix)).limit(limit).toList();
        }

        @Override
        public void delete(String key) {
            if (key.equals(failOn)) {
                throw new IllegalStateException("transient object store failure");
            }
            keys.remove(key);
        }
    }
}
