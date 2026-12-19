package dev.hyperlooms.controlplane.job;

import java.nio.charset.StandardCharsets;
import java.util.UUID;

import dev.hyperlooms.controlplane.provider.ProviderEnrollmentService;
import dev.hyperlooms.controlplane.provider.ProviderNodeReadService;
import dev.hyperlooms.controlplane.provider.OwnerInviteLimitExceededException;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.test.context.ActiveProfiles;
import org.springframework.transaction.annotation.Transactional;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

@Tag("integration")
@EnabledIfEnvironmentVariable(named = "HYPERLOOMS_DATABASE_URL", matches = "jdbc:mariadb://127[.]0[.]0[.]1:23316/hl_core")
@ActiveProfiles("mariadb")
@SpringBootTest(properties = {
        "hyperlooms.requester-api.enabled=true",
        "hyperlooms.hosted-pairing.enabled=true",
        "hyperlooms.requester-api.issuer-uri=https://issuer.example/realms/test",
        "hyperlooms.requester-api.jwk-set-uri=https://issuer.example/realms/test/certs",
        "hyperlooms.requester-api.audience=hyperlooms-api"
})
@Transactional
class MariaDbPreviewIntegrationTest {
    private final String owner = "oidc:" + "a".repeat(64);
    private final String other = "oidc:" + "b".repeat(64);

    @Autowired dev.hyperlooms.controlplane.provider.HostedPresenceController hosted;
    @Autowired JdbcTemplate jdbc;
    @Autowired ProviderEnrollmentService invites;
    @Autowired ProviderNodeReadService machines;
    @Autowired JobSubmissionService submissions;
    @Autowired JobReadService jobs;
    @Autowired InputStagingService staging;
    @Autowired JobInputQueueService queue;
    @Autowired JobCancellationService cancellation;
    @Autowired SchedulerClaimService scheduler;
    @Autowired MariaDbObjectStore objects;
    @Autowired org.springframework.transaction.support.TransactionTemplate transactions;

    @Test
    void privateInvitationsAndMachines() {
        var first = invites.issueOwnerInvite(owner);
        invites.issueOwnerInvite(owner);
        assertThat(invites.recentOwnerInvites(owner)).hasSize(2);
        assertThat(invites.recentOwnerInvites(other)).isEmpty();
        assertThat(invites.revokeOwnerInvite(other, first.inviteId())).isFalse();
        assertThat(invites.revokeOwnerInvite(owner, first.inviteId())).isTrue();
        var third = invites.issueOwnerInvite(owner);
        invites.redeemInvite(third.token());
        assertThat(machines.recentOwned(owner)).hasSize(1);
        assertThat(machines.recentOwned(other)).isEmpty();
        invites.issueOwnerInvite(owner);
        assertThatThrownBy(() -> invites.issueOwnerInvite(owner))
                .isInstanceOf(OwnerInviteLimitExceededException.class);
    }

    private UUID queuedJob() {
        UUID recipe = UUID.randomUUID();
        jdbc.update("""
                INSERT INTO workload_recipes
                (id, name, image_repository, image_digest, max_runtime_seconds, min_vram_bytes, state, approved_at)
                VALUES (?, ?, 'test/only', ?, 30, 100, 'APPROVED', CURRENT_TIMESTAMP)
                """, recipe, recipe.toString(), "sha256:" + "a".repeat(64));
        assertThat(jobs.approvedRecipes()).isNotEmpty();
        byte[] manifest = "{\"files\":[],\"schemaVersion\":1}".getBytes(StandardCharsets.UTF_8);
        var request = new JobRequestV1(recipe, InputManifestV1.parse(manifest).sha256());
        var command = new JobSubmissionCommand(owner, UUID.randomUUID().toString(), request);
        UUID id = submissions.submit(command).jobId();
        assertThat(submissions.submit(command).replayed()).isTrue();
        assertThat(jobs.recentOwned(owner)).hasSize(1);
        assertThat(jobs.findOwned(id, other)).isEmpty();
        staging.stageManifest(id, owner, manifest);
        staging.stageManifest(id, owner, manifest);
        assertThat(queue.queueVerifiedInput(id, owner).state()).isEqualTo(JobState.QUEUED);
        return id;
    }

    @Test
    void createReplayStageQueueCancel() {
        UUID id = queuedJob();
        assertThat(cancellation.cancelUnleased(id, owner)).isPresent();
        assertThat(jobs.findOwned(id, owner).orElseThrow().state()).isEqualTo(JobState.CANCELED);
    }

