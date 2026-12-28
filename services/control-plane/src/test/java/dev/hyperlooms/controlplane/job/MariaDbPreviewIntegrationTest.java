package dev.hyperlooms.controlplane.job;

import java.nio.charset.StandardCharsets;
import java.util.UUID;

import dev.hyperlooms.controlplane.provider.HostedRegistrationController;
import dev.hyperlooms.controlplane.provider.HostedReviewController;
import dev.hyperlooms.controlplane.provider.ProviderEnrollmentService;
import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import org.springframework.security.oauth2.jwt.Jwt;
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
@org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc
@SpringBootTest(properties = {
        "hyperlooms.requester-api.enabled=true",
        "hyperlooms.hosted-pairing.enabled=true",
        "hyperlooms.lease-expiry.enabled=true",
        "hyperlooms.requester-api.issuer-uri=https://issuer.example/realms/test",
        "hyperlooms.requester-api.jwk-set-uri=https://issuer.example/realms/test/certs",
        "hyperlooms.requester-api.audience=hyperlooms-api"
})
@Transactional
@org.junit.jupiter.api.TestMethodOrder(org.junit.jupiter.api.MethodOrderer.OrderAnnotation.class)
class MariaDbPreviewIntegrationTest {
    private final Jwt provider = identity("provider", false);
    private final Jwt operator = identity("reviewer", true);
    private final String owner = RequesterIdentity.fromVerifiedJwt(provider);
    @Autowired HostedRegistrationController registration;
    @Autowired HostedReviewController reviews;

    private static Jwt identity(String name, boolean operator) {
        return Jwt.withTokenValue("fixture").header("alg", "RS256").subject(name)
                .issuer("https://issuer.example/realms/test")
                .claim("realm_access", java.util.Map.of("roles",
                        java.util.List.of(operator ? "hyperlooms-operator" : "member"))).build();
    }

    private UUID register(Jwt account, String driver, boolean passed) throws Exception {
        var encoder = java.util.Base64.getUrlEncoder().withoutPadding();
        String pub = encoder.encodeToString(key.getPublic().getEncoded());
        String nonce = UUID.randomUUID().toString().replace("-", "").repeat(2);
        String challenge = VerifiedResultService.sha256((pub + "/" + nonce).getBytes(StandardCharsets.US_ASCII));
        registration.authorize(account, new HostedRegistrationController.Challenge(challenge));
        var report = new HostedRegistrationController.Report(1, System.currentTimeMillis(), passed, 256, GPU,
                intel ? JobPlacement.INTEL_MODEL : "AMD Radeon RX 6500M", intel ? 0 : 4L << 30,
                driver, "2.4/0.2", intel ? JobPlacement.INTEL_DIGEST : DIGEST);
        String body = encoder.encodeToString(new com.fasterxml.jackson.databind.ObjectMapper().writeValueAsBytes(report));
        String prefix = "HL3/register/" + challenge + "/";
        var bound = registration.register(pub, nonce, "check", body, sign(key, prefix + "check/" + body));
        assertThat(bound.owner()).isEqualTo(RequesterIdentity.fromVerifiedJwt(account));
        var signature = sign(key, prefix + bound.owner() + "/" + body);
        UUID id = registration.register(pub, nonce, bound.owner(), body, signature).nodeId();
        assertThat(registration.register(pub, nonce, bound.owner(), body, signature).nodeId()).isEqualTo(id);
        return id;
    }

    private void review(UUID node, Jwt account) {
        var item = reviews.list(operator).machines().stream().filter(r -> r.node().equals(node)).findFirst().orElseThrow();
        var allow = new HostedReviewController.Decision(node, item.revision(), "APPROVED", "");
        assertThatThrownBy(() -> reviews.decide(account, allow))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
        reviews.decide(operator, allow);
        assertThatThrownBy(() -> reviews.decide(operator, allow))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
    }

