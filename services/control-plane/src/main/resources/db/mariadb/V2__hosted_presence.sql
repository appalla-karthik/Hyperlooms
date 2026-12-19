-- Dedicated device keys authorize presence only. They cannot authenticate a gRPC worker.
CREATE TABLE hosted_device_keys (
    node_id UUID PRIMARY KEY REFERENCES provider_nodes (id),
    public_key VARBINARY(44) NOT NULL UNIQUE,
    last_signed_ms BIGINT NOT NULL DEFAULT 0,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- Fixed Windows private test workload. Keep in sync with the embedded recipe.py.
INSERT INTO workload_recipes
    (id, name, image_repository, image_digest, execution_backend, max_runtime_seconds,
     min_vram_bytes, state, approved_at)
VALUES (UUID(), 'windows-directml-linear-regression-v1-test',
        'builtin.hyperlooms/windows-directml-linear-regression-v1',
        'sha256:d8f65e3e3fa22be74451f28805b1c1d3dca8ccfd157a96108849331f65f8a983',
        'windows_directml', 180, 1073741824, 'APPROVED', CURRENT_TIMESTAMP(6));
