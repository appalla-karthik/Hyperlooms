-- Additive backend identity. Existing CUDA reports and approved recipes retain
-- their previous behavior; Windows DirectML cannot match a CUDA recipe.
ALTER TABLE provider_gpus
    ADD COLUMN execution_backend VARCHAR(24) NOT NULL DEFAULT 'cuda'
        CHECK (execution_backend IN ('cuda', 'windows_directml')),
    ADD COLUMN runtime_version VARCHAR(100) NOT NULL DEFAULT '';

ALTER TABLE workload_recipes
    ADD COLUMN execution_backend VARCHAR(24) NOT NULL DEFAULT 'cuda'
        CHECK (execution_backend IN ('cuda', 'windows_directml'));

ALTER TABLE lease_execution_commands
    ADD COLUMN execution_backend VARCHAR(24) NOT NULL DEFAULT 'cuda'
        CHECK (execution_backend IN ('cuda', 'windows_directml'));
