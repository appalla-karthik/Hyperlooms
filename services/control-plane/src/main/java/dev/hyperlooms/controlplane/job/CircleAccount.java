package dev.hyperlooms.controlplane.job;

import java.util.List;
import java.util.UUID;

import org.springframework.jdbc.core.JdbcTemplate;

/** Personal projections only. No provider or requester identifiers cross accounts. */
final class CircleAccount {
    // Non-transferable trial allowance, applied once to the stable subject, never per rejoin.
    static final int ALLOWANCE = 8;
    private final JdbcTemplate jdbc;

    CircleAccount(JdbcTemplate jdbc) {
        this.jdbc = jdbc;
    }

    record Wallet(int allowance, long earned, long spent, long reserved, long available) { }
    record Entry(String direction, int units, long minutesAgo) { }
    record Passport(UUID nodeId, long accepted, long failed, long interrupted, long canceled,
                    Long lastSuccessMinutesAgo, String history) { }

    // One statement sees a coherent balance even if a provider finishes while
    // this requester is reserving. A nonterminal job is the reservation itself.
    Wallet wallet(String actor) {
        return jdbc.queryForObject("""
                SELECT (SELECT COUNT(*) FROM circle_transfers WHERE credit=?),
                       (SELECT COUNT(*) FROM circle_transfers WHERE debit=?),
                       (SELECT COUNT(*) FROM circle_batches b
                        JOIN circle_parts cp ON cp.batch_id=b.id JOIN jobs j ON j.id=cp.job_id
                        WHERE b.requester=? AND j.state NOT IN ('FAILED','CANCELED','EXPIRED','RETRY_WAIT','SUCCEEDED'))
                """, (rs, row) -> {
                    long earned = rs.getLong(1), spent = rs.getLong(2), held = rs.getLong(3);
                    return new Wallet(ALLOWANCE, earned, spent, held, ALLOWANCE + earned - spent - held);
                }, actor, actor, actor);
    }

    List<Entry> statement(String actor) {
        return jdbc.query("""
                SELECT IF(credit=?, 'EARNED', 'SPENT'), units,
                       GREATEST(0,TIMESTAMPDIFF(MINUTE,recorded_at,NOW(6)))
                FROM circle_transfers WHERE debit=? OR credit=?
                ORDER BY recorded_at DESC, job_id LIMIT 12
                """, (rs, row) -> new Entry(rs.getString(1), rs.getInt(2), rs.getLong(3)), actor, actor, actor);
    }

    List<Passport> passports(String actor) {
        return jdbc.query("""
                SELECT n.id, COUNT(IF(a.state='SUCCEEDED',1,NULL)), COUNT(IF(a.state='FAILED',1,NULL)),
                       COUNT(IF(a.state IN ('LEASE_EXPIRED','NODE_LOST'),1,NULL)),
                       COUNT(IF(a.state='CANCELED',1,NULL)),
                       TIMESTAMPDIFF(MINUTE,MAX(IF(a.state='SUCCEEDED', a.completed_at, NULL)),NOW(6))
                FROM provider_nodes n
                LEFT JOIN job_attempts a ON a.node_id=n.id AND a.completed_at >= NOW(6) - INTERVAL 30 DAY
                 AND EXISTS (SELECT 1 FROM preview_allocations pa WHERE pa.job_id=a.job_id
                             AND pa.provider=n.owner_subject AND pa.node_id=n.id)
                WHERE n.owner_subject=? GROUP BY n.id ORDER BY n.id LIMIT 100
                """, (rs, row) -> new Passport(rs.getObject(1, UUID.class), rs.getLong(2), rs.getLong(3),
                rs.getLong(4), rs.getLong(5), rs.getObject(6, Long.class),
                rs.getLong(2) + rs.getLong(3) < 5 ? "NEW" : "ESTABLISHED"), actor);
    }
}
