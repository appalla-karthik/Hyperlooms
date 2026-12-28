package dev.hyperlooms.controlplane.provider;

import java.util.List;

import dev.hyperlooms.controlplane.job.JobPlacement;

import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.stereotype.Service;

@Service
public class ProviderNodeReadService {

    private final JdbcTemplate jdbc;

    private final JobPlacement placement;

    public ProviderNodeReadService(JdbcTemplate jdbc, JobPlacement placement) {
        this.placement = placement;
        this.jdbc = jdbc;
    }

    public List<ProviderNodeView> recentOwned(String ownerSubject) {
        return jdbc.query("""
                SELECT n.id, n.enrollment_state, n.availability_state, n.last_seen_at,
                       n.enrollment_state = 'VERIFIED' AND n.last_seen_at >
                           clock_timestamp() - INTERVAL '90 seconds' AS online,
                       gpu.model, gpu.verification_state, gpu.execution_backend, n.display_name,
                       (
                """ + placement.eligibleRecipe() + """
                       ) AS directml_recipe_id,
                       h.finished, h.succeeded, h.canceled, h.interrupted, h.failed, h.last_success
                FROM provider_nodes n
                LEFT JOIN (
                    SELECT a.node_id, COUNT(*) AS finished,
                        SUM(CASE WHEN a.state = 'SUCCEEDED' THEN 1 ELSE 0 END) AS succeeded,
                        SUM(CASE WHEN a.state = 'CANCELED' THEN 1 ELSE 0 END) AS canceled,
                        SUM(CASE WHEN a.state IN ('LEASE_EXPIRED','NODE_LOST') THEN 1 ELSE 0 END) AS interrupted,
                        SUM(CASE WHEN a.state = 'FAILED' THEN 1 ELSE 0 END) AS failed,
                        MAX(CASE WHEN a.state = 'SUCCEEDED' THEN a.completed_at END) AS last_success
                    FROM job_attempts a JOIN provider_nodes own ON own.id = a.node_id
                    WHERE own.owner_subject = ? AND a.completed_at >= CURRENT_TIMESTAMP - INTERVAL '30 days'
                    GROUP BY a.node_id
                ) h ON h.node_id = n.id
                LEFT JOIN provider_gpus gpu ON gpu.node_id = n.id AND gpu.gpu_uuid = (
                    SELECT gpu_uuid FROM provider_gpus
                    WHERE node_id = n.id ORDER BY reported_at DESC, gpu_uuid LIMIT 1
                )
                WHERE n.owner_subject = ?
                ORDER BY n.created_at DESC, n.id DESC LIMIT 50
                """, (rs, row) -> new ProviderNodeView(
                rs.getObject("id", java.util.UUID.class),
                rs.getBoolean("online") ? "ONLINE" : "OFFLINE",
                rs.getString("enrollment_state"), rs.getString("availability_state"),
                rs.getTimestamp("last_seen_at") == null ? null
                        : rs.getTimestamp("last_seen_at").toInstant(),
                rs.getString("model"), rs.getString("verification_state"), rs.getString("execution_backend"),
                rs.getString("display_name"), rs.getObject("directml_recipe_id", java.util.UUID.class),
                new ProviderNodeView.History(rs.getInt("finished"), rs.getInt("succeeded"),
                        rs.getInt("canceled"), rs.getInt("interrupted"), rs.getInt("failed"),
                        rs.getTimestamp("last_success") == null ? null : rs.getTimestamp("last_success").toInstant())),
                placement.eligibilityParameter(), ownerSubject, ownerSubject);
    }
}
