package dev.hyperlooms.controlplane.provider;

public record GpuCapabilityReport(
        String gpuUuid,
        String model,
        long vramBytes,
        String driverVersion,
        String cudaVersion,
        String executionBackend,
        String runtimeVersion) {

    public GpuCapabilityReport(String gpuUuid, String model, long vramBytes,
            String driverVersion, String cudaVersion) {
        this(gpuUuid, model, vramBytes, driverVersion, cudaVersion, "cuda", "");
    }

    public GpuCapabilityReport {
        requireText(gpuUuid, 100, "gpuUuid");
        requireText(model, 200, "model");
        requireText(driverVersion, 100, "driverVersion");
        if (!"cuda".equals(executionBackend) && !"windows_directml".equals(executionBackend)) {
            throw new IllegalArgumentException("unsupported execution backend");
        }
        if ("cuda".equals(executionBackend)) {
            requireText(cudaVersion, 100, "cudaVersion");
        } else if (cudaVersion == null || !cudaVersion.isEmpty()) {
            throw new IllegalArgumentException("DirectML reports must not claim CUDA");
        }
        if (runtimeVersion == null || runtimeVersion.length() > 100
                || ("windows_directml".equals(executionBackend) && runtimeVersion.isBlank())) {
            throw new IllegalArgumentException("invalid runtimeVersion");
        }
        if ("cuda".equals(executionBackend) && !runtimeVersion.isEmpty()) {
            throw new IllegalArgumentException("CUDA runtimeVersion is reserved in protocol v1");
        }
        if (vramBytes <= 0) {
            throw new IllegalArgumentException("vramBytes must be positive");
        }
    }

    private static void requireText(String value, int maxLength, String field) {
        if (value == null || value.isBlank() || value.length() > maxLength) {
            throw new IllegalArgumentException(field + " must contain 1-" + maxLength + " characters");
        }
    }
}
