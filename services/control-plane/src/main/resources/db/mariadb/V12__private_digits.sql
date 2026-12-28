-- Zero means no dedicated memory was attested. Only this bounded classifier
-- may run on native devices. Keep legacy Intel and DirectML limits intact.
ALTER TABLE provider_gpus
    MODIFY execution_backend VARCHAR(24) NOT NULL DEFAULT 'cuda'
        CHECK (execution_backend IN ('cuda','windows_directml','native_digits')),
    DROP CONSTRAINT chk_gpu_dedicated_bytes,
    ADD CONSTRAINT chk_gpu_memory_v12 CHECK (
        (execution_backend='native_digits' AND vram_bytes=0) OR
        (execution_backend<>'native_digits' AND (vram_bytes>0 OR
        (vram_bytes=0 AND execution_backend='windows_directml' AND model='Intel(R) UHD Graphics 620'))));
ALTER TABLE workload_recipes
    MODIFY execution_backend VARCHAR(24) NOT NULL DEFAULT 'cuda'
        CHECK (execution_backend IN ('cuda','windows_directml','native_digits')),
    DROP CONSTRAINT chk_recipe_dedicated_bytes,
    ADD CONSTRAINT chk_recipe_memory_v12 CHECK (
        (execution_backend='native_digits' AND min_vram_bytes=0 AND name='native-digits-v1') OR
        (execution_backend<>'native_digits' AND (min_vram_bytes>0 OR
        (min_vram_bytes=0 AND execution_backend='windows_directml' AND name='windows-directml-uhd620-linear-v1-test'))));
INSERT INTO workload_recipes
    (id,name,image_repository,image_digest,execution_backend,max_runtime_seconds,min_vram_bytes,state,approved_at)
VALUES (UUID(),'native-digits-v1','builtin.hyperlooms/digits-v1',
    'sha256:ac0223c0ecb41cb47210915e915e15523e6fbc7e017a6151f8c6729a53c771b9','native_digits',180,0,'APPROVED',CURRENT_TIMESTAMP(6));
