-- Zero dedicated bytes is reserved for this integrated GPU and its fixed sample.
ALTER TABLE provider_gpus
    MODIFY COLUMN vram_bytes BIGINT NOT NULL,
    ADD CONSTRAINT chk_gpu_dedicated_bytes CHECK (
        vram_bytes > 0 OR (vram_bytes = 0 AND execution_backend = 'windows_directml'
        AND model = 'Intel(R) UHD Graphics 620'));

ALTER TABLE workload_recipes
    MODIFY COLUMN min_vram_bytes BIGINT NOT NULL,
    ADD CONSTRAINT chk_recipe_dedicated_bytes CHECK (
        min_vram_bytes > 0 OR (min_vram_bytes = 0 AND execution_backend = 'windows_directml'
        AND name = 'windows-directml-uhd620-linear-v1-test'));

INSERT INTO workload_recipes
    (id, name, image_repository, image_digest, execution_backend, max_runtime_seconds,
     min_vram_bytes, state, approved_at)
VALUES (UUID(), 'windows-directml-uhd620-linear-v1-test',
        'builtin.hyperlooms/windows-directml-uhd620-linear-v1',
        'sha256:874011834f4b8cf5e6d758bae4b433aeb16a84d7d996d7f63c4ebb126172e573',
        'windows_directml', 180, 0, 'APPROVED', CURRENT_TIMESTAMP(6));
