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
                       gpu.model, gpu.verification_state, n.display_name,
                       (
                """ + placement.eligibleRecipe() + """
                       ) AS directml_recipe_id
                FROM provider_nodes n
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
                rs.getString("model"), rs.getString("verification_state"),
                rs.getString("display_name"), rs.getObject("directml_recipe_id", java.util.UUID.class)),
                placement.eligibilityParameter(), ownerSubject);
    }
}
