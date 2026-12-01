package dev.hyperlooms.controlplane.job;

import java.util.List;
import java.util.Objects;
import java.util.UUID;

import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.model.DeleteObjectRequest;
import software.amazon.awssdk.services.s3.model.ListObjectsV2Request;

final class S3StagingObjectCleaner implements StagingObjectCleaner {

    private final S3Client client;
    private final String bucket;

    S3StagingObjectCleaner(S3Client client, String bucket) {
        this.client = Objects.requireNonNull(client, "client");
        if (bucket == null || bucket.isBlank()) {
            throw new IllegalArgumentException("bucket is required");
        }
        this.bucket = bucket;
    }

    @Override
    public List<String> list(String prefix, int limit) {
        requireStagingKey(prefix);
        if (!prefix.endsWith("/staging/")) {
            throw new IllegalArgumentException("list must use an exact job staging prefix");
        }
        if (limit < 1 || limit > 64) {
            throw new IllegalArgumentException("invalid cleanup page size");
        }
        return client.listObjectsV2(ListObjectsV2Request.builder()
                .bucket(bucket).prefix(prefix).maxKeys(limit).build())
                .contents().stream().map(object -> object.key()).toList();
    }

    @Override
    public void delete(String key) {
        requireStagingKey(key);
        client.deleteObject(DeleteObjectRequest.builder().bucket(bucket).key(key).build());
    }

    private static void requireStagingKey(String key) {
        if (key == null || !key.startsWith("jobs/")) {
            throw new IllegalArgumentException("not a job staging key");
        }
        int separator = key.indexOf('/', "jobs/".length());
        if (separator < 0) {
            throw new IllegalArgumentException("not a job staging key");
        }
        String rawId = key.substring("jobs/".length(), separator);
        UUID id;
        try {
            id = UUID.fromString(rawId);
        } catch (IllegalArgumentException exception) {
            throw new IllegalArgumentException("invalid job staging key", exception);
        }
        if (!id.toString().equals(rawId)
                || !key.startsWith("jobs/" + rawId + "/staging/")) {
            throw new IllegalArgumentException("not a job staging key");
        }
    }
}
