package dev.hyperlooms.controlplane.job;

import java.util.stream.Stream;

import org.springframework.core.env.Environment;
import org.springframework.stereotype.Component;

/** The same eligibility rules apply to machine listings, submission and both claim queries. */
@Component
public final class JobPlacement {
    private final boolean directMlEnabled;

    public JobPlacement(Environment environment) {
        directMlEnabled = Stream.of("windows-directml-test.enabled", "scheduler.enabled",
                "agent-grpc.enabled", "agent.command-staging-enabled", "agent.input-read-enabled",
                "agent.execution-enabled", "lease-expiry.enabled")
                .allMatch(key -> environment.getProperty("hyperlooms." + key, Boolean.class, false));
    }

    public boolean directMlEnabled() {
        return directMlEnabled;
    }

    // Aliases n, g and r always denote the provider, its GPU and the approved recipe.
    static final String READY = """
            n.enrollment_state = 'VERIFIED'
            AND n.availability_state = 'AVAILABLE'
            AND n.protocol_version = 1
            AND n.last_seen_at > clock_timestamp() - INTERVAL '90 seconds'
            AND g.verification_state = 'VERIFIED'
            AND g.execution_backend = r.execution_backend
            AND g.vram_bytes >= r.min_vram_bytes
            AND EXISTS (
                SELECT 1 FROM provider_certificates c
                WHERE c.node_id = n.id AND c.activated_at IS NOT NULL
                  AND c.revoked_at IS NULL AND c.not_after > clock_timestamp()
            )
            AND NOT EXISTS (
                SELECT 1 FROM gpu_leases l
                WHERE l.node_id = n.id AND l.state IN ('ISSUED', 'ACKNOWLEDGED')
            )
            """;

    private static final String DIRECT_ML = """
            r.execution_backend = 'windows_directml'
            AND r.name = 'windows-directml-linear-regression-v1-test'
            AND r.image_repository = 'builtin.hyperlooms/windows-directml-linear-regression-v1'
            AND r.state = 'APPROVED' AND r.approved_at IS NOT NULL
            """;

    public static final String ELIGIBLE_RECIPE = """
            SELECT r.id FROM workload_recipes r
            CROSS JOIN provider_gpus g
            WHERE g.node_id = n.id AND ? AND
            """ + DIRECT_ML + " AND " + READY + " LIMIT 1";

    // A private job cannot use the shared pool, even after disconnect, retry or ownership change.
    static final String MATCH = READY + """
            AND ((j.target_node_id IS NULL AND r.execution_backend <> 'windows_directml')
                OR (? AND j.target_node_id = n.id AND j.requester_subject = n.owner_subject AND
            """ + DIRECT_ML + "))";
}
