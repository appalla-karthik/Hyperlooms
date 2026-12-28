package dev.hyperlooms.controlplane.job;

import java.io.IOException;
import java.util.List;
import java.util.UUID;

import com.fasterxml.jackson.core.JsonParser;
import com.fasterxml.jackson.databind.DeserializationFeature;
import com.fasterxml.jackson.databind.JsonNode;
import com.fasterxml.jackson.databind.ObjectMapper;
import org.springframework.jdbc.core.JdbcTemplate;

/** Bounded CPU replay for the three known linear runners. This cannot attest hardware. */
final class LinearResultVerifier {
    private static final ObjectMapper JSON = new ObjectMapper()
            .enable(JsonParser.Feature.STRICT_DUPLICATE_DETECTION)
            .enable(DeserializationFeature.FAIL_ON_TRAILING_TOKENS);
    private static final List<String> IMAGES = List.of(
            "builtin.hyperlooms/windows-directml-linear-regression-v1",
            "builtin.hyperlooms/windows-directml-uhd620-linear-v1",
            "ghcr.io/appalla-karthik/hyperlooms-linear-regression-v1");

    private LinearResultVerifier() { }

    static void verify(JdbcTemplate jdbc, InputObjectStore store, UUID job, byte[] result) {
        record Source(String image, String prefix, String digest, long size, int files) { }
        var rows = jdbc.query("""
                SELECT r.image_repository, j.input_artifact_prefix, j.verified_input_manifest_sha256,
                       j.input_total_bytes, j.input_file_count
                FROM jobs j JOIN workload_recipes r ON r.id=j.recipe_id
                WHERE j.id=? AND j.verified_input_manifest_sha256=j.input_manifest_sha256
                """, (rs, row) -> new Source(rs.getString(1), rs.getString(2), rs.getString(3), rs.getLong(4),
                rs.getInt(5)), job);
        if (rows.size() != 1) throw new LeaseExecutionDeniedException();
        Source source = rows.get(0);
        boolean digits = DigitClassifier.IMAGE.equals(source.image());
        if (!digits && !IMAGES.contains(source.image())) return;
        if (source.files() != 1 || source.size() < 1 || source.size() > ScopedInputReadService.MAX_REQUEST_BYTES
                || source.prefix() == null || !source.prefix().matches("jobs/" + job + "/verified/[0-9a-f-]{36}/")) {
            throw new LeaseExecutionDeniedException();
        }
        try (var manifest = store.get(source.prefix() + "manifest.json");
             var request = store.get(source.prefix() + "files/request.json")) {
            var parsed = InputManifestV1.parse(manifest.readNBytes(InputManifestV1.MAX_BYTES + 1));
            byte[] input = request.readNBytes((int) source.size() + 1);
            try {
                if (input.length != source.size() || !parsed.matchesDeclaredDigest(source.digest())
                        || !parsed.files().equals(List.of(new InputManifestV1.Entry(
                                "request.json", source.size(), VerifiedResultService.sha256(input))))) {
                    throw new LeaseExecutionDeniedException();
                }
                if (digits) DigitClassifier.replay(input, result);
                else replay(input, result);
            } finally {
                java.util.Arrays.fill(input, (byte) 0);
            }
        } catch (IOException | InputObjectMissingException | IllegalArgumentException e) {
            throw new LeaseExecutionDeniedException();
        }
    }

    // The common validator has already checked result schema and backend.
    static void replay(byte[] input, byte[] output) {
        try {
            JsonNode request = JSON.readTree(input);
            JsonNode result = JSON.readTree(output);
            JsonNode rows = request.path("features"), targets = request.path("targets");
            int n = rows.size(), width = rows.path(0).size(), rounds = request.path("epochs").asInt();
            double rate = scalar(request.path("learningRate"));
            if (!request.isObject() || request.size() != 5 || !request.path("schemaVersion").isIntegralNumber()
                    || !request.path("schemaVersion").canConvertToInt() || request.path("schemaVersion").asInt()!=1
                    || !rows.isArray() || n < 2 || n > 256 || width < 1 || width > 64
                    || !targets.isArray() || targets.size()!=n || !request.path("epochs").isIntegralNumber()
                    || !request.path("epochs").canConvertToInt() || rounds < 1 || rounds > 100
                    || rate <= 0 || rate > 0.1 || result.path("epochs").asInt()!=rounds
                    || result.path("weights").size()!=width) throw new LeaseExecutionDeniedException();
            double[][] x = new double[n][width];
            double[] y = new double[n];
            for (int i=0; i<n; i++) {
                var row = rows.get(i);
                if (!row.isArray() || row.size()!=width) throw new LeaseExecutionDeniedException();
                for (int k=0; k<width; k++) x[i][k] = scalar(row.get(k));
                y[i] = scalar(targets.get(i));
            }
            double[] w = new double[width], gradient = new double[width];
            double bias = 0;
            for (int step=0; step<=rounds; step++) {
                java.util.Arrays.fill(gradient, 0);
                double error = 0, loss = 0;
                for (int i=0; i<n; i++) {
                    double residual = bias - y[i];
                    for (int k=0; k<width; k++) residual += x[i][k] * w[k];
                    error += residual;
                    loss += residual * residual;
                    for (int k=0; k<width; k++) gradient[k] += x[i][k] * residual;
                }
                if (!Double.isFinite(loss) || loss > Float.MAX_VALUE) throw new LeaseExecutionDeniedException();
                if (step == rounds) {
                    compare(result.path("meanSquaredError"), loss / n);
                    compare(result.path("bias"), bias);
                    for (int k=0; k<width; k++) compare(result.path("weights").path(k), w[k]);
                    return;
                }
                for (int k=0; k<width; k++) w[k] -= 2 * rate * gradient[k] / n;
                bias -= 2 * rate * error / n;
            }
        } catch (IOException e) {
            throw new LeaseExecutionDeniedException();
        }
    }

    private static double scalar(JsonNode node) {
        if (!node.isNumber() || !Double.isFinite(node.doubleValue()) || Math.abs(node.doubleValue()) > 1000) {
            throw new LeaseExecutionDeniedException();
        }
        return node.doubleValue();
    }

    private static void compare(JsonNode actual, double expected) {
        if (!actual.isNumber() || !Double.isFinite(actual.doubleValue()) || !Double.isFinite(expected)
                || Math.abs(actual.doubleValue()-expected) > 0.001 + Math.abs(expected) * 0.0001) {
            throw new LeaseExecutionDeniedException();
        }
    }
}
