package dev.hyperlooms.controlplane.job;

import java.io.IOException;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

/** Only the hosted dashboard sample is allowed on this shared-memory adapter. */
final class IntelTrial {
    private static final ObjectMapper JSON = new ObjectMapper()
            .enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS);
    static final String FIXED_INPUT = """
            {"schemaVersion":1,"features":[[1],[2],[3],[4]],"targets":[2,4,6,8],"epochs":20,"learningRate":0.01}
            """.strip();
    private static final JsonNode SAMPLE = parse(FIXED_INPUT.getBytes(java.nio.charset.StandardCharsets.UTF_8));

    private IntelTrial() { }

    static void checkInput(byte[] input) {
        if (!SAMPLE.equals(parse(input))) {
            throw new LeaseExecutionDeniedException();
        }
    }

    // The common result validator separately enforces the complete schema and content hash.
    static void checkResult(byte[] output) {
        var result = parse(output);
        var weights = result.path("weights");
        if (result.path("epochs").asInt() != 20 || weights.size() != 1
                || !close(weights.path(0), 1.758315) || !close(result.path("bias"), 0.558448)
                || !close(result.path("meanSquaredError"), 0.075109)) {
            throw new LeaseExecutionDeniedException();
        }
    }

    private static boolean close(JsonNode value, double expected) {
        return value.isNumber() && Math.abs(value.doubleValue() - expected) <= 0.001;
    }

    private static JsonNode parse(byte[] data) {
        try {
            return JSON.readTree(data);
        } catch (IOException ex) {
            throw new LeaseExecutionDeniedException();
        }
    }
}