    @Test
    void registrationNeedsPassingEvidenceAndApprovalIsScopedToSnapshot() throws Exception {
        key = java.security.KeyPairGenerator.getInstance("Ed25519").generateKeyPair();
        assertThatThrownBy(() -> register(provider, "31.1", false))
                .isInstanceOf(dev.hyperlooms.controlplane.provider.EnrollmentDeniedException.class);
        assertThat(machines.recentOwned(owner)).isEmpty();
        UUID id = register(provider, "31.1", true);
        assertThat(reviews.list(provider).machines().get(0).decision()).isEqualTo("PENDING");
        assertThat(reviews.list(identity("stranger", false)).machines()).isEmpty();
        long now = System.currentTimeMillis();
        hosted.heartbeat(id, now, sign(key, "HL2/heartbeat/" + id + "/" + now));
        review(id, provider);
        assertThat(register(provider, "31.1", true)).isEqualTo(id);
        assertThat(reviews.list(provider).machines().get(0).decision()).isEqualTo("APPROVED");
        assertThat(machines.recentOwned(owner).get(0).directMlRecipeId()).isNull();
        assertThat(register(provider, "32.2", true)).isEqualTo(id);
        var item = reviews.list(provider).machines().get(0);
        assertThat(item.decision()).isEqualTo("PENDING");
        reviews.decide(provider, new HostedReviewController.Decision(id, item.revision(), "REVOKED", ""));
        assertThatThrownBy(() -> register(provider, "32.2", true))
                .isInstanceOf(dev.hyperlooms.controlplane.provider.EnrollmentDeniedException.class);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM hosted_review_history WHERE node_id = ?",
                Integer.class, id)).isEqualTo(4);
    }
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
    void hostedPresenceAloneIsOwnerScopedAndCannotRunWork() throws Exception {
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

    @Autowired org.springframework.test.web.servlet.MockMvc mvc;
    @Autowired HostedTrialController trials;
    @Autowired HostedTrialService trialService;
    @Autowired VerifiedResultService results;
    @Autowired LeaseExpiryService expiry;

    private static final UUID PC = UUID.fromString("47fc7339-9785-4486-8f57-00daa36aca19");
    private static final String GPU = "GPU-487885f5-822e-4503-9863-a14c9109a418";
    private static final String DIGEST = "sha256:d8f65e3e3fa22be74451f28805b1c1d3dca8ccfd157a96108849331f65f8a983";
    private boolean intel;
    private UUID trialNode = PC;
    private UUID grant = UUID.randomUUID();
    private long stamp = System.currentTimeMillis();
    private java.security.KeyPair key;
    private HostedTrialService.Reply lease;
    private byte[] file;

    private HostedTrialService.Reply send(String action, byte[] output) throws Exception {
        var packet = new HostedTrialController.Packet(action, grant, GPU,
                intel ? JobPlacement.INTEL_MODEL : "AMD Radeon RX 6500M", intel ? 0 : 4L << 30,
                intel ? JobPlacement.INTEL_DIGEST : DIGEST, lease == null ? null : lease.leaseId(), lease == null ? 0 : lease.token(),
                output, output == null ? null : VerifiedResultService.sha256(output), "31.1", "2.4/0.2", scope);
        byte[] body = new com.fasterxml.jackson.databind.ObjectMapper().writeValueAsBytes(packet);
        // Spring startup can outlast the signed request window on a cold machine.
        stamp = Math.max(stamp + 1, System.currentTimeMillis());
        String signature = sign(key, "HL2/trial/" + trialNode + "/" + stamp + "/" + VerifiedResultService.sha256(body));
        var response = mvc.perform(org.springframework.test.web.servlet.request.MockMvcRequestBuilders
                .post("/api/v1/presence/trial").contentType("application/json")
                .header("X-HL-Node", trialNode.toString()).header("X-HL-Time", stamp)
                .header("X-HL-Proof", signature).content(body)).andReturn().getResponse();
        if (response.getStatus() == 403) {
            throw new LeaseExecutionDeniedException();
        }
        assertThat(response.getStatus()).isEqualTo(200);
        return new com.fasterxml.jackson.databind.ObjectMapper().readValue(
                response.getContentAsByteArray(), HostedTrialService.Reply.class);
    }

    private String scope;
    @Autowired PreviewCircleController circle;

    private void admit(Jwt account) {
        circle.act(account, new PreviewCircleController.Command("JOIN", null, null, null));
        var member = circle.list(operator).reviews().stream().filter(m -> m.status().equals("PENDING"))
                .findFirst().orElseThrow();
        var decision = new PreviewCircleController.Command("APPROVE", member.revision(), null, null);
        assertThatThrownBy(() -> circle.act(account, decision))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
        circle.act(operator, decision);
        assertThatThrownBy(() -> circle.act(operator, decision))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
    }

    private UUID offer(Jwt account) throws Exception {
        key = java.security.KeyPairGenerator.getInstance("Ed25519").generateKeyPair();
        UUID node = register(account, "31.1", true);
        long now = System.currentTimeMillis();
        hosted.heartbeat(node, now, sign(key, "HL2/heartbeat/" + node + "/" + now));
        review(node, account);
        admit(account);
        scope = "preview";
        grant = UUID.randomUUID();
        trialNode = node;
        assertThat(send("open", null).status()).isEqualTo("waiting");
        return node;
    }

    @Test
    void circleStopWithdrawsOnlyItsOwnOfferBeforeAndAfterMatching() throws Exception {
        var requester = identity("requester", false);
        admit(requester);
        offer(provider);
        scope = null;
        assertThatThrownBy(() -> send("stop", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        scope = "preview";
        assertThat(circle.list(requester).offers()).hasSize(1);
        assertThat(send("stop", null).status()).isEqualTo("stopped");
        assertThat(circle.list(requester).offers()).isEmpty();
        UUID old = grant;
        grant = UUID.randomUUID();
        assertThat(send("open", null).status()).isEqualTo("waiting");
        UUID active = grant;
        grant = old;
        assertThatThrownBy(() -> send("stop", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        grant = active;
        var receipt = circle.act(requester, new PreviewCircleController.Command("RUN", null, null, UUID.randomUUID()));
        assertThat(receipt.status()).isEqualTo("MATCHED");
        assertThat(send("stop", null).status()).isEqualTo("stopped");
        assertThat(jobs.findOwned(receipt.jobId(), RequesterIdentity.fromVerifiedJwt(requester))
                .orElseThrow().state()).isEqualTo(JobState.CANCELED);
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
    }

    @Test
    void signedCircleSampleIsSingleUseAndOnlyRequesterCanRetrieveIt() throws Exception {
        intel = true;
        var requester = identity("requester", false);
        var outsider = identity("outsider", false);
        String subject = RequesterIdentity.fromVerifiedJwt(requester);
        admit(requester);
        offer(provider);
        assertThat(machines.recentOwned(owner).get(0).directMlRecipeId()).isNull();
        assertThat(circle.list(outsider).offers()).isEmpty();
        assertThat(circle.list(provider).offers()).isEmpty();
        assertThat(circle.pool(outsider).offers()).isEmpty();
        assertThat(circle.pool(provider).offers()).isEmpty();
        assertThat(circle.pool(operator).offers()).isEmpty();
        var share = new PreviewCircleController.Command("SHARE_ACTIVITY", null, null, null);
        var hide = new PreviewCircleController.Command("HIDE_ACTIVITY", null, null, null);
        assertThatThrownBy(() -> circle.act(outsider, share))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
        assertThat(circle.pool(requester).sharingActivity()).isFalse();
        circle.act(provider, share);
        circle.act(requester, share);
        assertThat(circle.pool(requester).sharingActivity()).isTrue();
        assertThat(circle.pool(requester).offers()).singleElement().satisfies(entry -> {
            assertThat(entry.state()).isEqualTo("AVAILABLE");
            assertThat(entry.model()).isEqualTo(JobPlacement.INTEL_MODEL);
            assertThat(entry.backend()).isEqualTo("windows_directml");
            assertThat(entry.freshMs()).isBetween(1L, 30_000L);
            assertThat(entry.remainingMs()).isBetween(entry.freshMs(), 900_000L);
        });
        var command = new PreviewCircleController.Command("RUN", null, null, UUID.randomUUID());
        assertThatThrownBy(() -> circle.act(outsider, command))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
        assertThat(circle.list(requester).offers()).hasSize(1);
        var receipt = circle.act(requester, command);
        assertThat(receipt.status()).isEqualTo("MATCHED");
        assertThat(circle.act(requester, command)).isEqualTo(receipt);
        assertThat(circle.pool(requester).offers()).extracting(PreviewCircleController.PoolEntry::state)
                .containsExactly("RESERVED");
        assertThat(circle.act(requester, new PreviewCircleController.Command("RUN", null, null, UUID.randomUUID()))
                .status()).isEqualTo("NO_AVAILABLE");
        assertThat(scheduler.claimNext()).isEmpty();
        scope = null;
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        scope = "preview";
        lease = send("poll", null);
        assertThat(lease.input()).isEqualTo(IntelTrial.FIXED_INPUT.getBytes(StandardCharsets.UTF_8));
        send("running", null);
        assertThat(circle.pool(requester).offers()).extracting(PreviewCircleController.PoolEntry::state)
                .containsExactly("BUSY");
        byte[] output = """
                {"schemaVersion":1,"device":"directml","epochs":20,"weights":[1.758315],"bias":0.558448,"meanSquaredError":0.075109}
                """.getBytes(StandardCharsets.UTF_8);
        assertThat(send("finish", output).status()).isEqualTo("stored");
        assertThat(send("retry-finish", output).sha256()).isEqualTo(VerifiedResultService.sha256(output));
        assertThat(circle.pool(requester).offers()).isEmpty();
        assertThat(circle.pool(requester).activity()).isEmpty();
        jdbc.update("UPDATE jobs SET updated_at = NOW(6) - INTERVAL 2 MINUTE WHERE id = ?", receipt.jobId());
        assertThat(circle.pool(requester).activity()).singleElement().satisfies(event ->
                assertThat(event.completed()).isEqualTo(1));
        assertThat(circle.pool(outsider).activity()).isEmpty();
        circle.act(provider, hide);
        assertThat(circle.pool(requester).activity()).isEmpty();
        assertThat(machines.recentOwned(owner).get(0).history().succeeded()).isEqualTo(1);
        assertThat(machines.recentOwned(subject)).isEmpty();
        assertThat(results.readOwned(receipt.jobId(), subject)).isEqualTo(output);
        assertThat(jobs.findOwned(receipt.jobId(), owner)).isEmpty();
        assertThatThrownBy(() -> results.readOwned(receipt.jobId(), owner))
                .isInstanceOf(VerifiedResultService.ResultUnavailableException.class);
    }

    @Test
    void pinNeverFallsBackAndLeavingBurnsTheReservation() throws Exception {
        var requester = identity("requester", false);
        admit(requester);
        offer(provider);
        var first = circle.list(requester).offers().get(0);
        offer(identity("second", false));
        var offers = circle.list(requester).offers();
        assertThat(offers).hasSize(2);
        var pin = offers.stream().filter(o -> !o.id().equals(first.id())).findFirst().orElseThrow().id();
        var receipt = circle.act(requester, new PreviewCircleController.Command("RUN", null, pin, UUID.randomUUID()));
        assertThat(receipt.status()).isEqualTo("MATCHED");
        assertThat(circle.act(requester, new PreviewCircleController.Command("RUN", null, pin, UUID.randomUUID()))
                .status()).isEqualTo("OFFER_EXPIRED");
        assertThat(circle.list(requester).offers()).containsExactly(first);
        circle.act(requester, new PreviewCircleController.Command("LEAVE", null, null, null));
        trialService.expireWaiting();
        assertThat(jobs.findOwned(receipt.jobId(), RequesterIdentity.fromVerifiedJwt(requester)).orElseThrow()
                .state()).isEqualTo(JobState.CANCELED);
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
    }

    // Real independent transactions require a disposable database, unlike the rollback-only cases.
    @Test
    @org.junit.jupiter.api.Order(Integer.MAX_VALUE)
    @org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable(named = "HYPERLOOMS_DISPOSABLE_CIRCLE_RACE", matches = "true")
    @Transactional(propagation = org.springframework.transaction.annotation.Propagation.NOT_SUPPORTED)
    void twoRequestersRaceForOneOffer() throws Exception {
        var first = identity("race-a-" + UUID.randomUUID(), false);
        var second = identity("race-b-" + UUID.randomUUID(), false);
        admit(first);
        admit(second);
        offer(identity("race-provider-" + UUID.randomUUID(), false));
        UUID pin = circle.list(first).offers().get(0).id();
        var start = new java.util.concurrent.CyclicBarrier(2);
        var workers = java.util.concurrent.Executors.newFixedThreadPool(2);
        try {
            var requests = java.util.List.of(first, second).stream().map(account -> workers.submit(() -> {
                start.await(10, java.util.concurrent.TimeUnit.SECONDS);
                return circle.act(account, new PreviewCircleController.Command("RUN", null, pin, UUID.randomUUID()));
            })).toList();
            assertThat(java.util.List.of(requests.get(0).get(30, java.util.concurrent.TimeUnit.SECONDS).status(),
                    requests.get(1).get(30, java.util.concurrent.TimeUnit.SECONDS).status()))
                    .containsExactlyInAnyOrder("MATCHED", "OFFER_EXPIRED");
            assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM preview_allocations WHERE offer_id = ?",
                    Integer.class, pin)).isEqualTo(1);
        } finally {
            workers.shutdownNow();
        }
    }

    private UUID submitTrial() throws Exception {
        key = java.security.KeyPairGenerator.getInstance("Ed25519").generateKeyPair();
        var invite = invites.issueHostedInvite(owner);
        jdbc.update("UPDATE provider_enrollment_invites SET id = ? WHERE id = ?", PC, invite.inviteId());
        String pub = java.util.Base64.getUrlEncoder().withoutPadding().encodeToString(key.getPublic().getEncoded());
        assertThat(hosted.pair(invite.token(), pub, sign(key, "HL2/pair/" + invite.token()))
                .getBody().nodeId()).isEqualTo(PC);
        assertThatThrownBy(() -> trials.exchange(PC, stamp, sign(key, "HL2/heartbeat/" + PC + "/" + stamp),
                "{}".getBytes(StandardCharsets.UTF_8)))
                .isInstanceOf(dev.hyperlooms.controlplane.provider.EnrollmentDeniedException.class);
        if (intel) {
            assertThatThrownBy(() -> trialService.exchange(PC, new HostedTrialController.Packet(
                    "open", grant, GPU, JobPlacement.INTEL_MODEL, 1L << 30, DIGEST, null, 0, null, null, "31.1", "2.4/0.2", scope)))
                    .isInstanceOf(LeaseExecutionDeniedException.class);
            assertThatThrownBy(() -> trialService.exchange(PC, new HostedTrialController.Packet(
                    "open", grant, GPU, JobPlacement.INTEL_MODEL, 0, DIGEST, null, 0, null, null, "31.1", "2.4/0.2", scope)))
                    .isInstanceOf(LeaseExecutionDeniedException.class);
        }
        assertThat(register(provider, "31.1", true)).isEqualTo(PC);
        assertThatThrownBy(() -> send("open", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        review(PC, provider);
        assertThat(send("open", null).status()).isEqualTo("waiting");
        assertThat(send("poll", null).status()).isEqualTo("waiting");
        UUID recipe = machines.recentOwned(owner).get(0).directMlRecipeId();
        assertThat(recipe).isNotNull();
        if (intel) {
            assertThat(jdbc.queryForObject("SELECT image_digest FROM workload_recipes WHERE id = ?",
                    String.class, recipe)).isEqualTo(JobPlacement.INTEL_DIGEST);
        }
        file = intel ? """
                {"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[2,4,6,8],"epochs":20,"learningRate":0.01}
                """.getBytes(StandardCharsets.UTF_8) : """
                {"schemaVersion":1,"features":[[1],[2]],"targets":[2,4],"epochs":5,"learningRate":0.01}
                """.getBytes(StandardCharsets.UTF_8);
        byte[] manifest = ("{\"files\":[{\"path\":\"request.json\",\"sha256\":\"" + VerifiedResultService.sha256(file)
                + "\",\"sizeBytes\":" + file.length + "}],\"schemaVersion\":1}").getBytes(StandardCharsets.UTF_8);
        var request = new JobRequestV1(recipe, InputManifestV1.parse(manifest).sha256(), PC);
        assertThatThrownBy(() -> submissions.submit(new JobSubmissionCommand(other, "other", request)))
                .isInstanceOf(RecipeUnavailableException.class);
        UUID job = submissions.submit(new JobSubmissionCommand(owner, "first", request)).jobId();
        assertThatThrownBy(() -> submissions.submit(new JobSubmissionCommand(owner, "second", request)))
                .isInstanceOf(RecipeUnavailableException.class);
        staging.stageManifest(job, owner, manifest);
        staging.stageFile(job, owner, "request.json", file);
        queue.queueVerifiedInput(job, owner);
        assertThat(scheduler.claimNext()).isEmpty();
        return job;
    }

    private UUID prepare() throws Exception {
        UUID job = submitTrial();
        lease = send("poll", null);
        assertThat(lease.input()).isEqualTo(file);
        assertThat(lease.token()).isPositive();
        assertThat(lease.status()).isEqualTo("start");
        assertThat(send("running", null).status()).isEqualTo("ok");
        assertThat(send("renew", null).status()).isEqualTo("ok");
        return job;
    }

    @Test
    void sharedIntelTrialChecksSampleAndResultBeforeOwnerDownload() throws Exception {
        intel = true;
        UUID job = prepare();
        byte[] output = """
                {"schemaVersion":1,"device":"directml","epochs":20,"weights":[1.758315],"bias":0.558448,"meanSquaredError":0.075109}
                """.getBytes(StandardCharsets.UTF_8);
        byte[] wrong = new String(output, StandardCharsets.UTF_8).replace("1.758315", "0.0")
                .getBytes(StandardCharsets.UTF_8);
        assertThatThrownBy(() -> send("finish", wrong)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThatThrownBy(() -> IntelTrial.checkInput(wrong)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThat(send("finish", output).sha256()).isEqualTo(VerifiedResultService.sha256(output));
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.SUCCEEDED);
        assertThat(results.readOwned(job, owner)).isEqualTo(output);
        assertThatThrownBy(() -> results.readOwned(job, other))
                .isInstanceOf(VerifiedResultService.ResultUnavailableException.class);
        assertThat(machines.recentOwned(owner).get(0).directMlRecipeId()).isNull();
    }

    private static final byte[] VALID_OUTPUT = """
                {"schemaVersion":1,"device":"directml","epochs":5,"weights":[1.99],"bias":0.01,"meanSquaredError":0.002}
                """.getBytes(StandardCharsets.UTF_8);

    @Test
    void lostFirstUploadStillRequiresALiveLease() throws Exception {
        UUID job = prepare();
        assertThat(send("retry-finish", VALID_OUTPUT).status()).isEqualTo("stored");
        assertThat(results.readOwned(job, owner)).isEqualTo(VALID_OUTPUT);
    }

    @Test
    void disconnectedBusyProviderCannotUploadAfterExpiry() throws Exception {
        UUID job = prepare();
        jdbc.update("UPDATE gpu_leases SET expires_at = issued_at + INTERVAL 1 MICROSECOND WHERE id = ?", lease.leaseId());
        assertThatThrownBy(() -> send("retry-finish", VALID_OUTPUT)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThat(expiry.expireNext()).isPresent();
        assertThat(expiry.expireNext()).isEmpty();
        assertThatThrownBy(() -> send("finish", VALID_OUTPUT)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThatThrownBy(() -> send("retry-finish", VALID_OUTPUT)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.RETRY_WAIT);
        var machine = machines.recentOwned(owner).get(0);
        assertThat(machine.directMlRecipeId()).isNull();
        assertThat(machine.history().interrupted()).isEqualTo(1);
        assertThat(machine.history().lastSuccess()).isNull();
    }

    // These two opt-in phases share only the simulated provider's request
    // identity. Spring tears down the API and its connection pool in between.
    private record RestartRequest(UUID job, UUID grant, HostedTrialService.Reply lease,
            java.security.KeyPair key, long stamp) { }
    private static RestartRequest pendingReceipt;

    @Test
    @org.junit.jupiter.api.Order(Integer.MAX_VALUE - 2)
    @org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable(named = "HYPERLOOMS_DISPOSABLE_CIRCLE_RESTART", matches = "true")
    @Transactional(propagation = org.springframework.transaction.annotation.Propagation.NOT_SUPPORTED)
    @org.springframework.test.annotation.DirtiesContext
    void commitBeforeRestart() throws Exception {
        UUID job = prepare();
        assertThat(send("finish", VALID_OUTPUT).status()).isEqualTo("stored");
        pendingReceipt = new RestartRequest(job, grant, lease, key, stamp);
    }

    @Test
    @org.junit.jupiter.api.Order(Integer.MAX_VALUE - 1)
    @org.junit.jupiter.api.condition.EnabledIfEnvironmentVariable(named = "HYPERLOOMS_DISPOSABLE_CIRCLE_RESTART", matches = "true")
    void recoverReceiptAfterRestart() throws Exception {
        RestartRequest pending = pendingReceipt;
        pendingReceipt = null;
        assertThat(pending).as("run the full disposable restart suite").isNotNull();
        grant = pending.grant();
        lease = pending.lease();
        key = pending.key();
        stamp = pending.stamp();
        assertThat(send("retry-finish", VALID_OUTPUT).status()).isEqualTo("stored");
        assertThat(results.readOwned(pending.job(), owner)).isEqualTo(VALID_OUTPUT);
        assertThat(jdbc.queryForObject("SELECT COUNT(*) FROM outbox_events WHERE aggregate_id = ? AND event_type = 'JOB_SUCCEEDED'",
                Integer.class, pending.job())).isEqualTo(1);
    }

    @Test
    void signedTrialStoresOneOwnerReadableResult() throws Exception {
        UUID job = prepare();
        byte[] output = VALID_OUTPUT;
        assertThat(send("finish", output).sha256()).isEqualTo(VerifiedResultService.sha256(output));
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.SUCCEEDED);
        assertThat(results.readOwned(job, owner)).isEqualTo(output);
        assertThatThrownBy(() -> results.readOwned(job, other))
                .isInstanceOf(VerifiedResultService.ResultUnavailableException.class);
        assertThat(machines.recentOwned(owner).get(0).directMlRecipeId()).isNull();
        assertThatThrownBy(() -> send("finish", output)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThat(send("retry-finish", output).sha256()).isEqualTo(VerifiedResultService.sha256(output));
        byte[] altered = output.clone();
        altered[0] ^= 1;
        assertThatThrownBy(() -> send("retry-finish", altered)).isInstanceOf(LeaseExecutionDeniedException.class);
        lease = new HostedTrialService.Reply("start", lease.leaseId(), lease.token() + 1, null, null);
        assertThatThrownBy(() -> send("retry-finish", output)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThat(results.readOwned(job, owner)).isEqualTo(output);
    }

    @Test
    void malformedResultCannotCompleteTheJob() throws Exception {
        UUID job = prepare();
        byte[] invalid = """
                {"schemaVersion":1,"device":"directml","epochs":5,"weights":[1.99],"bias":0.01,"meanSquaredError":0.002} {}
                """.getBytes(StandardCharsets.UTF_8);
        assertThatThrownBy(() -> send("finish", invalid)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.RUNNING);
        assertThatThrownBy(() -> results.readOwned(job, owner))
                .isInstanceOf(VerifiedResultService.ResultUnavailableException.class);
    }

    @Test
    void providerStopFencesRunningLeaseAndLateResults() throws Exception {
        UUID job = prepare();
        assertThat(send("stop", null).status()).isEqualTo("stopped");
        assertThatThrownBy(() -> send("renew", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThatThrownBy(() -> send("finish", file)).isInstanceOf(LeaseExecutionDeniedException.class);
        assertThatThrownBy(() -> send("retry-finish", VALID_OUTPUT)).isInstanceOf(LeaseExecutionDeniedException.class);
        expiry.expireNext();
        assertThat(machines.recentOwned(owner).get(0).history().canceled()).isEqualTo(1);
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.CANCELED);
    }

    @Test
    void onlyCurrentGrantCanWithdrawQueuedWork() throws Exception {
        UUID job = submitTrial();
        UUID current = grant;
        grant = UUID.randomUUID();
        assertThatThrownBy(() -> send("stop", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        grant = current;
        assertThat(send("stop", null).status()).isEqualTo("stopped");
        assertThat(send("stop", null).status()).isEqualTo("stopped");
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.CANCELED);
        assertThat(machines.recentOwned(owner).get(0).availabilityState()).isEqualTo("OFFLINE");
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
    }

    @Test
    void signedTrialStopsOnCancellation() throws Exception {
        UUID job = prepare();
        cancellation.cancelUnleased(job, owner);
        assertThatThrownBy(() -> send("renew", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        expiry.expireNext();
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.CANCELED);
    }

    @Test
    void missingPollCancelsQueuedWorkBeforeAnotherGrant() throws Exception {
        UUID job = submitTrial();
        jdbc.update("UPDATE hosted_trials SET poll_until = CURRENT_TIMESTAMP - INTERVAL 1 MINUTE WHERE node_id = ?", PC);
        trialService.expireWaiting();
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.CANCELED);
        assertThat(machines.recentOwned(owner).get(0).availabilityState()).isEqualTo("OFFLINE");
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
    }

    @Test
    void wrongFenceOrRevokedAdapterCannotRenew() throws Exception {
        UUID job = prepare();
        var valid = lease;
        lease = new HostedTrialService.Reply("start", valid.leaseId(), valid.token() + 1, null, null);
        assertThatThrownBy(() -> send("renew", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        lease = valid;
        jdbc.update("UPDATE provider_gpus SET verification_state = 'REJECTED', verified_at = NULL WHERE node_id = ?", PC);
        assertThatThrownBy(() -> send("renew", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        jdbc.update("UPDATE gpu_leases SET expires_at = issued_at + INTERVAL 1 MICROSECOND WHERE id = ?", lease.leaseId());
        expiry.expireNext();
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.RETRY_WAIT);
    }

    @Test
    void twoAccountsCanRegisterAndReceiveIndependentApprovals() throws Exception {
        var second = identity("second", false);
        for (var account : java.util.List.of(provider, second)) {
            key = java.security.KeyPairGenerator.getInstance("Ed25519").generateKeyPair();
            UUID node = register(account, "31.1", true);
            long now = System.currentTimeMillis();
            hosted.heartbeat(node, now, sign(key, "HL2/heartbeat/" + node + "/" + now));
            review(node, account);
            assertThat(reviews.list(account).machines()).hasSize(1);
            assertThat(reviews.list(account).machines().get(0).decision()).isEqualTo("APPROVED");
            intel = true;
        }
        assertThat(reviews.list(operator).machines()).hasSize(2);
        assertThatThrownBy(() -> register(provider, "31.1", true))
                .isInstanceOf(dev.hyperlooms.controlplane.provider.EnrollmentDeniedException.class);
        var foreign = reviews.list(second).machines().get(0);
        assertThatThrownBy(() -> reviews.decide(provider, new HostedReviewController.Decision(
                foreign.node(), foreign.revision(), "REVOKED", "")))
                .isInstanceOf(org.springframework.web.server.ResponseStatusException.class);
    }

    @Test
    void suspensionBurnsConsentEvenAfterReapproval() throws Exception {
        UUID job = submitTrial();
        var item = reviews.list(operator).machines().get(0);
        reviews.decide(operator, new HostedReviewController.Decision(PC, item.revision(), "SUSPENDED", "Check driver"));
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        review(PC, provider);
        assertThatThrownBy(() -> send("poll", null)).isInstanceOf(LeaseExecutionDeniedException.class);
        trialService.expireWaiting();
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.CANCELED);
    }

    @Test
    void signedTrialFailureReleasesGpu() throws Exception {
        UUID job = prepare();
        send("fail", null);
        assertThat(jobs.findOwned(job, owner).orElseThrow().state()).isEqualTo(JobState.FAILED);
        assertThat(machines.recentOwned(owner).get(0).availabilityState()).isEqualTo("OFFLINE");
    }
}
