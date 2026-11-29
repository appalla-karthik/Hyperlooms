package dev.hyperlooms.controlplane.provider;

import static org.hamcrest.Matchers.hasItem;
import static org.springframework.security.test.web.servlet.request.SecurityMockMvcRequestPostProcessors.jwt;
import static org.springframework.test.web.servlet.request.MockMvcRequestBuilders.get;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.jsonPath;
import static org.springframework.test.web.servlet.result.MockMvcResultMatchers.status;

import java.util.ArrayList;
import java.util.List;
import java.util.UUID;

import dev.hyperlooms.controlplane.shared.security.RequesterIdentity;
import org.junit.jupiter.api.AfterEach;
import org.junit.jupiter.api.Tag;
import org.junit.jupiter.api.Test;
import org.springframework.beans.factory.annotation.Autowired;
import org.springframework.boot.test.context.SpringBootTest;
import org.springframework.boot.webmvc.test.autoconfigure.AutoConfigureMockMvc;
import org.springframework.jdbc.core.JdbcTemplate;
import org.springframework.security.core.authority.SimpleGrantedAuthority;
import org.springframework.security.oauth2.jwt.Jwt;
import org.springframework.test.web.servlet.MockMvc;

@Tag("integration")
@SpringBootTest(properties = {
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
class ProviderNodeControllerIntegrationTest {

    @Autowired
    private MockMvc mvc;

    @Autowired
    private JdbcTemplate jdbc;

    private final List<UUID> nodes = new ArrayList<>();

    @AfterEach
    void cleanup() {
        for (UUID node : nodes) {
            jdbc.update("DELETE FROM provider_nodes WHERE id = ?", node);
        }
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
