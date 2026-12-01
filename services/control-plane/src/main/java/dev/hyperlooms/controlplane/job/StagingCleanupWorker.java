package dev.hyperlooms.controlplane.job;

import org.slf4j.Logger;
import org.slf4j.LoggerFactory;
import org.springframework.scheduling.annotation.Scheduled;

final class StagingCleanupWorker {

    private static final Logger LOG = LoggerFactory.getLogger(StagingCleanupWorker.class);
    private final StagingCleanupService service;

    StagingCleanupWorker(StagingCleanupService service) {
        this.service = service;
    }

    @Scheduled(fixedDelayString = "${hyperlooms.staging-cleanup.poll-interval-ms:60000}")
    void poll() {
        int objects = 0;
        for (int batch = 0; batch < 4; batch++) {
            var result = service.cleanNext();
            if (result.isEmpty()) {
                break;
            }
            objects += result.get().deleted();
        }
        if (objects > 0) {
            LOG.info("Removed {} expired job staging objects", objects);
        }
    }
}
