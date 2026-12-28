package dev.hyperlooms.controlplane.job;

import java.util.stream.Stream;

import org.springframework.core.env.Environment;
import org.springframework.stereotype.Component;

/** The same eligibility rules apply to machine listings, submission and both claim queries. */
@Component
public final class JobPlacement {
    private final boolean directMlEnabled;
    private final boolean hostedEnabled;

    public boolean hostedTrial() {
        return hostedEnabled;
    }

    public JobPlacement(Environment environment) {
        hostedEnabled = environment.matchesProfiles("mariadb")
                && environment.getProperty("hyperlooms.hosted-pairing.enabled", Boolean.class, false)
                && environment.getProperty("hyperlooms.lease-expiry.enabled", Boolean.class, false)
                && environment.getProperty("hyperlooms.hosted-trial.enabled", Boolean.class, true);
        directMlEnabled = !hostedTrial() && Stream.of("windows-directml-test.enabled", "scheduler.enabled",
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

    public static final String AMD_PIN = DIRECT_ML + """
            AND r.image_digest = 'sha256:d8f65e3e3fa22be74451f28805b1c1d3dca8ccfd157a96108849331f65f8a983'
            AND r.max_runtime_seconds = 180 AND r.min_vram_bytes = 1073741824
            """;

    static final String INTEL_DIGEST = "sha256:7f101f7531b1a736909b99f5aea07331e176c32ee94d4ddc98e67322d7c707bd";
    public static final String INTEL_MODEL = "Intel(R) UHD Graphics 620";
    public static final String INTEL_PIN = """
            r.execution_backend = 'windows_directml'
            AND r.name = 'windows-directml-uhd620-linear-v1-test'
            AND r.image_repository = 'builtin.hyperlooms/windows-directml-uhd620-linear-v1'
            AND r.state = 'APPROVED' AND r.approved_at IS NOT NULL
            AND r.max_runtime_seconds = 180 AND r.min_vram_bytes = 0
            """ + " AND r.image_digest = '" + INTEL_DIGEST + "'";
    public static final String DIGITS_DIGEST = "sha256:ac0223c0ecb41cb47210915e915e15523e6fbc7e017a6151f8c6729a53c771b9";
    public static final String DIGITS_PIN = """
            r.execution_backend='native_digits' AND r.name='native-digits-v1'
            AND r.image_repository='builtin.hyperlooms/digits-v1'
            AND r.max_runtime_seconds=180 AND r.min_vram_bytes=0
            AND r.state='APPROVED' AND r.approved_at IS NOT NULL
            """ + " AND r.image_digest='" + DIGITS_DIGEST + "'";

    static final String PINNED = "((g.execution_backend='native_digits' AND g.vram_bytes=0 AND "
            + DIGITS_PIN + ") OR (g.vram_bytes >= 1073741824 AND " + AMD_PIN
            + ") OR (g.vram_bytes = 0 AND g.model = '" + INTEL_MODEL + "' AND " + INTEL_PIN + "))";

    // The private HTTPS path has no certificate and never enters the general scheduler.
    public String eligibleRecipe() {
        if (!hostedTrial()) {
            return ELIGIBLE_RECIPE;
        }
        return """
                SELECT r.id FROM workload_recipes r
                CROSS JOIN hosted_trials t
                JOIN provider_gpus g ON g.node_id = t.node_id AND g.gpu_uuid = t.gpu_uuid
                JOIN hosted_reviews h ON h.node_id = t.node_id AND h.gpu_uuid = t.gpu_uuid
                WHERE t.node_id = n.id AND ? AND h.decision = 'APPROVED' AND h.circle_id = 'preview'
                  AND h.digest = r.image_digest AND h.owner_subject = n.owner_subject
                  AND n.last_seen_at > clock_timestamp() - INTERVAL '90 seconds'
                  AND n.enrollment_state = 'VERIFIED' AND n.availability_state = 'AVAILABLE'
                  AND g.verification_state = 'VERIFIED' AND g.execution_backend = r.execution_backend
                  AND g.vram_bytes >= r.min_vram_bytes AND t.job_id IS NULL AND t.circle_id IS NULL
                  AND t.poll_until > clock_timestamp() AND t.deadline > clock_timestamp()
                  AND
                """ + PINNED + " LIMIT 1";
    }

    public Object eligibilityParameter() {
        return hostedTrial() || directMlEnabled;
    }

    // A private job cannot use the shared pool, even after disconnect, retry or ownership change.
    static final String MATCH = READY + """
            AND ((j.target_node_id IS NULL AND r.execution_backend = 'cuda')
                OR (? AND j.target_node_id = n.id AND j.requester_subject = n.owner_subject AND
            """ + DIRECT_ML + "))";
}
