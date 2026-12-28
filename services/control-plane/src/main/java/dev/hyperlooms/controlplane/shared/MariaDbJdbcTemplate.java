package dev.hyperlooms.controlplane.shared;

import javax.sql.DataSource;

import org.springframework.context.annotation.Profile;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.jdbc.core.PreparedStatementSetter;
import org.springframework.jdbc.core.ResultSetExtractor;
import org.springframework.stereotype.Component;

/**
 * Translate the fixed SQL fragments used by the control plane before JDBC binds values.
 * MariaDB locks all joined rows for FOR UPDATE and supports INSERT RETURNING since 10.5.
 */
@Component
@Profile("mariadb")
public class MariaDbJdbcTemplate extends JdbcTemplate {

    public MariaDbJdbcTemplate(DataSource dataSource) {
        super(dataSource);
    }

    private static String dialect(String sql) {
        return sql.replace("clock_timestamp()", "SYSDATE(6)")
                .replace("CURRENT_TIMESTAMP", "CURRENT_TIMESTAMP(6)")
                .replace("INTERVAL '90 seconds'", "INTERVAL 90 SECOND")
                .replace("INTERVAL '30 days'", "INTERVAL 30 DAY")
                .replace("INTERVAL '2 minutes'", "INTERVAL 2 MINUTE")
                .replace("(? * INTERVAL '1 second')", "INTERVAL ? SECOND")
                .replace("jsonb_build_object(", "JSON_OBJECT(")
                .replace(" AS text)", " AS CHAR)")
                .replace("'jobs/' || j.id::text || '/verified/%'", "CONCAT('jobs/', j.id, '/verified/%')")
                .replace("ON CONFLICT (node_id, gpu_uuid) DO UPDATE SET", "ON DUPLICATE KEY UPDATE")
                .replaceAll("EXCLUDED\\.([a-z_]+)", "VALUES($1)")
                .replace("ON CONFLICT (command_id) DO NOTHING", "ON DUPLICATE KEY UPDATE command_id = command_id")
                .replace("FOR SHARE OF r SKIP LOCKED", "")
                .replaceAll("FOR UPDATE OF [a-z](?:, [a-z])*\\b", "FOR UPDATE");
    }

    @Override
    public <T> T query(String sql, PreparedStatementSetter setter, ResultSetExtractor<T> extractor) {
        return super.query(dialect(sql), setter, extractor);
    }

    @Override
    public <T> T query(String sql, ResultSetExtractor<T> extractor) {
        return super.query(dialect(sql), extractor);
    }

    @Override
    public int update(String sql, PreparedStatementSetter setter) {
        return super.update(dialect(sql), setter);
    }

    @Override
    public int update(String sql) {
        return super.update(dialect(sql));
    }
}
