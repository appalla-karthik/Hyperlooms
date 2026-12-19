package dev.hyperlooms.controlplane.job;

import java.io.ByteArrayInputStream;
import java.io.InputStream;
import java.nio.charset.StandardCharsets;
import java.util.List;

import org.springframework.dao.DuplicateKeyException;
import org.springframework.jdbc.core.JdbcTemplate;

/** Private preview storage for bounded inputs and results. Keys remain server-owned. */
final class MariaDbObjectStore implements InputObjectStore, StagingObjectCleaner {
    private final JdbcTemplate jdbc;

    MariaDbObjectStore(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    @Override
    public InputStream get(String key) {
        return jdbc.query("SELECT content FROM private_objects WHERE object_key = ?",
                (rs, row) -> new ByteArrayInputStream(rs.getBytes(1)), key.getBytes(StandardCharsets.UTF_8))
                .stream().findFirst().orElseThrow(InputObjectMissingException::new);
    }

    @Override
    public void put(String key, byte[] content) {
        store(key, content, true);
    }

    @Override
    public boolean putIfAbsent(String key, byte[] content) {
        try {
            store(key, content, false);
            return true;
        } catch (DuplicateKeyException exists) {
            return false;
        }
    }

    @Override
    public List<String> list(String prefix, int limit) {
        return jdbc.query("""
                SELECT object_key FROM private_objects
                WHERE object_key LIKE ? ORDER BY object_key LIMIT ?
                """, (rs, row) -> new String(rs.getBytes(1), StandardCharsets.UTF_8),
                (prefix + "%").getBytes(StandardCharsets.UTF_8), limit);
    }

    @Override
    public void delete(String key) {
        jdbc.update("DELETE FROM private_objects WHERE object_key = ?", key.getBytes(StandardCharsets.UTF_8));
    }

    private void store(String key, byte[] content, boolean overwrite) {
        if (content.length > InputSnapshotStager.MAX_FILE_BYTES) {
            throw new IllegalArgumentException("Preview object too large");
        }
        jdbc.update("INSERT INTO private_objects (object_key, content) VALUES (?, ?)"
                + (overwrite ? " ON DUPLICATE KEY UPDATE content = VALUES(content)" : ""),
                key.getBytes(StandardCharsets.UTF_8), content);
    }
}
