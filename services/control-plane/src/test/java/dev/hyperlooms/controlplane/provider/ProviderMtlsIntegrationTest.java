package dev.hyperlooms.controlplane.provider;

import static org.junit.jupiter.api.Assertions.assertEquals;
import static org.junit.jupiter.api.Assertions.assertInstanceOf;
import static org.junit.jupiter.api.Assertions.assertThrows;
import static org.junit.jupiter.api.Assertions.assertTrue;
import static org.mockito.Mockito.mock;
import static org.mockito.Mockito.when;
import static org.springframework.security.test.web.servlet.request.SecurityMockMvcRequestPostProcessors.jwt;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.content;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.io.ByteArrayInputStream;
import java.io.IOException;
import java.io.InputStream;
import java.net.Inet4Address;
import java.net.InetAddress;
import java.net.URI;
import java.net.ServerSocket;
import java.net.http.HttpClient;
import java.net.http.HttpRequest;
import java.net.http.HttpResponse;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.security.MessageDigest;
import java.security.cert.X509Certificate;
import java.time.Duration;
import java.util.ArrayList;
import java.util.HashMap;
import java.util.HexFormat;
import java.util.List;
import java.util.Map;
import java.util.UUID;
import java.util.concurrent.BlockingQueue;
import java.util.concurrent.LinkedBlockingQueue;
import java.util.concurrent.TimeUnit;

import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Assumptions;
import org.junit.jupiter.api.BeforeEach;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.junit.jupiter.api.io.TempDir;
import org.springframework.beans.factory.ObjectProvider;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.test.web.servlet.MockMvc;

import com.google.protobuf.ByteString;

import dev.hyperlooms.controlplane.job.InputObjectMissingException;
import dev.hyperlooms.controlplane.job.InputObjectStore;
import dev.hyperlooms.controlplane.job.LeaseAssignment;
import dev.hyperlooms.controlplane.job.LeaseExecutionPlanService;
import dev.hyperlooms.controlplane.job.LeaseRuntimeService;
import dev.hyperlooms.controlplane.job.ScopedInputReadService;
import dev.hyperlooms.controlplane.job.SchedulerClaimService;
import dev.hyperlooms.controlplane.job.VerifiedResultService;
import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import dev.hyperlooms.protocol.agent.v1.AdvanceRequest;
import dev.hyperlooms.protocol.agent.v1.AgentArtifactServiceGrpc;
import dev.hyperlooms.protocol.agent.v1.AgentCommandStaged;
import dev.hyperlooms.protocol.agent.v1.AgentExecutionServiceGrpc;
import dev.hyperlooms.protocol.agent.v1.AgentHeartbeat;
import dev.hyperlooms.protocol.agent.v1.AgentHello;
import dev.hyperlooms.protocol.agent.v1.AgentLeaseReceipt;
import dev.hyperlooms.protocol.agent.v1.AgentSessionServiceGrpc;
import dev.hyperlooms.protocol.agent.v1.ConnectRequest;
import dev.hyperlooms.protocol.agent.v1.ConnectResponse;
import dev.hyperlooms.protocol.agent.v1.ExecutionAdvanceAction;
import dev.hyperlooms.protocol.agent.v1.GpuCapability;
import dev.hyperlooms.protocol.agent.v1.ReadInputRequest;
import dev.hyperlooms.protocol.agent.v1.UploadResultRequest;
import dev.hyperlooms.protocol.agent.v1.UploadResultResponse;
import io.grpc.Grpc;
import io.grpc.ManagedChannel;
import io.grpc.Server;
import io.grpc.ServerCredentials;
import io.grpc.ServerInterceptors;
import io.grpc.Status;
import io.grpc.TlsChannelCredentials;
import io.grpc.TlsServerCredentials;
import io.grpc.stub.StreamObserver;
import software.amazon.awssdk.services.s3.S3Client;
import software.amazon.awssdk.services.s3.model.DeleteObjectRequest;

/** Real TLS + PostgreSQL boundary; GPU discovery is deliberately not simulated here. */
@Tag("integration")
@SpringBootTest(properties = {
        "hyperlooms.agent.command-staging-enabled=true",
        "hyperlooms.requester-api.enabled=true",
        "hyperlooms.requester-api.issuer-uri=https://issuer.example.invalid",
        "hyperlooms.requester-api.jwk-set-uri=https://issuer.example.invalid/jwks",
        "hyperlooms.requester-api.audience=hyperlooms-api",
        "hyperlooms.requester-api.storage.bucket=hyperlooms-artifacts",
        "hyperlooms.requester-api.storage.endpoint=http://localhost:9000",
        "hyperlooms.requester-api.storage.path-style=true",
        "hyperlooms.requester-api.storage.allow-insecure-local-endpoint=true",
        "hyperlooms.requester-api.storage.access-key=hyperlooms-local",
        "hyperlooms.requester-api.storage.secret-key=local-development-only-change-me"
})
@AutoConfigureMockMvc
class ProviderMtlsIntegrationTest {

    @TempDir
    Path temporary;

    @Autowired
    private ProviderEnrollmentService enrollment;

    @Autowired
    private ProviderIdentityService identities;

    @Autowired
    private AgentSessionGrpcService sessions;

    @Autowired
    private JdbcTemplate jdbc;

    @Autowired
    private org.springframework.transaction.support.TransactionTemplate transactions;

    @Autowired
    private ProviderNodeReadService reads;

    @Autowired
    private MockMvc mvc;

    @Autowired
    private SchedulerClaimService claims;

    @Autowired
    private LeaseExecutionPlanService executionPlans;

    @Autowired
    private LeaseRuntimeService runtime;

    @Autowired
    private VerifiedResultService results;

    @Autowired
    private ScopedInputReadService scopedInputs;

    @Autowired
    private InputObjectStore store;

    @Autowired
    private S3Client s3;

    private final List<UUID> inviteIds = new ArrayList<>();
    private final List<UUID> jobIds = new ArrayList<>();
    private final List<UUID> recipeIds = new ArrayList<>();

