package dev.hyperlooms.controlplane.job;

import java.nio.charset.StandardCharsets;

import org.junit.jupiter.api.Test;

import static org.assertj.core.api.Assertions.assertThat;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class DigitClassifierTest {
    @Test
    void pinsTheSameModelAndRejectsAmbiguousOrOversizedData() {
        String manifest = "hyperlooms/digits-v1/nearest-centroid/hamming/lowest-index/1-64\n"
                + String.join("\n", DigitClassifier.FONT);
        assertThat("sha256:" + VerifiedResultService.sha256(manifest.getBytes(StandardCharsets.US_ASCII)))
                .isEqualTo(JobPlacement.DIGITS_DIGEST);
        String image = "\"" + DigitClassifier.FONT[3] + "\"";
        for (String invalid : new String[]{"{}", "{\"images\":[]}", "{\"images\":[\"001\"]}",
                "{\"images\":[" + image + "],\"extra\":true}",
                "{\"images\":[" + (image + ",").repeat(64) + image + "]}",
                "{\"images\":[],\"images\":[" + image + "]}"}) {
            assertThatThrownBy(() -> DigitClassifier.images(invalid.getBytes(StandardCharsets.UTF_8)))
                    .isInstanceOf(LeaseExecutionDeniedException.class);
        }
    }
}
