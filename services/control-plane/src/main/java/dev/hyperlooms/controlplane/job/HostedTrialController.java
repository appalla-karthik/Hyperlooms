package dev.hyperlooms.controlplane.job;

import java.io.IOException;
import java.util.UUID;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.ObjectMapper;
import dev.hyperlooms.controlplane.provider.EnrollmentDeniedException;
import dev.hyperlooms.controlplane.provider.HostedPresenceController;
import io.swagger.v3.oas.annotations.Operation;
import io.swagger.v3.oas.annotations.media.Content;
import io.swagger.v3.oas.annotations.media.Schema;
import io.swagger.v3.oas.annotations.parameters.RequestBody;
import jakarta.servlet.http.HttpServletRequest;
import org.springframework.boot.autoconfigure.condition.ConditionalOnProperty;
import org.springframework.context.annotation.Profile;
import org.springframework.http.CacheControl;
import org.springframework.http.HttpStatus;
import org.springframework.http.ResponseEntity;
import org.springframework.web.bind.annotation.ExceptionHandler;
import org.springframework.web.bind.annotation.PostMapping;
import org.springframework.web.bind.annotation.RequestHeader;
import org.springframework.web.bind.annotation.RestController;

/** Separate proof domain from presence. Sign all bytes, including the grant, action and result. */
@RestController
@Profile("mariadb")
@ConditionalOnProperty(name = {"hyperlooms.hosted-pairing.enabled", "hyperlooms.requester-api.enabled"}, havingValue = "true")
public class HostedTrialController {
    private static final ObjectMapper JSON = new ObjectMapper()
            .enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS);
    private final HostedPresenceController devices;
    private final HostedTrialService trials;

    public HostedTrialController(HostedPresenceController devices, HostedTrialService trials) {
        this.devices = devices;
        this.trials = trials;
    }

    public record Packet(
            @Schema(allowableValues = {"open", "poll", "running", "renew", "fail", "finish", "retry-finish", "stop"})
            String action, UUID grantId, String gpu, String model, long vram,
            String digest, UUID leaseId, long token, byte[] result, String sha256, String driver, String runtime,
            String circle, boolean batch) { }

    @Operation(summary = "Exchange one signed, private DirectML trial message",
            description = "Sign HL2/trial/{node}/{epochMillis}/{lowercase SHA-256 of exact body} "
                    + "with the paired Ed25519 key. Base64url proof without padding. Maximum 32768 bytes.",
            requestBody = @RequestBody(required = true, content = @Content(mediaType = "application/json",
                    schema = @Schema(implementation = Packet.class))))
    @PostMapping(path = "/api/v1/presence/trial", consumes = "application/json")
    public ResponseEntity<HostedTrialService.Reply> exchange(@RequestHeader("X-HL-Node") UUID node,
            @RequestHeader("X-HL-Time") long time, @RequestHeader("X-HL-Proof") String proof,
            HttpServletRequest request) throws IOException {
        return exchange(node, time, proof, request.getInputStream().readNBytes(32769));
    }

    ResponseEntity<HostedTrialService.Reply> exchange(UUID node, long time, String proof, byte[] data) {
        if (data.length > 32768 || !trials.enabled()) {
            throw new LeaseExecutionDeniedException();
        }
        devices.authenticate(node, time, proof, "HL2/trial/" + node + "/" + time + "/"
                + VerifiedResultService.sha256(data));
        Packet packet;
        try {
            packet = JSON.readValue(data, Packet.class);
        } catch (IOException error) {
            throw new LeaseExecutionDeniedException();
        }
        var reply = trials.exchange(node, packet);
        return ResponseEntity.ok().cacheControl(CacheControl.noStore()).body(reply);
    }

    @ExceptionHandler({EnrollmentDeniedException.class, LeaseExecutionDeniedException.class})
    ResponseEntity<Void> denied() {
        return ResponseEntity.status(HttpStatus.FORBIDDEN).cacheControl(CacheControl.noStore()).build();
    }
}
