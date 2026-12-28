package dev.hyperlooms.controlplane.job;

import java.nio.charset.StandardCharsets;
import org.junit.jupiter.api.Test;
import static org.assertj.core.api.Assertions.assertThatThrownBy;

class LinearResultVerifierTest {
    private static final String DATA = """
            {"schemaVersion":1,"features":[[1,0],[0,1]],"targets":[1,2],"epochs":1,"learningRate":0.1}
            """;
    private static final String RESULT = """
            {"schemaVersion":1,"device":"cuda","epochs":1,"weights":[0.1,0.2],"bias":0.3,"meanSquaredError":1.305}
            """;

    private static void check(String inputs, String result) {
        LinearResultVerifier.replay(inputs.getBytes(StandardCharsets.UTF_8),result.getBytes(StandardCharsets.UTF_8));
    }

    @Test
    void verifiesAllDimensionsAndFinalLoss() {
        check(DATA,RESULT);
        for (String wrong : new String[]{RESULT.replace("0.1,0.2","0.1,0.3"), RESULT.replace("0.1,0.2","0.1"),
                RESULT.replace("1.305","1.1"), RESULT.replace("0.3","0.4"), RESULT.replace("epochs\":1","epochs\":2")}) {
            assertThatThrownBy(() -> check(DATA,wrong)).isInstanceOf(LeaseExecutionDeniedException.class);
        }
    }

    @Test
    void malformedInputsAndWrongSampleFailClosed() {
        for (String wrong : new String[]{DATA.replace("1,0","1"), DATA.replace("1,0","true,0"),
                DATA.replace("1,0","1001,0"), DATA.replace("0.1}","0.1,\"learningRate\":0.1}"),
                DATA.replace("1,2","2,1"), DATA + "{}"}) {
            assertThatThrownBy(() -> check(wrong,RESULT)).isInstanceOf(LeaseExecutionDeniedException.class);
        }
    }
}