    @Test
    void oneCodePairingConnectsInstalledWindowsAgent() throws Exception {
        String agent = System.getenv("HYPERLOOMS_TEST_PROVIDER_AGENT");
        String helper = System.getenv("HYPERLOOMS_TEST_LAN_PKI");
        Assumptions.assumeTrue(System.getProperty("os.name").startsWith("Windows")
                && agent != null && helper != null, "Windows preview binaries required");
        Jwt jwtOwner = Jwt.withTokenValue("test").header("alg", "none")
                .issuer("https://issuer.example.invalid").subject("pair-" + UUID.randomUUID())
                .claim("aud", List.of("hyperlooms-api")).build();
        String owner = RequesterIdentity.fromVerifiedJwt(jwtOwner);
        Path bundle = temporary.resolve("issuer");
        Process bootstrap = new ProcessBuilder(helper, "bootstrap", "-dir", bundle.toString(),
                "-server-ip", "127.0.0.1").redirectErrorStream(true).start();
        if (!bootstrap.waitFor(20, TimeUnit.SECONDS)) {
            bootstrap.destroyForcibly();
            throw new AssertionError("issuer timed out");
        }
        assertEquals(0, bootstrap.exitValue(),
                new String(bootstrap.getInputStream().readAllBytes(), StandardCharsets.UTF_8));
        var serverCert = new SignedCertificate(bundle.resolve("server.pem"), bundle.resolve("server.key"));
        var loopback = InetAddress.getByName("127.0.0.1");
        try (TestServer server = new TestServer(serverCert, bundle.resolve("ca.pem"), sessions);
                var pairing = new LanPairingServer(jdbc, transactions, enrollment, identities,
                        Path.of(helper), bundle, loopback, server.port())) {
            var revoked = pairing.issue(owner);
            inviteIds.add(revoked.inviteId());
            assertTrue(enrollment.revokeOwnerInvite(owner, revoked.inviteId()));
            var invite = pairing.issue(owner);
            inviteIds.add(invite.inviteId());
            assertTrue(invite.token().matches("HL1-[A-Za-z0-9_-]{70}"));
            int port;
            try (ServerSocket reservation = new ServerSocket(0, 1, loopback)) {
                port = reservation.getLocalPort();
            }
            Path log = temporary.resolve("pair-agent.log");
            var builder = new ProcessBuilder(agent).redirectErrorStream(true).redirectOutput(log.toFile());
            var env = builder.environment();
            env.keySet().removeIf(key -> key.startsWith("HYPERLOOMS_"));
            env.put("LOCALAPPDATA", Files.createDirectory(temporary.resolve("profile")).toString());
            env.put("HYPERLOOMS_AGENT_HEALTH_ADDRESS", "127.0.0.1:" + port);
            Process process = builder.start();
            try {
                var client = HttpClient.newHttpClient();
                String origin = "http://127.0.0.1:" + port;
                for (int attempt = 0; attempt < 60; attempt++) {
                    assertTrue(process.isAlive(), () -> "Agent stopped before pairing");
                    try {
                        var statusRequest = HttpRequest.newBuilder(URI.create(origin + "/api/status"))
                                .timeout(Duration.ofSeconds(2)).GET().build();
                        if (client.send(statusRequest, HttpResponse.BodyHandlers.discarding()).statusCode() == 200) {
                            break;
                        }
                    } catch (IOException starting) {
                        // Local listener may still be starting.
                    }
                    Thread.sleep(250);
                }
                assertEquals(400, submitCode(client, origin, revoked.token()).statusCode());
                String code = invite.token();
                String wrongPin = code.substring(0, 14) + (code.charAt(14) == 'A' ? 'B' : 'A') + code.substring(15);
                assertEquals(400, submitCode(client, origin, wrongPin).statusCode());
                assertTrue(reads.recentOwned(owner).isEmpty());
                var response = submitCode(client, origin, code);
                assertEquals(202, response.statusCode(), response.body());
                for (int attempt = 0; attempt < 80; attempt++) {
                    if (reads.recentOwned(owner).stream().anyMatch(n -> "ONLINE".equals(n.connectionState()))) {
                        break;
                    }
                    Thread.sleep(250);
                }
                mvc.perform(get("/api/v1/providers").with(jwt().jwt(jwtOwner).authorities(
                                new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isOk())
                        .andExpect(jsonPath("$[0].nodeId").value(invite.inviteId().toString()))
                        .andExpect(jsonPath("$[0].connectionState").value("ONLINE"))
                        .andExpect(jsonPath("$[0].enrollmentState").value("VERIFIED"))
                        .andExpect(jsonPath("$[0].availabilityState").value("OFFLINE"));
                assertEquals(409, submitCode(client, origin, code).statusCode());
                assertTrue(!Files.readString(log).contains(code));
                requestLocalAgentStop(port);
                assertTrue(process.waitFor(10, TimeUnit.SECONDS));
                assertEquals(0, process.exitValue());
                // Simulate an expired heartbeat without making CI sleep for 90 seconds.
                jdbc.update("UPDATE provider_nodes SET last_seen_at = clock_timestamp() - INTERVAL '91 seconds' WHERE id = ?",
                        invite.inviteId());
                assertEquals("OFFLINE", reads.recentOwned(owner).get(0).connectionState());
                process = builder.start();
                for (int attempt = 0; attempt < 80; attempt++) {
                    if ("ONLINE".equals(reads.recentOwned(owner).get(0).connectionState())) {
                        break;
                    }
                    Thread.sleep(250);
                }
                var reconnected = reads.recentOwned(owner);
                assertEquals(1, reconnected.size());
                assertEquals(invite.inviteId(), reconnected.get(0).nodeId());
                assertEquals("ONLINE", reconnected.get(0).connectionState());
                assertEquals("OFFLINE", reconnected.get(0).availabilityState());
            } finally {
                try {
                    if (process.isAlive()) {
                        requestLocalAgentStop(port);
                    }
                } finally {
                    if (!process.waitFor(10, TimeUnit.SECONDS)) {
                        process.destroyForcibly().waitFor(5, TimeUnit.SECONDS);
                    }
                }
            }
        }
    }

    private static HttpResponse<String> submitCode(HttpClient client, String origin, String code)
            throws IOException, InterruptedException {
        var request = HttpRequest.newBuilder(URI.create(origin + "/api/setup/pair"))
                .timeout(Duration.ofSeconds(35)).header("Origin", origin)
                .header("X-Hyperlooms-Action", "pair").header("Content-Type", "application/json")
                .POST(HttpRequest.BodyPublishers.ofString("{\"code\":\"" + code + "\"}")).build();
        return client.send(request, HttpResponse.BodyHandlers.ofString());
    }

    @Test
    void realGoAgentAuthenticatesAndAppearsOnlineWithoutGpuOrJobs() throws Exception {
        String binary = System.getenv("HYPERLOOMS_TEST_PROVIDER_AGENT");
        String pkiBinary = System.getenv("HYPERLOOMS_TEST_LAN_PKI");
        Assumptions.assumeTrue(binary != null && Files.isExecutable(Path.of(binary)),
                "Set HYPERLOOMS_TEST_PROVIDER_AGENT to the built Go agent");
        Assumptions.assumeTrue(pkiBinary != null && Files.isExecutable(Path.of(pkiBinary)),
                "Set HYPERLOOMS_TEST_LAN_PKI to the built operator test-PKI helper");
        Jwt ownerJwt = Jwt.withTokenValue("test").header("alg", "none")
                .issuer("https://issuer.example.invalid")
                .subject("mtls-go-agent-" + UUID.randomUUID())
                .claim("aud", List.of("hyperlooms-api")).build();
        String owner = RequesterIdentity.fromVerifiedJwt(ownerJwt);
        ProviderEnrollmentInvite invite = enrollment.issueInvite(owner, Duration.ofMinutes(30));
        inviteIds.add(invite.inviteId());
        UUID nodeId = enrollment.redeemInvite(invite.token()).nodeId();
        Path clientKey = temporary.resolve("device.key");
        Path csr = temporary.resolve("device.csr");
        TestCa.openssl(temporary, "ecparam", "-name", "prime256v1", "-genkey",
                "-noout", "-out", clientKey.toString());
        TestCa.openssl(temporary, "req", "-new", "-key", clientKey.toString(),
                "-out", csr.toString(), "-subj", "/CN=provider",
                "-addext", "subjectAltName=" + providerSan(nodeId));
        Path bundle = temporary.resolve("operator-lan-test-pki");
        Process pki = new ProcessBuilder(pkiBinary, "-dir", bundle.toString(),
                "-server-ip", "127.0.0.1", "-node-id", nodeId.toString(),
                "-csr", csr.toString()).redirectErrorStream(true).start();
        if (!pki.waitFor(20, TimeUnit.SECONDS)) {
            pki.destroyForcibly();
            throw new AssertionError("operator test-PKI helper timed out");
        }
        assertEquals(0, pki.exitValue(), "operator test-PKI helper failed: "
                + new String(pki.getInputStream().readAllBytes(), StandardCharsets.UTF_8));
        Path ca = bundle.resolve("ca.pem");
        SignedCertificate serverCertificate = new SignedCertificate(
                bundle.resolve("server.pem"), bundle.resolve("server.key"));
        SignedCertificate clientCertificate = new SignedCertificate(
                bundle.resolve("client.pem"), clientKey);
        identities.bindExpectedCertificate(nodeId,
                new OperatorCertificateVerifier(ca.toString())
                        .verifyClientCertificate(clientCertificate.certificate()));

        try (TestServer server = new TestServer(serverCertificate, ca, sessions)) {
            Path log = temporary.resolve("real-go-agent.log");
            int healthPort;
            try (ServerSocket reservation = new ServerSocket(0, 1, InetAddress.getByName("127.0.0.1"))) {
                healthPort = reservation.getLocalPort();
            }
            ProcessBuilder builder = new ProcessBuilder(binary);
            builder.redirectErrorStream(true).redirectOutput(log.toFile());
            Map<String, String> environment = builder.environment();
            environment.put("HYPERLOOMS_AGENT_GRPC_ADDRESS", "127.0.0.1:" + server.port());
            environment.put("HYPERLOOMS_AGENT_NODE_ID", nodeId.toString());
            environment.put("HYPERLOOMS_AGENT_SERVER_CA", ca.toString());
            environment.put("HYPERLOOMS_AGENT_CLIENT_CERT", clientCertificate.certificate().toString());
            environment.put("HYPERLOOMS_AGENT_CLIENT_KEY", clientCertificate.key().toString());
            environment.put("HYPERLOOMS_AGENT_STATE_DIR", temporary.resolve("agent-state").toString());
            environment.put("HYPERLOOMS_AGENT_HEALTH_ADDRESS", "127.0.0.1:" + healthPort);
            environment.put("HYPERLOOMS_AGENT_EXECUTION_ENABLED", "false");
            environment.put("HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED", "false");
            Process process = builder.start();
            try {
                boolean online = false;
                for (int attempt = 0; attempt < 80; attempt++) {
                    if (!process.isAlive()) {
                        throw new AssertionError("Go agent exited before authentication: "
                                + Files.readString(log));
                    }
                    if ("ONLINE".equals(reads.recentOwned(owner).get(0).connectionState())) {
                        online = true;
                        break;
                    }
                    Thread.sleep(250);
                }
                assertTrue(online, "real Go agent did not appear online: " + Files.readString(log));
                ProviderNodeView visible = reads.recentOwned(owner).get(0);
                assertEquals("VERIFIED", visible.enrollmentState());
                assertEquals("OFFLINE", visible.availabilityState());
                assertEquals(0L, jdbc.queryForObject(
                        "SELECT COUNT(*) FROM provider_gpus WHERE node_id = ?", Long.class, nodeId));
                mvc.perform(get("/api/v1/providers")
                                .with(jwt().jwt(ownerJwt).authorities(
                                        new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isOk())
                        .andExpect(jsonPath("$[0].nodeId").value(nodeId.toString()))
                        .andExpect(jsonPath("$[0].connectionState").value("ONLINE"))
                        .andExpect(jsonPath("$[0].enrollmentState").value("VERIFIED"))
                        .andExpect(jsonPath("$[0].availabilityState").value("OFFLINE"));
                Jwt differentOwner = Jwt.withTokenValue("test").header("alg", "none")
                        .issuer("https://issuer.example.invalid").subject("someone-else")
                        .claim("aud", List.of("hyperlooms-api")).build();
                mvc.perform(get("/api/v1/providers")
                                .with(jwt().jwt(differentOwner).authorities(
                                        new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isOk())
                        .andExpect(jsonPath("$.length()").value(0));
            } finally {
                // A hard kill can leave the Windows lock/log handles open when JUnit
                // immediately removes its private temp directory. Exercise the same
                // graceful local stop used by the installed preview, then wait.
                boolean stopRequested = false;
                IOException stopFailure = null;
                if (process.isAlive()) {
                    try {
                        requestLocalAgentStop(healthPort);
                        stopRequested = true;
                    } catch (IOException failure) {
                        stopFailure = failure;
                        process.destroy();
                    }
                }
                if (!process.waitFor(10, TimeUnit.SECONDS)) {
                    process.destroyForcibly();
                    process.waitFor(5, TimeUnit.SECONDS);
                }
                assertTrue(!process.isAlive(), "Go agent did not release its test identity: "
                        + Files.readString(log));
                process.getInputStream().close();
                process.getErrorStream().close();
                process.getOutputStream().close();
                if (stopFailure != null) {
                    throw new AssertionError("Go agent did not accept local stop: " + Files.readString(log),
                            stopFailure);
                }
                if (stopRequested) {
                    assertEquals(0, process.exitValue(), "Go agent exited unsuccessfully after local stop: "
                            + Files.readString(log));
                }
            }
        }
    }

    private static void requestLocalAgentStop(int port) throws IOException {
        String origin = "http://127.0.0.1:" + port;
        HttpRequest request = HttpRequest.newBuilder(URI.create(origin + "/api/agent/stop"))
                .header("Origin", origin)
                .header("X-Hyperlooms-Action", "stop-agent")
                .timeout(Duration.ofSeconds(2))
                .POST(HttpRequest.BodyPublishers.noBody())
                .build();
        try {
            HttpResponse<String> response = HttpClient.newHttpClient().send(request,
                    HttpResponse.BodyHandlers.ofString());
            if (response.statusCode() != 202) {
                throw new IOException("local agent stop returned HTTP " + response.statusCode()
                        + ": " + response.body());
            }
        } catch (InterruptedException interrupted) {
            Thread.currentThread().interrupt();
            throw new IOException("interrupted while stopping local Go agent", interrupted);
        }
    }

    @Test
    void isolatedProviderContainerReachesPrivateIpAndAppearsOnline() throws Exception {
        String image = System.getenv("HYPERLOOMS_TEST_PROVIDER_AGENT_CONTAINER_IMAGE");
        String pkiBinary = System.getenv("HYPERLOOMS_TEST_LAN_PKI");
        Assumptions.assumeTrue(image != null && !image.isBlank() &&
                pkiBinary != null && Files.isExecutable(Path.of(pkiBinary)),
                "Set the container image and operator test-PKI helper for the bridge-network check");
        String gateway = System.getenv("HYPERLOOMS_TEST_CONTAINER_HOST_IP");
        if (gateway == null || gateway.isBlank()) {
            gateway = boundedCommand("docker", "network", "inspect", "bridge", "--format",
                    "{{(index .IPAM.Config 0).Gateway}}").trim();
        }
        InetAddress address = InetAddress.getByName(gateway);
        assertTrue(address instanceof Inet4Address && address.isSiteLocalAddress()
                && !address.isLoopbackAddress(), "Docker gateway is not a private non-loopback IPv4 address");

        Jwt ownerJwt = Jwt.withTokenValue("test").header("alg", "none")
                .issuer("https://issuer.example.invalid")
                .subject("mtls-bridge-agent-" + UUID.randomUUID())
                .claim("aud", List.of("hyperlooms-api")).build();
        String owner = RequesterIdentity.fromVerifiedJwt(ownerJwt);
        ProviderEnrollmentInvite invite = enrollment.issueInvite(owner, Duration.ofMinutes(30));
        inviteIds.add(invite.inviteId());
        UUID nodeId = enrollment.redeemInvite(invite.token()).nodeId();
        Path clientKey = temporary.resolve("bridge-device.key");
        Path csr = temporary.resolve("bridge-device.csr");
        TestCa.openssl(temporary, "ecparam", "-name", "prime256v1", "-genkey",
                "-noout", "-out", clientKey.toString());
        TestCa.openssl(temporary, "req", "-new", "-key", clientKey.toString(),
                "-out", csr.toString(), "-subj", "/CN=provider",
                "-addext", "subjectAltName=" + providerSan(nodeId));
        Path issuer = temporary.resolve("bridge-issuer");
        boundedCommand(pkiBinary, "bootstrap", "-dir", issuer.toString(), "-server-ip", gateway);
        boundedCommand(pkiBinary, "sign-client", "-dir", issuer.toString(),
                "-node-id", nodeId.toString(), "-csr", csr.toString());
        Path ca = issuer.resolve("ca.pem");
        Path clientCert = issuer.resolve("providers").resolve(nodeId.toString()).resolve("client.pem");
        identities.bindExpectedCertificate(nodeId,
                new OperatorCertificateVerifier(ca.toString()).verifyClientCertificate(clientCert));

        SignedCertificate serverCertificate = new SignedCertificate(
                issuer.resolve("server.pem"), issuer.resolve("server.key"));
        try (TestServer server = new TestServer(serverCertificate, ca, sessions)) {
            String containerName = "hyperlooms-presence-" + nodeId.toString().substring(0, 8);
            Path log = temporary.resolve("bridge-agent.log");
            // JUnit's temporary directory and the client key are private to the runner user.
            // Docker root may be user-namespace remapped, so run the isolated agent as that
            // same numeric identity instead of weakening the certificate permissions.
            String hostUid = boundedCommand("id", "-u").trim();
            String hostGid = boundedCommand("id", "-g").trim();
            List<String> command = new ArrayList<>(List.of("docker", "run", "--rm", "--name", containerName,
                    "--network", "bridge", "--user", hostUid + ":" + hostGid,
                    "--read-only", "--cap-drop=ALL",
                    "--security-opt=no-new-privileges", "--pids-limit=64", "--memory=256m",
                    "--memory-swap=256m", "--tmpfs", "/state:rw,noexec,nosuid,size=8m,mode=0700,uid="
                            + hostUid + ",gid=" + hostGid,
                    "--mount", "type=bind,src=" + temporary.toAbsolutePath() + ",dst=/secrets,readonly",
                    "--env", "HYPERLOOMS_AGENT_GRPC_ADDRESS=" + gateway + ":" + server.port(),
                    "--env", "HYPERLOOMS_AGENT_NODE_ID=" + nodeId,
                    "--env", "HYPERLOOMS_AGENT_SERVER_CA=/secrets/bridge-issuer/ca.pem",
                    "--env", "HYPERLOOMS_AGENT_CLIENT_CERT=/secrets/bridge-issuer/providers/"
                            + nodeId + "/client.pem",
                    "--env", "HYPERLOOMS_AGENT_CLIENT_KEY=/secrets/bridge-device.key",
                    "--env", "HYPERLOOMS_AGENT_STATE_DIR=/state",
                    "--env", "HYPERLOOMS_AGENT_HEALTH_ADDRESS=127.0.0.1:0",
                    "--env", "HYPERLOOMS_AGENT_EXECUTION_ENABLED=false",
                    "--env", "HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED=false", image));
            Process process = new ProcessBuilder(command).redirectErrorStream(true)
                    .redirectOutput(log.toFile()).start();
            try {
                boolean online = false;
                for (int attempt = 0; attempt < 100; attempt++) {
                    if (!process.isAlive()) {
                        throw new AssertionError("isolated Go agent exited: " + Files.readString(log));
                    }
                    if ("ONLINE".equals(reads.recentOwned(owner).get(0).connectionState())) {
                        online = true;
                        break;
                    }
                    Thread.sleep(250);
                }
                assertTrue(online, "bridge-network agent did not appear Online: " + Files.readString(log));
                mvc.perform(get("/api/v1/providers")
                                .with(jwt().jwt(ownerJwt).authorities(
                                        new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isOk())
                        .andExpect(jsonPath("$[0].nodeId").value(nodeId.toString()))
                        .andExpect(jsonPath("$[0].connectionState").value("ONLINE"))
                        .andExpect(jsonPath("$[0].availabilityState").value("OFFLINE"));
                Jwt otherOwner = Jwt.withTokenValue("test").header("alg", "none")
                        .issuer("https://issuer.example.invalid")
                        .subject("mtls-bridge-other-" + UUID.randomUUID())
                        .claim("aud", List.of("hyperlooms-api")).build();
                mvc.perform(get("/api/v1/providers")
                                .with(jwt().jwt(otherOwner).authorities(
                                        new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isOk())
                        .andExpect(jsonPath("$.length()").value(0));
                assertEquals(0L, jdbc.queryForObject(
                        "SELECT COUNT(*) FROM provider_gpus WHERE node_id = ?", Long.class, nodeId));
            } finally {
                Process stop = new ProcessBuilder("docker", "stop", "-t", "2", containerName)
                        .redirectErrorStream(true).start();
                if (!stop.waitFor(10, TimeUnit.SECONDS)) {
                    stop.destroyForcibly();
                }
                if (!process.waitFor(10, TimeUnit.SECONDS)) {
                    process.destroyForcibly();
                    process.waitFor(5, TimeUnit.SECONDS);
                }
            }
        }
    }

    private static String boundedCommand(String... command) throws Exception {
        Process process = new ProcessBuilder(command).redirectErrorStream(true).start();
        if (!process.waitFor(20, TimeUnit.SECONDS)) {
            process.destroyForcibly();
            throw new AssertionError("test command timed out: " + command[0]);
        }
        String output = new String(process.getInputStream().readAllBytes(), StandardCharsets.UTF_8);
        assertEquals(0, process.exitValue(), "test command failed: " + output);
        return output;
    }

    @BeforeEach
    void requireOpenSslOnWindows() {
        if (System.getProperty("os.name", "").toLowerCase().contains("windows")) {
            String openssl = System.getenv("HYPERLOOMS_TEST_OPENSSL");
            Assumptions.assumeTrue(openssl != null && Files.isExecutable(Path.of(openssl)),
                    "Set HYPERLOOMS_TEST_OPENSSL to an OpenSSL executable on Windows");
        }
    }

    @AfterEach
    void removeTestRecords() {
        for (UUID jobId : jobIds) {
            jdbc.update("DELETE FROM outbox_events WHERE aggregate_id = ?", jobId);
            jdbc.update("DELETE FROM lease_execution_command_staging WHERE lease_id IN "
                    + "(SELECT c.lease_id FROM lease_execution_commands c "
                    + "JOIN gpu_leases l ON l.id = c.lease_id "
                    + "JOIN job_attempts a ON a.id = l.attempt_id WHERE a.job_id = ?)", jobId);
            jdbc.update("DELETE FROM lease_execution_commands WHERE lease_id IN "
                    + "(SELECT l.id FROM gpu_leases l "
                    + "JOIN job_attempts a ON a.id = l.attempt_id WHERE a.job_id = ?)", jobId);
            jdbc.update("DELETE FROM gpu_leases WHERE attempt_id IN "
                    + "(SELECT id FROM job_attempts WHERE job_id = ?)", jobId);
            jdbc.update("DELETE FROM job_attempts WHERE job_id = ?", jobId);
            jdbc.update("DELETE FROM jobs WHERE id = ?", jobId);
        }
        for (UUID recipeId : recipeIds) {
            jdbc.update("DELETE FROM workload_recipes WHERE id = ?", recipeId);
        }
        for (UUID inviteId : inviteIds) {
            List<UUID> nodeIds = jdbc.queryForList(
                    "SELECT node_id FROM provider_enrollment_invites WHERE id = ? AND node_id IS NOT NULL",
                    UUID.class, inviteId);
            for (UUID nodeId : nodeIds) {
                jdbc.update("DELETE FROM provider_gpus WHERE node_id = ?", nodeId);
                jdbc.update("DELETE FROM outbox_events WHERE aggregate_id = ?", nodeId);
                jdbc.update("DELETE FROM provider_certificates WHERE node_id = ?", nodeId);
            }
            jdbc.update("DELETE FROM provider_enrollment_invites WHERE id = ?", inviteId);
            for (UUID nodeId : nodeIds) {
                jdbc.update("DELETE FROM provider_nodes WHERE id = ?", nodeId);
            }
        }
    }

    @Test
    void preparedCommandStagesAcrossRealMtlsAndRecordsReceipt() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 51);
        SignedCertificate clientCertificate = ca.issue("client", providerSan(nodeId), "clientAuth", 52);
        identities.bindExpectedCertificate(nodeId,
                new OperatorCertificateVerifier(ca.certificate().toString())
                        .verifyClientCertificate(clientCertificate.certificate()));

        Map<String, byte[]> content = new HashMap<>();
        InputObjectStore objects = new InputObjectStore() {
            @Override public InputStream get(String key) {
                byte[] value = content.get(key);
                if (value == null) {
                    throw new InputObjectMissingException();
                }
                return new ByteArrayInputStream(value);
            }
            @Override public void put(String key, byte[] bytes) {
                throw new UnsupportedOperationException();
            }
            @Override public boolean putIfAbsent(String key, byte[] bytes) {
                throw new UnsupportedOperationException();
            }
        };
        @SuppressWarnings("unchecked")
        ObjectProvider<ScopedInputReadService> readers = mock(ObjectProvider.class);
        when(readers.getIfAvailable()).thenReturn(new ScopedInputReadService(jdbc, executionPlans, objects));
        AgentArtifactGrpcService artifacts = new AgentArtifactGrpcService(readers, true);

        try (TestServer server = new TestServer(serverCertificate, ca.certificate(), sessions, artifacts);
                TestSession client = server.connect(clientCertificate, ca.certificate())) {
            client.send(hello(nodeId, true));
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .getHelloAcknowledgement().getAccepted());
            jdbc.update("UPDATE provider_gpus SET verification_state = 'VERIFIED', "
                    + "verified_at = CURRENT_TIMESTAMP WHERE node_id = ? AND gpu_uuid = 'GPU-test'", nodeId);
            jdbc.update("UPDATE provider_nodes SET availability_state = 'AVAILABLE', "
                    + "last_seen_at = CURRENT_TIMESTAMP WHERE id = ?", nodeId);

            UUID recipeId = UUID.randomUUID();
            recipeIds.add(recipeId);
            String digest = "a".repeat(64);
            jdbc.update("""
                    INSERT INTO workload_recipes
                        (id, name, image_repository, image_digest, max_runtime_seconds,
                         min_vram_bytes, state, approved_at)
                    VALUES (?, ?, 'registry.example.invalid/hyperlooms/test', ?, 60,
                        1073741824, 'APPROVED', CURRENT_TIMESTAMP)
                    """, recipeId, "mtls-stage-test-" + recipeId, "sha256:" + digest);
            UUID jobId = UUID.randomUUID();
            jobIds.add(jobId);
            byte[] input = "{\"small\":\"mtls input\"}".getBytes(StandardCharsets.US_ASCII);
            byte[] manifest = ("{\"files\":[{\"path\":\"request.json\",\"sha256\":\""
                    + sha256(input) + "\",\"sizeBytes\":" + input.length
                    + "}],\"schemaVersion\":1}").getBytes(StandardCharsets.US_ASCII);
            String prefix = "jobs/" + jobId + "/verified/snapshot/";
            content.put(prefix + "manifest.json", manifest);
            content.put(prefix + "files/request.json", input);
            jdbc.update("""
                    INSERT INTO jobs
                        (id, requester_subject, recipe_id, state, idempotency_key,
                         request_sha256, request_version, input_manifest_sha256,
                         verified_input_manifest_sha256, input_artifact_prefix,
                         input_verified_at, input_file_count, input_total_bytes)
                    VALUES (?, ?, ?, 'QUEUED', ?, ?, 1, ?, ?, ?, CURRENT_TIMESTAMP, 1, ?)
                    """, jobId, "mtls-stage-test:" + jobId, recipeId, jobId.toString(), digest,
                    sha256(manifest), sha256(manifest), prefix, input.length);
            LeaseAssignment assignment = claims.claimNext().orElseThrow();
            assertEquals(jobId, assignment.jobId());

            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-stage-offer")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(1)).build());
            assertEquals(assignment.leaseId().toString(),
                    assertInstanceOf(ConnectResponse.class, client.receive())
                            .getLeaseOffer().getLeaseId());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .hasHeartbeatAcknowledgement());

            client.send(ConnectRequest.newBuilder().setMessageId("receipt-stage-offer")
                    .setLeaseReceipt(AgentLeaseReceipt.newBuilder().setNodeId(nodeId.toString())
                            .setLeaseId(assignment.leaseId().toString())
                            .setFencingToken(assignment.fencingToken())).build());
            assertEquals("receipt-stage-offer", assertInstanceOf(ConnectResponse.class, client.receive())
                    .getLeaseReceiptAcknowledgement().getRequestMessageId());

            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-stage-command")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(2)).build());
            var command = assertInstanceOf(ConnectResponse.class, client.receive())
                    .getExecutionCommand();
            assertEquals(assignment.leaseId().toString(), command.getLeaseId());
            assertEquals(assignment.fencingToken(), command.getFencingToken());
            assertEquals("GPU-test", command.getGpuUuid());
            assertEquals("sha256:" + digest, command.getImageDigest());
            assertEquals(prefix, command.getVerifiedInputPrefix());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .hasHeartbeatAcknowledgement());

            client.send(ConnectRequest.newBuilder().setMessageId("stage-receipt")
                    .setCommandStaged(AgentCommandStaged.newBuilder().setNodeId(nodeId.toString())
                            .setLeaseId(assignment.leaseId().toString())
                            .setCommandId(command.getCommandId())
                            .setFencingToken(assignment.fencingToken())).build());
            assertEquals("stage-receipt", assertInstanceOf(ConnectResponse.class, client.receive())
                    .getCommandStagedAcknowledgement().getRequestMessageId());
            assertEquals(1L, jdbc.queryForObject("""
                    SELECT COUNT(*) FROM lease_execution_command_staging
                    WHERE command_id = ? AND node_id = ? AND fencing_token = ?
                    """, Long.class, UUID.fromString(command.getCommandId()), nodeId,
                    assignment.fencingToken()));

            ReadInputRequest read = ReadInputRequest.newBuilder()
                    .setLeaseId(assignment.leaseId().toString())
                    .setCommandId(command.getCommandId())
                    .setFencingToken(assignment.fencingToken()).build();
            var chunks = AgentArtifactServiceGrpc.newBlockingStub(client.channel).readInput(read);
            byte[] received = chunks.next().getData().toByteArray();
            assertEquals(new String(input, StandardCharsets.US_ASCII),
                    new String(received, StandardCharsets.US_ASCII));
            assertTrue(!chunks.hasNext());
            ReadInputRequest wrongToken = read.toBuilder().setFencingToken(assignment.fencingToken() + 1).build();
            assertEquals(Status.Code.PERMISSION_DENIED, Status.fromThrowable(assertThrows(
                    io.grpc.StatusRuntimeException.class, () -> AgentArtifactServiceGrpc
                            .newBlockingStub(client.channel).readInput(wrongToken).next())).getCode());

            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-after-stage")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(3)).build());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .hasHeartbeatAcknowledgement());
            jdbc.update("UPDATE provider_certificates SET revoked_at = CURRENT_TIMESTAMP "
                    + "WHERE node_id = ?", nodeId);
            assertEquals(Status.Code.PERMISSION_DENIED, Status.fromThrowable(assertThrows(
                    io.grpc.StatusRuntimeException.class, () -> AgentArtifactServiceGrpc
                            .newBlockingStub(client.channel).readInput(read).next())).getCode());
        }
    }

    @Test
    void approvedLeaseTransfersInputAndResultAcrossRealMtlsAndS3() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 61);
        SignedCertificate clientCertificate = ca.issue("client", providerSan(nodeId), "clientAuth", 62);
        identities.bindExpectedCertificate(nodeId,
                new OperatorCertificateVerifier(ca.certificate().toString())
                        .verifyClientCertificate(clientCertificate.certificate()));

        @SuppressWarnings("unchecked")
        ObjectProvider<ScopedInputReadService> readers = mock(ObjectProvider.class);
        when(readers.getIfAvailable()).thenReturn(scopedInputs);
        AgentArtifactGrpcService artifacts = new AgentArtifactGrpcService(readers, true);
        AgentExecutionGrpcService execution = new AgentExecutionGrpcService(
                runtime, results, true, true, true, true, true);
        UUID recipeId = UUID.randomUUID();
        recipeIds.add(recipeId);
        String imageDigest = "b".repeat(64);
        jdbc.update("""
                INSERT INTO workload_recipes
                    (id, name, image_repository, image_digest, max_runtime_seconds,
                     min_vram_bytes, state, approved_at)
                VALUES (?, ?, 'registry.example.invalid/hyperlooms/test', ?, 60,
                    1073741824, 'APPROVED', CURRENT_TIMESTAMP)
                """, recipeId, "mtls-result-test-" + recipeId, "sha256:" + imageDigest);
        UUID jobId = UUID.randomUUID();
        jobIds.add(jobId);
        Jwt ownerJwt = Jwt.withTokenValue("test").header("alg", "none")
                .issuer("https://issuer.example.invalid")
                .subject("mtls-result-test-" + jobId)
                .claim("aud", List.of("hyperlooms-api")).build();
        String owner = RequesterIdentity.fromVerifiedJwt(ownerJwt);
        byte[] input = "{\"epochs\":20,\"features\":[[1]],\"targets\":[2]}"
                .getBytes(StandardCharsets.US_ASCII);
        byte[] manifest = ("{\"files\":[{\"path\":\"request.json\",\"sha256\":\""
                + sha256(input) + "\",\"sizeBytes\":" + input.length
                + "}],\"schemaVersion\":1}").getBytes(StandardCharsets.US_ASCII);
        String prefix = "jobs/" + jobId + "/verified/snapshot/";
        List<String> objectKeys = new ArrayList<>(List.of(
                prefix + "manifest.json", prefix + "files/request.json"));
        try {
            store.put(objectKeys.get(0), manifest);
            store.put(objectKeys.get(1), input);
            jdbc.update("""
                    INSERT INTO jobs
                        (id, requester_subject, recipe_id, state, idempotency_key,
                         request_sha256, request_version, input_manifest_sha256,
                         verified_input_manifest_sha256, input_artifact_prefix,
                         input_verified_at, input_file_count, input_total_bytes)
                    VALUES (?, ?, ?, 'QUEUED', ?, ?, 1, ?, ?, ?, CURRENT_TIMESTAMP, 1, ?)
                    """, jobId, owner, recipeId, jobId.toString(), imageDigest,
                    sha256(manifest), sha256(manifest), prefix, input.length);

            try (TestServer server = new TestServer(serverCertificate, ca.certificate(),
                    sessions, artifacts, execution);
                    TestSession client = server.connect(clientCertificate, ca.certificate())) {
                client.send(hello(nodeId, true));
                assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                        .getHelloAcknowledgement().getAccepted());
                jdbc.update("UPDATE provider_gpus SET verification_state = 'VERIFIED', "
                        + "verified_at = CURRENT_TIMESTAMP WHERE node_id = ? AND gpu_uuid = 'GPU-test'", nodeId);
                jdbc.update("UPDATE provider_nodes SET availability_state = 'AVAILABLE', "
                        + "last_seen_at = CURRENT_TIMESTAMP WHERE id = ?", nodeId);
                LeaseAssignment assignment = claims.claimNext().orElseThrow();
                assertEquals(jobId, assignment.jobId());
                objectKeys.add("jobs/" + jobId + "/results/" + assignment.attemptId() + "/result.json");

                client.send(ConnectRequest.newBuilder().setMessageId("offer-result")
                        .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                                .setSequence(1)).build());
                assertEquals(assignment.leaseId().toString(),
                        assertInstanceOf(ConnectResponse.class, client.receive())
                                .getLeaseOffer().getLeaseId());
                assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                        .hasHeartbeatAcknowledgement());
                client.send(ConnectRequest.newBuilder().setMessageId("receipt-result")
                        .setLeaseReceipt(AgentLeaseReceipt.newBuilder().setNodeId(nodeId.toString())
                                .setLeaseId(assignment.leaseId().toString())
                                .setFencingToken(assignment.fencingToken())).build());
                assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                        .hasLeaseReceiptAcknowledgement());
                client.send(ConnectRequest.newBuilder().setMessageId("command-result")
                        .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                                .setSequence(2)).build());
                var command = assertInstanceOf(ConnectResponse.class, client.receive())
                        .getExecutionCommand();
                assertEquals(assignment.leaseId().toString(), command.getLeaseId());
                assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                        .hasHeartbeatAcknowledgement());
                client.send(ConnectRequest.newBuilder().setMessageId("staged-result")
                        .setCommandStaged(AgentCommandStaged.newBuilder().setNodeId(nodeId.toString())
                                .setLeaseId(assignment.leaseId().toString())
                                .setCommandId(command.getCommandId())
                                .setFencingToken(assignment.fencingToken())).build());
                assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                        .hasCommandStagedAcknowledgement());

                ReadInputRequest read = ReadInputRequest.newBuilder()
                        .setLeaseId(assignment.leaseId().toString())
                        .setCommandId(command.getCommandId())
                        .setFencingToken(assignment.fencingToken()).build();
                var chunks = AgentArtifactServiceGrpc.newBlockingStub(client.channel).readInput(read);
                assertEquals(ByteString.copyFrom(input), chunks.next().getData());
                assertTrue(!chunks.hasNext());
                var runner = AgentExecutionServiceGrpc.newBlockingStub(client.channel);
                AdvanceRequest advance = AdvanceRequest.newBuilder()
                        .setLeaseId(assignment.leaseId().toString())
                        .setCommandId(command.getCommandId())
                        .setFencingToken(assignment.fencingToken()).build();
                assertEquals(Status.Code.PERMISSION_DENIED, Status.fromThrowable(assertThrows(
                        io.grpc.StatusRuntimeException.class, () -> runner.advance(advance.toBuilder()
                                .setFencingToken(assignment.fencingToken() + 1)
                                .setAction(ExecutionAdvanceAction.EXECUTION_ADVANCE_ACTION_STARTING)
                                .build()))).getCode());
                assertTrue(runner.advance(advance.toBuilder()
                        .setAction(ExecutionAdvanceAction.EXECUTION_ADVANCE_ACTION_STARTING)
                        .build()).getExpiresAt().getSeconds() > 0);
                runner.advance(advance.toBuilder()
                        .setAction(ExecutionAdvanceAction.EXECUTION_ADVANCE_ACTION_RUNNING).build());
                runner.advance(advance.toBuilder()
                        .setAction(ExecutionAdvanceAction.EXECUTION_ADVANCE_ACTION_RENEW).build());

                byte[] output = ("{\"schemaVersion\":1,\"device\":\"cuda\",\"epochs\":20,"
                        + "\"weights\":[1.5],\"bias\":0.5,\"meanSquaredError\":0.01}")
                        .getBytes(StandardCharsets.US_ASCII);
                BlockingQueue<Object> uploads = new LinkedBlockingQueue<>();
                StreamObserver<UploadResultRequest> sender = AgentExecutionServiceGrpc.newStub(client.channel)
                        .uploadResult(new StreamObserver<>() {
                            @Override public void onNext(UploadResultResponse value) { uploads.add(value); }
                            @Override public void onError(Throwable failure) { uploads.add(failure); }
                            @Override public void onCompleted() { }
                        });
                sender.onNext(UploadResultRequest.newBuilder()
                        .setLeaseId(assignment.leaseId().toString())
                        .setCommandId(command.getCommandId())
                        .setFencingToken(assignment.fencingToken())
                        .setOffset(0).setData(ByteString.copyFrom(output))
                        .setTotalBytes(output.length).setSha256(sha256(output)).build());
                sender.onCompleted();
                Object receipt = uploads.poll(10, TimeUnit.SECONDS);
                assertEquals(sha256(output), assertInstanceOf(UploadResultResponse.class, receipt).getSha256());
                assertEquals("SUCCEEDED", jdbc.queryForObject(
                        "SELECT state FROM jobs WHERE id = ?", String.class, jobId));
                assertEquals("OFFLINE", jdbc.queryForObject(
                        "SELECT availability_state FROM provider_nodes WHERE id = ?", String.class, nodeId));
                assertEquals(ByteString.copyFrom(output), ByteString.copyFrom(results.readOwned(jobId, owner)));
                assertThrows(VerifiedResultService.ResultUnavailableException.class,
                        () -> results.readOwned(jobId, "another-owner"));
                mvc.perform(get("/api/v1/jobs/{jobId}/result", jobId)
                                .with(jwt().jwt(ownerJwt).authorities(
                                        new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isOk())
                        .andExpect(content().bytes(output));
                Jwt otherOwner = Jwt.withTokenValue("test").header("alg", "none")
                        .issuer("https://issuer.example.invalid")
                        .subject("mtls-result-other-" + UUID.randomUUID())
                        .claim("aud", List.of("hyperlooms-api")).build();
                mvc.perform(get("/api/v1/jobs/{jobId}/result", jobId)
                                .with(jwt().jwt(otherOwner).authorities(
                                        new SimpleGrantedAuthority("SCOPE_jobs:read"))))
                        .andExpect(status().isNotFound());
            }
        } finally {
            for (String key : objectKeys) {
                s3.deleteObject(DeleteObjectRequest.builder()
                        .bucket("hyperlooms-artifacts").key(key).build());
            }
        }
    }

    @Test
    void issuedLeaseOfferAndReceiptCrossRealMtlsAndReachDatabase() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 41);
        SignedCertificate clientCertificate = ca.issue("client", providerSan(nodeId), "clientAuth", 42);
        identities.bindExpectedCertificate(nodeId,
                new OperatorCertificateVerifier(ca.certificate().toString())
                        .verifyClientCertificate(clientCertificate.certificate()));

        try (TestServer server = new TestServer(serverCertificate, ca.certificate(), sessions);
                TestSession client = server.connect(clientCertificate, ca.certificate())) {
            client.send(hello(nodeId));
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .getHelloAcknowledgement().getAccepted());
            jdbc.update("UPDATE provider_gpus SET verification_state = 'VERIFIED', "
                    + "verified_at = CURRENT_TIMESTAMP WHERE node_id = ? AND gpu_uuid = 'GPU-test'", nodeId);
            jdbc.update("UPDATE provider_nodes SET availability_state = 'AVAILABLE', "
                    + "last_seen_at = CURRENT_TIMESTAMP WHERE id = ?", nodeId);

            UUID recipeId = UUID.randomUUID();
            recipeIds.add(recipeId);
            jdbc.update("""
                    INSERT INTO workload_recipes
                        (id, name, image_repository, image_digest, max_runtime_seconds,
                         min_vram_bytes, state, approved_at)
                    VALUES (?, ?, 'registry.example.invalid/hyperlooms/test', ?, 60,
                        1073741824, 'APPROVED', CURRENT_TIMESTAMP)
                    """, recipeId, "mtls-offer-test-" + recipeId, "sha256:" + "a".repeat(64));
            UUID jobId = UUID.randomUUID();
            jobIds.add(jobId);
            jdbc.update("""
                    INSERT INTO jobs
                        (id, requester_subject, recipe_id, state, idempotency_key, request_sha256)
                    VALUES (?, ?, ?, 'QUEUED', ?, ?)
                    """, jobId, "mtls-offer-test:" + jobId, recipeId, jobId.toString(), "a".repeat(64));
            LeaseAssignment assignment = claims.claimNext().orElseThrow();
            assertEquals(jobId, assignment.jobId());

            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-offer")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(1)).build());
            ConnectResponse offer = assertInstanceOf(ConnectResponse.class, client.receive());
            assertEquals(assignment.leaseId().toString(), offer.getLeaseOffer().getLeaseId());
            assertEquals(assignment.fencingToken(), offer.getLeaseOffer().getFencingToken());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .hasHeartbeatAcknowledgement());

            client.send(ConnectRequest.newBuilder().setMessageId("receipt-offer")
                    .setLeaseReceipt(AgentLeaseReceipt.newBuilder().setNodeId(nodeId.toString())
                            .setLeaseId(assignment.leaseId().toString())
                            .setFencingToken(assignment.fencingToken())).build());
            assertEquals("receipt-offer", assertInstanceOf(ConnectResponse.class, client.receive())
                    .getLeaseReceiptAcknowledgement().getRequestMessageId());
            assertEquals("ACKNOWLEDGED", jdbc.queryForObject(
                    "SELECT state FROM gpu_leases WHERE id = ?", String.class, assignment.leaseId()));
        }
    }

    @Test
    void boundCertificateHelloAndHeartbeatReachTheDatabase() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 11);
        SignedCertificate clientCertificate = ca.issue("client", providerSan(nodeId), "clientAuth", 12);
        X509Certificate leaf = new OperatorCertificateVerifier(ca.certificate().toString())
                .verifyClientCertificate(clientCertificate.certificate());
        identities.bindExpectedCertificate(nodeId, leaf);

        try (TestServer server = new TestServer(serverCertificate, ca.certificate(), sessions);
                TestSession client = server.connect(clientCertificate, ca.certificate())) {
            client.send(hello(nodeId));
            ConnectResponse helloAck = assertInstanceOf(ConnectResponse.class, client.receive());
            assertTrue(helloAck.getHelloAcknowledgement().getAccepted());
            assertEquals("VERIFIED/OFFLINE", jdbc.queryForObject("""
                    SELECT enrollment_state || '/' || availability_state
                    FROM provider_nodes WHERE id = ?
                    """, String.class, nodeId));
            assertEquals("REPORTED", jdbc.queryForObject("""
                    SELECT verification_state FROM provider_gpus
                    WHERE node_id = ? AND gpu_uuid = 'GPU-test'
                    """, String.class, nodeId));

            jdbc.update("UPDATE provider_nodes SET last_seen_at = NULL WHERE id = ?", nodeId);
            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-1")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(1))
                    .build());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .hasHeartbeatAcknowledgement());
            assertEquals(1L, jdbc.queryForObject("""
                    SELECT COUNT(*) FROM provider_nodes
                    WHERE id = ? AND last_seen_at IS NOT NULL AND availability_state = 'OFFLINE'
                    """, Long.class, nodeId));

            SignedCertificate replacement = ca.issue("replacement", providerSan(nodeId),
                    "clientAuth", 13);
            identities.stageReplacementCertificate(nodeId,
                    new OperatorCertificateVerifier(ca.certificate().toString())
                            .verifyClientCertificate(replacement.certificate()));
            try (TestSession rotated = server.connect(replacement, ca.certificate())) {
                rotated.send(hello(nodeId));
                assertTrue(assertInstanceOf(ConnectResponse.class, rotated.receive())
                        .getHelloAcknowledgement().getAccepted());
            }
            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-old-cert")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(2))
                    .build());
            assertEquals(Status.Code.PERMISSION_DENIED,
                    Status.fromThrowable(assertInstanceOf(Throwable.class, client.receive()))
                            .getCode());
        }
    }

    @Test
    void boundNodeCanAuthenticateWithZeroGpusWithoutBecomingSchedulable() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 61);
        SignedCertificate clientCertificate = ca.issue("client", providerSan(nodeId), "clientAuth", 62);
        identities.bindExpectedCertificate(nodeId,
                new OperatorCertificateVerifier(ca.certificate().toString())
                        .verifyClientCertificate(clientCertificate.certificate()));

        try (TestServer server = new TestServer(serverCertificate, ca.certificate(), sessions);
                TestSession client = server.connect(clientCertificate, ca.certificate())) {
            client.send(ConnectRequest.newBuilder().setMessageId("hello-no-gpu")
                    .setHello(AgentHello.newBuilder().setNodeId(nodeId.toString())
                            .setProtocolVersion(1).setAgentVersion("presence-only")
                            .setSupportsCommandStaging(false))
                    .build());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .getHelloAcknowledgement().getAccepted());
            assertEquals("VERIFIED/OFFLINE", jdbc.queryForObject("""
                    SELECT enrollment_state || '/' || availability_state
                    FROM provider_nodes WHERE id = ?
                    """, String.class, nodeId));
            assertEquals(0L, jdbc.queryForObject(
                    "SELECT COUNT(*) FROM provider_gpus WHERE node_id = ?", Long.class, nodeId));
            client.send(ConnectRequest.newBuilder().setMessageId("heartbeat-no-gpu")
                    .setHeartbeat(AgentHeartbeat.newBuilder().setNodeId(nodeId.toString())
                            .setSequence(1))
                    .build());
            assertTrue(assertInstanceOf(ConnectResponse.class, client.receive())
                    .hasHeartbeatAcknowledgement());
        }
    }

    @Test
    void trustedButUnboundCertificateIsDenied() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 21);
        SignedCertificate unbound = ca.issue("unbound", providerSan(nodeId), "clientAuth", 22);

        try (TestServer server = new TestServer(serverCertificate, ca.certificate(), sessions);
                TestSession client = server.connect(unbound, ca.certificate())) {
            client.send(hello(nodeId));
            Throwable failure = assertInstanceOf(Throwable.class, client.receive());
            assertEquals(Status.Code.PERMISSION_DENIED, Status.fromThrowable(failure).getCode());
            assertEquals("PENDING", jdbc.queryForObject(
                    "SELECT enrollment_state FROM provider_nodes WHERE id = ?", String.class, nodeId));
        }
    }

    @Test
    void tlsHandshakeWithoutClientCertificateIsRejected() throws Exception {
        UUID nodeId = pendingNode();
        TestCa ca = new TestCa(temporary);
        SignedCertificate serverCertificate = ca.issue("server", "DNS:localhost", "serverAuth", 31);

        try (TestServer server = new TestServer(serverCertificate, ca.certificate(), sessions);
                TestSession client = server.connectWithoutCertificate(ca.certificate())) {
            client.send(hello(nodeId));
            assertInstanceOf(Throwable.class, client.receive());
            assertEquals("PENDING", jdbc.queryForObject(
                    "SELECT enrollment_state FROM provider_nodes WHERE id = ?", String.class, nodeId));
        }
    }

    private UUID pendingNode() {
        ProviderEnrollmentInvite invite = enrollment.issueInvite(
                "mtls-integration:" + UUID.randomUUID(), Duration.ofMinutes(30));
        inviteIds.add(invite.inviteId());
        return enrollment.redeemInvite(invite.token()).nodeId();
    }

    private static String providerSan(UUID nodeId) {
        return "URI:urn:hyperlooms:provider:" + nodeId;
    }

    private static ConnectRequest hello(UUID nodeId) {
        return hello(nodeId, false);
    }

    private static ConnectRequest hello(UUID nodeId, boolean supportsStaging) {
        return ConnectRequest.newBuilder().setMessageId("hello-1")
                .setHello(AgentHello.newBuilder().setNodeId(nodeId.toString())
                        .setProtocolVersion(1).setAgentVersion("mtls-integration")
                        .setSupportsCommandStaging(supportsStaging)
                        .addGpus(GpuCapability.newBuilder().setGpuUuid("GPU-test")
                                .setModel("Test GPU").setVramBytes(8589934592L)
                                .setDriverVersion("test-driver").setCudaVersion("test-cuda")))
                .build();
    }

    private record SignedCertificate(Path certificate, Path key) { }

    private static final class TestCa {
        private final Path directory;
        private final Path certificate;
        private final Path key;

        private TestCa(Path directory) throws Exception {
            this.directory = directory;
            certificate = directory.resolve("ca.pem");
            key = directory.resolve("ca.key");
            openssl(directory, "req", "-x509", "-newkey", "rsa:2048", "-nodes",
                    "-keyout", key.toString(), "-out", certificate.toString(), "-days", "2",
                    "-subj", "/CN=Hyperlooms integration CA",
                    "-addext", "basicConstraints=critical,CA:TRUE",
                    "-addext", "keyUsage=critical,keyCertSign,cRLSign");
        }

        private Path certificate() {
            return certificate;
        }

        private SignedCertificate issue(String name, String san, String usage, int serial)
                throws Exception {
            Path clientKey = directory.resolve(name + ".key");
            Path csr = directory.resolve(name + ".csr");
            Path signed = directory.resolve(name + ".pem");
            Path extensions = directory.resolve(name + ".ext");
            Files.writeString(extensions, "basicConstraints=critical,CA:FALSE\n"
                    + "keyUsage=critical,digitalSignature,keyEncipherment\n"
                    + "extendedKeyUsage=" + usage + "\nsubjectAltName=" + san + "\n");
            openssl(directory, "req", "-new", "-newkey", "rsa:2048", "-nodes",
                    "-keyout", clientKey.toString(), "-out", csr.toString(),
                    "-subj", "/CN=" + name);
            openssl(directory, "x509", "-req", "-in", csr.toString(),
                    "-CA", certificate.toString(), "-CAkey", key.toString(),
                    "-out", signed.toString(), "-days", "2", "-set_serial",
                    Integer.toString(serial), "-extfile", extensions.toString());
            return new SignedCertificate(signed, clientKey);
        }

        private static void openssl(Path directory, String... args) throws Exception {
            List<String> command = new ArrayList<>();
            String openssl = System.getenv("HYPERLOOMS_TEST_OPENSSL");
            command.add(openssl == null || openssl.isBlank() ? "openssl" : openssl);
            command.addAll(List.of(args));
            Path output = Files.createTempFile(directory, "openssl-fixture-", ".log");
            try {
                Process process = new ProcessBuilder(command).directory(directory.toFile())
                        .redirectErrorStream(true).redirectOutput(output.toFile()).start();
                if (!process.waitFor(30, TimeUnit.SECONDS)) {
                    process.destroyForcibly();
                    process.waitFor(5, TimeUnit.SECONDS);
                    throw new IOException("OpenSSL fixture generation timed out: " + Files.readString(output));
                }
                if (process.exitValue() != 0) {
                    throw new IOException("OpenSSL fixture generation failed: " + Files.readString(output));
                }
            } finally {
                Files.deleteIfExists(output);
            }
        }
    }

    private static String sha256(byte[] bytes) throws Exception {
        return HexFormat.of().formatHex(MessageDigest.getInstance("SHA-256").digest(bytes));
    }

    private static final class TestServer implements AutoCloseable {
        private final Server server;

        private TestServer(SignedCertificate identity, Path ca, AgentSessionGrpcService service)
                throws IOException {
            this(identity, ca, service, null);
        }

        private TestServer(SignedCertificate identity, Path ca, AgentSessionGrpcService service,
                AgentArtifactGrpcService artifacts) throws IOException {
            this(identity, ca, service, artifacts, null);
        }

        private TestServer(SignedCertificate identity, Path ca, AgentSessionGrpcService service,
                AgentArtifactGrpcService artifacts, AgentExecutionGrpcService execution) throws IOException {
            ServerCredentials credentials = TlsServerCredentials.newBuilder()
                    .keyManager(identity.certificate().toFile(), identity.key().toFile())
                    .trustManager(ca.toFile())
                    .clientAuth(TlsServerCredentials.ClientAuth.REQUIRE)
                    .build();
            var builder = Grpc.newServerBuilderForPort(0, credentials)
                    .addService(ServerInterceptors.intercept(service, new AgentPeerInterceptor()));
            if (artifacts != null) {
                builder.addService(ServerInterceptors.intercept(artifacts, new AgentPeerInterceptor()));
            }
            if (execution != null) {
                builder.addService(ServerInterceptors.intercept(execution, new AgentPeerInterceptor()));
            }
            server = builder.build().start();
        }

        private TestSession connect(SignedCertificate identity, Path ca) throws IOException {
            ManagedChannel channel = Grpc.newChannelBuilderForAddress("localhost", server.getPort(),
                    TlsChannelCredentials.newBuilder().trustManager(ca.toFile())
                            .keyManager(identity.certificate().toFile(), identity.key().toFile())
                            .build()).build();
            return new TestSession(channel);
        }

        private int port() {
            return server.getPort();
        }

        private TestSession connectWithoutCertificate(Path ca) throws IOException {
            ManagedChannel channel = Grpc.newChannelBuilderForAddress("localhost", server.getPort(),
                    TlsChannelCredentials.newBuilder().trustManager(ca.toFile()).build()).build();
            return new TestSession(channel);
        }

        @Override
        public void close() {
            server.shutdownNow();
        }
    }

    private static final class TestSession implements AutoCloseable {
        private final ManagedChannel channel;
        private final BlockingQueue<Object> responses = new LinkedBlockingQueue<>();
        private final StreamObserver<ConnectRequest> requests;

        private TestSession(ManagedChannel channel) {
            this.channel = channel;
            requests = AgentSessionServiceGrpc.newStub(channel).connect(new StreamObserver<>() {
                @Override public void onNext(ConnectResponse response) { responses.add(response); }
                @Override public void onError(Throwable failure) { responses.add(failure); }
                @Override public void onCompleted() { responses.add(Boolean.TRUE); }
            });
        }

        private void send(ConnectRequest request) {
            requests.onNext(request);
        }

        private Object receive() throws InterruptedException {
            Object response = responses.poll(10, TimeUnit.SECONDS);
            if (response == null) {
                throw new AssertionError("timed out waiting for agent session response");
            }
            return response;
        }

        @Override
        public void close() {
            channel.shutdownNow();
        }
    }
}
