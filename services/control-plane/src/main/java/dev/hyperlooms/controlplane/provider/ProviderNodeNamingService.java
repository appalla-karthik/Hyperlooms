package dev.hyperlooms.controlplane.provider;

import java.text.Normalizer;
import java.util.UUID;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;

@Service
public class ProviderNodeNamingService {

    private final JdbcTemplate jdbc;

    public ProviderNodeNamingService(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    /** A display-only owner label; never used as the certificate or scheduling identity. */
    public String renameOwned(String ownerSubject, UUID nodeId, String requestedName) {
        String displayName = normalize(requestedName);
        int updated = jdbc.update("""
                UPDATE provider_nodes SET display_name = ?, updated_at = CURRENT_TIMESTAMP
                WHERE id = ? AND owner_subject = ?
                """, displayName, nodeId, ownerSubject);
        return updated == 1 ? displayName : null;
    }

    static String normalize(String requestedName) {
        if (requestedName == null || requestedName.length() > 128 ||
                requestedName.codePoints().anyMatch(codePoint ->
                        Character.isISOControl(codePoint) ||
                        Character.getType(codePoint) == Character.FORMAT ||
                        Character.getType(codePoint) == Character.LINE_SEPARATOR ||
                        Character.getType(codePoint) == Character.PARAGRAPH_SEPARATOR)) {
            throw new IllegalArgumentException("machine name must be 1-48 characters");
        }
        String value = Normalizer.normalize(requestedName, Normalizer.Form.NFC)
                .strip().replaceAll("\\s+", " ");
        if (value.isEmpty() || value.codePointCount(0, value.length()) > 48) {
            throw new IllegalArgumentException("machine name must be 1-48 printable characters");
        }
        return value;
    }
}
