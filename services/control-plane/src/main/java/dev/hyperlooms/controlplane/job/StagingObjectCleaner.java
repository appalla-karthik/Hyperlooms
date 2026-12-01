package dev.hyperlooms.controlplane.job;

import java.util.List;

/** Only exact, server-owned staging keys may be passed to this interface. */
interface StagingObjectCleaner {

    List<String> list(String prefix, int limit);

    void delete(String key);
}
