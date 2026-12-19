package dev.hyperlooms.controlplane.job;

import java.time.Duration;

import org.springframework.beans.factory.annotation.Value;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Bean;
import org.springframework.context.annotation.Profile;
import org.springframework.context.annotation.Configuration;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.scheduling.annotation.EnableScheduling;
import org.springframework.transaction.support.TransactionTemplate;

import software.amazon.awssdk.services.s3.S3Client;

/** Off by default. Only clean terminal jobs under their exact staging prefix. */
@Configuration(proxyBeanMethods = false)
@ConditionalOnProperty(prefix = "hyperlooms.staging-cleanup", name = "enabled",
        havingValue = "true")
@EnableScheduling
class StagingCleanupSchedulingConfiguration {

    @Bean
    @Profile("mariadb")
    StagingCleanupService databaseStagingCleanup(JdbcTemplate jdbc,
            TransactionTemplate transactions, MariaDbObjectStore objects,
            @Value("${hyperlooms.staging-cleanup.retention-hours:168}") long retentionHours) {
        return new StagingCleanupService(jdbc, transactions, objects, Duration.ofHours(retentionHours));
    }

    @Bean
    @Profile("!mariadb")
    StagingCleanupService stagingCleanupService(JdbcTemplate jdbc,
            TransactionTemplate transactions, S3Client requesterInputS3Client,
            @Value("${hyperlooms.requester-api.storage.bucket:}") String bucket,
            @Value("${hyperlooms.staging-cleanup.retention-hours:168}") long retentionHours) {
        return new StagingCleanupService(jdbc, transactions,
                new S3StagingObjectCleaner(requesterInputS3Client, bucket),
                Duration.ofHours(retentionHours));
    }

    @Bean
    StagingCleanupWorker stagingCleanupWorker(StagingCleanupService service) {
        return new StagingCleanupWorker(service);
    }
}
