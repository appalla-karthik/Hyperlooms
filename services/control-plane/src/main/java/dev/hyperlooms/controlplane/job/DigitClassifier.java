package dev.hyperlooms.controlplane.job;

import java.io.IOException;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;

/** Independent replay of a 5x7 monochrome nearest-prototype classifier. */
final class DigitClassifier {
    static final String IMAGE = "builtin.hyperlooms/digits-v1";
    static final String[] FONT = {
        "01110100011000110001100011000101110",
        "00100011000010000100001000010001110",
        "01110100010000100010001000100011111",
        "11110000010000101110000010000111110",
        "00010001100101010010111110001000010",
        "11111100001000011110000010000111110",
        "01110100001000011110100011000101110",
        "11111000010001000100010000100001000",
        "01110100011000101110100011000101110",
        "01110100011000101111000010000101110"
    };
    private static final ObjectMapper JSON = new ObjectMapper()
            .enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS);

    private DigitClassifier() { }

    static JsonNode images(byte[] data) {
        JsonNode input = parse(data);
        JsonNode images = input.path("images");
        if (!input.isObject() || input.size() != 1 || !images.isArray() || images.isEmpty() || images.size() > 64)
            throw new LeaseExecutionDeniedException();
        for (JsonNode image : images) {
            if (!image.isTextual() || !image.textValue().matches("[01]{35}"))
                throw new LeaseExecutionDeniedException();
        }
        return images;
    }

    static JsonNode labels(byte[] data) {
        JsonNode result = parse(data);
        JsonNode labels = result.path("predictions");
        if (result.size() != 2 || !"digits-v1".equals(result.path("model").textValue())
                || !labels.isArray() || labels.isEmpty() || labels.size() > 64)
            throw new LeaseExecutionDeniedException();
        for (JsonNode value : labels) {
            if (!value.isIntegralNumber() || !value.canConvertToInt() || value.intValue() < 0 || value.intValue() > 9)
                throw new LeaseExecutionDeniedException();
        }
        return labels;
    }

    static void replay(byte[] input, byte[] result) {
        var images = images(input);
        var predictions = labels(result);
        if (images.size() != predictions.size()) throw new LeaseExecutionDeniedException();
        for (int i = 0; i < images.size(); i++) {
            String sample = images.get(i).textValue();
            int best = 36;
            int label = -1;
            for (int digit = 0; digit < FONT.length; digit++) {
                int cost = 0;
                for (int pixel = 0; pixel < 35; pixel++) {
                    if (sample.charAt(pixel) != FONT[digit].charAt(pixel)) cost++;
                }
                if (cost < best) {
                    label = digit;
                    best = cost;
                }
            }
            if (predictions.get(i).intValue() != label) throw new LeaseExecutionDeniedException();
        }
    }

    private static JsonNode parse(byte[] data) {
        if (data == null || data.length == 0 || data.length > 4096) throw new LeaseExecutionDeniedException();
        try {
            return JSON.readTree(data);
        } catch (IOException e) {
            throw new LeaseExecutionDeniedException();
        }
    }
}
