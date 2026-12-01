package dev.hyperlooms.controlplane.job;

import java.time.Duration;
import java.util.List;
import java.util.Objects;
import java.util.Optional;
import java.util.UUID;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.transaction.support.TransactionTemplate;

/** Bounded, retryable cleanup of staging objects belonging to old terminal jobs. */
final class StagingCleanupService {

    static final int PAGE_SIZE = 64;

    private final JdbcTemplate jdbc;
    private final TransactionTemplate transactions;
    private final StagingObjectCleaner objects;
    private final long retentionSeconds;

    StagingCleanupService(JdbcTemplate jdbc, TransactionTemplate transactions,
            StagingObjectCleaner objects, Duration retention) {
        this.jdbc = Objects.requireNonNull(jdbc, "jdbc");
        this.transactions = Objects.requireNonNull(transactions, "transactions");
        this.objects = Objects.requireNonNull(objects, "objects");
        if (retention == null || retention.compareTo(Duration.ofHours(24)) < 0
                || retention.compareTo(Duration.ofDays(365)) > 0) {
            throw new IllegalArgumentException("staging retention must be 1-365 days");
        }
        this.retentionSeconds = retention.toSeconds();
    }

    Optional<CleanupResult> cleanNext() {
        return transactions.execute(status -> {
            List<UUID> candidates = jdbc.queryForList("""
                    SELECT id FROM jobs
                    WHERE state IN ('SUCCEEDED', 'FAILED', 'CANCELED', 'EXPIRED')
                      AND staging_cleaned_at IS NULL
                      AND updated_at < CURRENT_TIMESTAMP - (? * INTERVAL '1 second')
                    ORDER BY updated_at, id
                    LIMIT 1 FOR UPDATE SKIP LOCKED
                    """, UUID.class, retentionSeconds);
            if (candidates.isEmpty()) {
                return Optional.empty();
            }
            UUID jobId = candidates.get(0);
            String prefix = "jobs/" + jobId + "/staging/";
            List<String> keys = objects.list(prefix, PAGE_SIZE);
            if (keys == null || keys.size() > PAGE_SIZE) {
                throw new IllegalStateException("Object store exceeded bounded cleanup page");
            }
            for (String key : keys) {
                if (key == null || !key.startsWith(prefix)) {
                    throw new IllegalStateException("Object store returned key outside job staging prefix");
                }
                objects.delete(key);
            }
            boolean complete = keys.size() < PAGE_SIZE;
            if (complete) {
                jdbc.update("UPDATE jobs SET staging_cleaned_at = CURRENT_TIMESTAMP WHERE id = ?",
                        jobId);
            }
            return Optional.of(new CleanupResult(jobId, keys.size(), complete));
        });
    }

    record CleanupResult(UUID jobId, int deleted, boolean complete) { }
}