    @Test
    void claimOnlyAfterVerification() {
        UUID id = queuedJob();
        assertThat(scheduler.claimNext()).isEmpty();
        UUID node = UUID.randomUUID();
        jdbc.update("""
                INSERT INTO provider_nodes
                (id, owner_subject, enrollment_state, availability_state, protocol_version, last_seen_at)
                VALUES (?, ?, 'VERIFIED', 'AVAILABLE', 1, CURRENT_TIMESTAMP)
                """, node, owner);
        jdbc.update("""
                INSERT INTO provider_gpus
                (node_id, gpu_uuid, model, vram_bytes, driver_version, cuda_version, verification_state, verified_at)
                VALUES (?, 'test', 'test', 200, 'test', 'test', 'VERIFIED', CURRENT_TIMESTAMP)
                """, node);
        jdbc.update("""
                INSERT INTO provider_certificates (id, node_id, certificate_sha256, not_after, activated_at)
                VALUES (?, ?, ?, CURRENT_TIMESTAMP + INTERVAL 1 DAY, CURRENT_TIMESTAMP)
                """, UUID.randomUUID(), node, "1".repeat(64));
        var lease = scheduler.claimNext().orElseThrow();
        assertThat(lease.jobId()).isEqualTo(id);
        assertThat(lease.fencingToken()).isPositive();
        assertThat(scheduler.claimNext()).isEmpty();
    }

    @Test
    void cleanupOnlyStagedObjects() {
        UUID id = queuedJob();
        cancellation.cancelUnleased(id, owner);
        jdbc.update("UPDATE jobs SET updated_at = CURRENT_TIMESTAMP - INTERVAL 2 DAY WHERE id = ?", id);
        var cleaner = new StagingCleanupService(jdbc, transactions, objects, java.time.Duration.ofDays(1));
        assertThat(cleaner.cleanNext().orElseThrow().deleted()).isPositive();
        assertThat(objects.list("jobs/" + id + "/verified/", 2)).isNotEmpty();
    }

    private static String sign(java.security.KeyPair key, String message) throws Exception {
        var signer = java.security.Signature.getInstance("Ed25519");
        signer.initSign(key.getPrivate());
        signer.update(message.getBytes(StandardCharsets.US_ASCII));
        return java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(signer.sign());
    }

    @Test
    void hostedPresenceIsOwnerScopedAndCannotRunWork() throws Exception {
        var generator = java.security.KeyPairGenerator.getInstance("Ed25519");
        var key = generator.generateKeyPair();
        var wrongKey = generator.generateKeyPair();
        var encoder = java.util.Base64.getUrlEncoder().withoutPadding();
        String pub = encoder.encodeToString(key.getPublic().getEncoded());
        var invite = invites.issueHostedInvite(owner);
        String code = invite.token();
        var denied = dev.hyperlooms.controlplane.provider.EnrollmentDeniedException.class;
        assertThatThrownBy(() -> invites.redeemInvite(code.substring(4))).isInstanceOf(denied);
        assertThatThrownBy(() -> hosted.pair(code, pub, sign(wrongKey, "HL2/pair/" + code))).isInstanceOf(denied);
        String proof = sign(key, "HL2/pair/" + code);
        UUID id = hosted.pair(code, pub, proof).getBody().nodeId();
        assertThat(hosted.pair(code, pub, proof).getBody().nodeId()).isEqualTo(id);
        assertThatThrownBy(() -> hosted.pair(code, encoder.encodeToString(wrongKey.getPublic().getEncoded()),
                sign(wrongKey, "HL2/pair/" + code))).isInstanceOf(denied);
        assertThat(machines.recentOwned(owner).get(0).connectionState()).isEqualTo("OFFLINE");
        long time = System.currentTimeMillis();
        String beat = "HL2/heartbeat/" + id + "/" + time;
        assertThatThrownBy(() -> hosted.heartbeat(id, time, sign(wrongKey, beat))).isInstanceOf(denied);
        hosted.heartbeat(id, time, sign(key, beat));
        var view = machines.recentOwned(owner).get(0);
        assertThat(view.connectionState()).isEqualTo("ONLINE");
        assertThat(view.availabilityState()).isEqualTo("OFFLINE");
        assertThat(view.directMlRecipeId()).isNull();
        assertThat(machines.recentOwned(other)).isEmpty();
        assertThatThrownBy(() -> hosted.heartbeat(id, time, sign(key, beat))).isInstanceOf(denied);
        assertThatThrownBy(() -> hosted.pair(code, pub, proof)).isInstanceOf(denied);
        jdbc.update("UPDATE provider_nodes SET last_seen_at = CURRENT_TIMESTAMP - INTERVAL 100 SECOND WHERE id = ?", id);
        assertThat(machines.recentOwned(owner).get(0).connectionState()).isEqualTo("OFFLINE");
        jdbc.update("UPDATE provider_nodes SET enrollment_state = 'REVOKED' WHERE id = ?", id);
        assertThatThrownBy(() -> hosted.heartbeat(id, time + 1,
                sign(key, "HL2/heartbeat/" + id + "/" + (time + 1)))).isInstanceOf(denied);
        assertThat(jobs.approvedRecipes()).extracting("name").contains("windows-directml-linear-regression-v1-test");
    }
}
