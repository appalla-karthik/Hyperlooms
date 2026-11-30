package dev.hyperlooms.controlplane.provider;

import static org.hamcrest.Matchers.hasItem;
import static org.junit.jupiter.api.Assertions.assertNotEquals;
import static org.junit.jupiter.api.Assertions.assertFalse;
import static org.springframework.security.test.web.servlet.request.SecurityMockMvcRequestPostProcessors.jwt;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.delete;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.patch;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.post;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

import com.fasterxml.jackson.databind.ObjectMapper;
import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.http.MediaType;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.test.web.servlet.MockMvc;

@Tag("integration")
@SpringBootTest(properties = {
        "hyperlooms.requester-api.enabled=true",
        "hyperlooms.requester-api.issuer-uri=https://issuer.example.invalid",
        "hyperlooms.requester-api.jwk-set-uri=https://issuer.example.invalid/jwks",
        "hyperlooms.requester-api.audience=hyperlooms-api",
        "hyperlooms.provider-onboarding.enabled=true",
        "hyperlooms.requester-api.storage.bucket=hyperlooms-artifacts",
        "hyperlooms.requester-api.storage.endpoint=http://localhost:9000",
        "hyperlooms.requester-api.storage.path-style=true",
        "hyperlooms.requester-api.storage.allow-insecure-local-endpoint=true",
        "hyperlooms.requester-api.storage.access-key=hyperlooms-local",
        "hyperlooms.requester-api.storage.secret-key=local-development-only-change-me"
})
@AutoConfigureMockMvc
class ProviderNodeControllerIntegrationTest {

    @Autowired
    private MockMvc mvc;

    @Autowired
    private JdbcTemplate jdbc;

    private final List<UUID> nodes = new ArrayList<>();
    private final List<UUID> invites = new ArrayList<>();
    private final ObjectMapper json = new ObjectMapper();

    @AfterEach
    void cleanup() {
        for (UUID invite : invites) {
            jdbc.update("DELETE FROM provider_enrollment_invites WHERE id = ?", invite);
        }
        for (UUID node : nodes) {
            jdbc.update("DELETE FROM provider_nodes WHERE id = ?", node);
        }
    }

    @Test
    void ownerMayIssueOnlyTwoShortLivedInvitesWithWriteScope() throws Exception {
        mvc.perform(post("/api/v1/providers/invites"))
                .andExpect(status().isUnauthorized());
        mvc.perform(post("/api/v1/providers/invites").with(requester("alice", "jobs:read")))
                .andExpect(status().isForbidden());
        for (int index = 0; index < 2; index++) {
            String body = mvc.perform(post("/api/v1/providers/invites")
                            .with(requester("alice", "jobs:write")))
                    .andExpect(status().isCreated())
                    .andExpect(jsonPath("$.token").isString())
                    .andReturn().getResponse().getContentAsString();
            var issued = json.readTree(body);
            UUID inviteId = UUID.fromString(issued.get("inviteId").asText());
            invites.add(inviteId);
            String token = issued.get("token").asText();
            assertNotEquals(token, jdbc.queryForObject(
                    "SELECT token_sha256 FROM provider_enrollment_invites WHERE id = ?",
                    String.class, inviteId));
        }
        mvc.perform(post("/api/v1/providers/invites").with(requester("alice", "jobs:write")))
                .andExpect(status().isTooManyRequests());
        String bobBody = mvc.perform(post("/api/v1/providers/invites")
                        .with(requester("bob", "jobs:write")))
                .andExpect(status().isCreated())
                .andReturn().getResponse().getContentAsString();
        invites.add(UUID.fromString(json.readTree(bobBody).get("inviteId").asText()));
    }

