package dev.hyperlooms.controlplane.job;

import java.io.IOException;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

/** Public linear samples. The Intel runner remains restricted to slope two. */
final class IntelTrial {
    private static final ObjectMapper JSON = new ObjectMapper()
            .enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS);
    static final String FIXED_INPUT = """
            {"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[2,4,6,8],"epochs":20,"learningRate":0.01}
            """.strip();

    private IntelTrial() { }

    static void checkInput(byte[] input) {
        checkInput(input, 2);
    }

    static byte[] sample(int part) {
        if (part < 1 || part > 4) throw new LeaseExecutionDeniedException();
        return FIXED_INPUT.replace("[2,4,6,8]", String.format(java.util.Locale.ROOT, "[%d,%d,%d,%d]", part, 2*part, 3*part, 4*part))
                .getBytes(java.nio.charset.StandardCharsets.UTF_8);
    }

    static void checkInput(byte[] input, int part) {
        if (!parse(sample(part)).equals(parse(input))) {
            throw new LeaseExecutionDeniedException();
        }
    }

    // The common result validator separately enforces the complete schema and content hash.
    static void checkResult(byte[] output, int part) {
        if (part < 1 || part > 4) throw new LeaseExecutionDeniedException();
        LinearResultVerifier.replay(sample(part), output);
    }

    private static JsonNode parse(byte[] data) {
        try {
            return JSON.readTree(data);
        } catch (IOException ex) {
            throw new LeaseExecutionDeniedException();
        }
    }
}