    @Test
    void invitationWorkspaceIsOwnerScopedSecretFreeAndRevocable() throws Exception {
        String issuedBody = mvc.perform(post("/api/v1/providers/invites")
                        .with(requester("alice", "jobs:write")))
                .andExpect(status().isCreated())
                .andReturn().getResponse().getContentAsString();
        var issued = json.readTree(issuedBody);
        UUID inviteId = UUID.fromString(issued.get("inviteId").asText());
        invites.add(inviteId);
        String token = issued.get("token").asText();
        String hash = jdbc.queryForObject(
                "SELECT token_sha256 FROM provider_enrollment_invites WHERE id = ?",
                String.class, inviteId);

        mvc.perform(get("/api/v1/providers/invites"))
                .andExpect(status().isUnauthorized());
        mvc.perform(get("/api/v1/providers/invites").with(requester("alice", "jobs:write")))
                .andExpect(status().isForbidden());
        String aliceList = mvc.perform(get("/api/v1/providers/invites")
                        .with(requester("alice", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[?(@.inviteId == '" + inviteId + "')].state")
                        .value(hasItem("AWAITING_OPERATOR")))
                .andReturn().getResponse().getContentAsString();
        assertFalse(aliceList.contains(token));
        assertFalse(aliceList.contains(hash));
        mvc.perform(get("/api/v1/providers/invites").with(requester("bob", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.length()").value(0));

        String path = "/api/v1/providers/invites/" + inviteId;
        mvc.perform(delete(path).with(requester("bob", "jobs:write")))
                .andExpect(status().isNotFound());
        mvc.perform(delete(path).with(requester("alice", "jobs:read")))
                .andExpect(status().isForbidden());
        mvc.perform(delete(path).with(requester("alice", "jobs:write")))
                .andExpect(status().isNoContent());
        mvc.perform(delete(path).with(requester("alice", "jobs:write")))
                .andExpect(status().isNotFound());
        mvc.perform(get("/api/v1/providers/invites").with(requester("alice", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[?(@.inviteId == '" + inviteId + "')].state")
                        .value(hasItem("REVOKED")));
    }

    @Test
    void ownerOnlySeesFreshVerifiedNodesAsOnline() throws Exception {
        UUID online = node("alice", "VERIFIED", "OFFLINE", "CURRENT_TIMESTAMP");
        node("alice", "VERIFIED", "AVAILABLE", "CURRENT_TIMESTAMP - INTERVAL '2 minutes'");
        node("alice", "PENDING", "OFFLINE", "CURRENT_TIMESTAMP");
        node("bob", "VERIFIED", "AVAILABLE", "CURRENT_TIMESTAMP");

        mvc.perform(get("/api/v1/providers").with(requester("alice", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.length()").value(3))
                .andExpect(jsonPath("$[?(@.nodeId == '" + online + "')].connectionState")
                        .value(hasItem("ONLINE")))
                .andExpect(jsonPath("$[?(@.enrollmentState == 'PENDING')].connectionState")
                        .value(hasItem("OFFLINE")))
                .andExpect(jsonPath("$[?(@.availabilityState == 'AVAILABLE')].connectionState")
                        .value(hasItem("OFFLINE")));
        mvc.perform(get("/api/v1/providers").with(requester("bob", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.length()").value(1));
        mvc.perform(get("/api/v1/providers/identity").with(requester("alice", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.ownerSubject").value(org.hamcrest.Matchers.startsWith("oidc:")));
        mvc.perform(get("/api/v1/providers").with(requester("alice", "jobs:write")))
                .andExpect(status().isForbidden());
        mvc.perform(get("/api/v1/providers"))
                .andExpect(status().isUnauthorized());
    }

    @Test
    void ownerCanNameOwnMachineWithoutChangingIdentityOrAnotherOwnersNode() throws Exception {
        UUID aliceNode = node("alice", "VERIFIED", "OFFLINE", "CURRENT_TIMESTAMP");
        UUID bobNode = node("bob", "VERIFIED", "OFFLINE", "CURRENT_TIMESTAMP");
        String alicePath = "/api/v1/providers/" + aliceNode + "/name";
        String bobPath = "/api/v1/providers/" + bobNode + "/name";

        mvc.perform(patch(alicePath).contentType(MediaType.APPLICATION_JSON)
                        .content("{\"displayName\":\"  Studio   RX 6500M  \"}")
                        .with(requester("alice", "jobs:write")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$.nodeId").value(aliceNode.toString()))
                .andExpect(jsonPath("$.displayName").value("Studio RX 6500M"));
        mvc.perform(get("/api/v1/providers").with(requester("alice", "jobs:read")))
                .andExpect(status().isOk())
                .andExpect(jsonPath("$[0].displayName").value("Studio RX 6500M"))
                .andExpect(jsonPath("$[0].connectionState").value("ONLINE"));
        mvc.perform(patch(bobPath).contentType(MediaType.APPLICATION_JSON)
                        .content("{\"displayName\":\"Not mine\"}")
                        .with(requester("alice", "jobs:write")))
                .andExpect(status().isNotFound());
        mvc.perform(patch(alicePath).contentType(MediaType.APPLICATION_JSON)
                        .content("{\"displayName\":\"Bad\\nName\"}")
                        .with(requester("alice", "jobs:write")))
                .andExpect(status().isBadRequest());
        mvc.perform(patch(alicePath).contentType(MediaType.APPLICATION_JSON)
                        .content("{\"displayName\":\"Other\"}")
                        .with(requester("alice", "jobs:read")))
                .andExpect(status().isForbidden());
        mvc.perform(patch(alicePath).contentType(MediaType.APPLICATION_JSON)
                        .content("{\"displayName\":\"Other\"}"))
                .andExpect(status().isUnauthorized());
        org.junit.jupiter.api.Assertions.assertEquals("Studio RX 6500M", jdbc.queryForObject(
                "SELECT display_name FROM provider_nodes WHERE id = ?", String.class, aliceNode));
        org.junit.jupiter.api.Assertions.assertNull(jdbc.queryForObject(
                "SELECT display_name FROM provider_nodes WHERE id = ?", String.class, bobNode));
    }

    private UUID node(String subject, String enrollment, String availability, String seenExpression) {
        UUID id = UUID.randomUUID();
        nodes.add(id);
        Jwt jwt = Jwt.withTokenValue("test").header("alg", "none")
                .issuer("https://issuer.example.invalid").subject(subject).build();
        jdbc.update("INSERT INTO provider_nodes (id, owner_subject, enrollment_state, "
                + "availability_state, last_seen_at) VALUES (?, ?, ?, ?, " + seenExpression + ")",
                id, RequesterIdentity.fromVerifiedJwt(jwt), enrollment, availability);
        return id;
    }

    private static org.springframework.security.test.web.servlet.request.SecurityMockMvcRequestPostProcessors.JwtRequestPostProcessor
            requester(String subject, String scope) {
        return jwt().jwt(token -> token.claim("iss", "https://issuer.example.invalid")
                        .claim("sub", subject).claim("aud", List.of("hyperlooms-api")))
                .authorities(new SimpleGrantedAuthority("SCOPE_" + scope));
    }
}
