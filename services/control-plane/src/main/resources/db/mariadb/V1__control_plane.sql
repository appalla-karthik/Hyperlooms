-- MariaDB 10.11 baseline matching PostgreSQL V1-V18. Nullable slots enforce active-row uniqueness.
CREATE TABLE platform_metadata (
    metadata_key VARCHAR(100) PRIMARY KEY,
    metadata_value VARCHAR(500) NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

INSERT INTO platform_metadata (metadata_key, metadata_value)
VALUES ('schema_phase', 'foundation');

CREATE TABLE provider_nodes (
    id UUID PRIMARY KEY,
    owner_subject VARCHAR(200) NOT NULL,
    enrollment_state VARCHAR(20) NOT NULL DEFAULT 'PENDING'
        CHECK (enrollment_state IN ('PENDING', 'VERIFIED', 'REVOKED')),
    availability_state VARCHAR(20) NOT NULL DEFAULT 'OFFLINE'
        CHECK (availability_state IN ('OFFLINE', 'AVAILABLE', 'BUSY', 'DRAINING')),
    agent_version VARCHAR(100),
    protocol_version INTEGER CHECK (protocol_version > 0),
    last_seen_at DATETIME(6),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE provider_gpus (
    node_id UUID NOT NULL REFERENCES provider_nodes (id),
    gpu_uuid VARCHAR(100) NOT NULL,
    model VARCHAR(200) NOT NULL,
    vram_bytes BIGINT NOT NULL CHECK (vram_bytes > 0),
    driver_version VARCHAR(100) NOT NULL,
    cuda_version VARCHAR(100) NOT NULL,
    verification_state VARCHAR(20) NOT NULL DEFAULT 'REPORTED'
        CHECK (verification_state IN ('REPORTED', 'VERIFIED', 'REJECTED')),
    verified_at DATETIME(6),
    reported_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    PRIMARY KEY (node_id, gpu_uuid),
    CHECK ((verification_state = 'VERIFIED') = (verified_at IS NOT NULL))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE workload_recipes (
    id UUID PRIMARY KEY,
    name VARCHAR(150) NOT NULL UNIQUE,
    image_repository VARCHAR(500) NOT NULL,
    image_digest VARCHAR(71) NOT NULL
        CHECK (image_digest REGEXP '^sha256:[0-9a-f]{64}$'),
    max_runtime_seconds INTEGER NOT NULL CHECK (max_runtime_seconds BETWEEN 1 AND 86400),
    min_vram_bytes BIGINT NOT NULL CHECK (min_vram_bytes > 0),
    state VARCHAR(20) NOT NULL DEFAULT 'DRAFT'
        CHECK (state IN ('DRAFT', 'APPROVED', 'DISABLED')),
    approved_at DATETIME(6),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    CHECK (state != 'APPROVED' OR approved_at IS NOT NULL),
    CHECK (state != 'DRAFT' OR approved_at IS NULL)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE jobs (
    id UUID PRIMARY KEY,
    requester_subject VARCHAR(200) NOT NULL,
    recipe_id UUID NOT NULL REFERENCES workload_recipes (id),
    state VARCHAR(30) NOT NULL DEFAULT 'CREATED'
        CHECK (state IN (
            'CREATED', 'UPLOADING', 'QUEUED', 'LEASED', 'STARTING', 'RUNNING',
            'UPLOADING_RESULTS', 'RETRY_WAIT', 'SUCCEEDED', 'FAILED', 'CANCELED', 'EXPIRED'
        )),
    idempotency_key VARCHAR(200) NOT NULL,
    request_sha256 CHAR(64) NOT NULL CHECK (request_sha256 REGEXP '^[0-9a-f]{64}$'),
    input_artifact_prefix VARCHAR(1000) CHARACTER SET ascii COLLATE ascii_bin,
    result_artifact_prefix VARCHAR(1000),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    updated_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    UNIQUE (requester_subject, idempotency_key)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE INDEX jobs_queued_order_idx ON jobs (state, created_at, id);

CREATE TABLE job_attempts (
    id UUID PRIMARY KEY,
    job_id UUID NOT NULL REFERENCES jobs (id),
    attempt_number INTEGER NOT NULL CHECK (attempt_number > 0),
    node_id UUID NOT NULL REFERENCES provider_nodes (id),
    state VARCHAR(30) NOT NULL DEFAULT 'LEASED'
        CHECK (state IN (
            'LEASED', 'STARTING', 'RUNNING', 'UPLOADING_RESULTS',
            'SUCCEEDED', 'FAILED', 'LEASE_EXPIRED', 'NODE_LOST', 'CANCELED'
        )),
    failure_code VARCHAR(100),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    completed_at DATETIME(6),
    UNIQUE (job_id, attempt_number),
    UNIQUE (id, node_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

ALTER TABLE job_attempts
    ADD COLUMN active_slot TINYINT AS (IF(state IN ('LEASED', 'STARTING', 'RUNNING', 'UPLOADING_RESULTS'), 1, NULL)) PERSISTENT,
    ADD UNIQUE INDEX job_attempts_one_active_per_job_idx (job_id, active_slot);

CREATE SEQUENCE lease_fencing_token_seq START WITH 1 INCREMENT BY 1 NOCYCLE;

CREATE TABLE gpu_leases (
    id UUID PRIMARY KEY,
    attempt_id UUID NOT NULL UNIQUE,
    node_id UUID NOT NULL,
    gpu_uuid VARCHAR(100) NOT NULL,
    fencing_token BIGINT NOT NULL UNIQUE DEFAULT (NEXT VALUE FOR lease_fencing_token_seq),
    state VARCHAR(20) NOT NULL DEFAULT 'ISSUED'
        CHECK (state IN ('ISSUED', 'ACKNOWLEDGED', 'EXPIRED', 'REVOKED', 'COMPLETED')),
    issued_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    expires_at DATETIME(6) NOT NULL,
    acknowledged_at DATETIME(6),
    completed_at DATETIME(6),
    CHECK (expires_at > issued_at),
    FOREIGN KEY (attempt_id, node_id) REFERENCES job_attempts (id, node_id),
    FOREIGN KEY (node_id, gpu_uuid) REFERENCES provider_gpus (node_id, gpu_uuid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

ALTER TABLE gpu_leases
    ADD COLUMN active_slot TINYINT AS (IF(state IN ('ISSUED', 'ACKNOWLEDGED'), 1, NULL)) PERSISTENT,
    ADD UNIQUE INDEX gpu_leases_one_active_per_gpu_idx (node_id, gpu_uuid, active_slot);

CREATE INDEX gpu_leases_expiry_idx ON gpu_leases (expires_at);

CREATE TABLE outbox_events (
    id UUID PRIMARY KEY,
    event_key VARCHAR(200) NOT NULL UNIQUE,
    aggregate_type VARCHAR(80) NOT NULL,
    aggregate_id UUID NOT NULL,
    event_type VARCHAR(120) NOT NULL,
    payload JSON NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    available_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    lease_until DATETIME(6),
    delivered_at DATETIME(6),
    delivery_attempts INTEGER NOT NULL DEFAULT 0 CHECK (delivery_attempts >= 0)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE INDEX outbox_events_ready_idx ON outbox_events (available_at, created_at, id);

CREATE TABLE provider_enrollment_invites (
    id UUID PRIMARY KEY,
    owner_subject VARCHAR(200) NOT NULL,
    token_sha256 CHAR(64) NOT NULL UNIQUE
        CHECK (token_sha256 REGEXP '^[0-9a-f]{64}$'),
    expires_at DATETIME(6) NOT NULL,
    consumed_at DATETIME(6),
    node_id UUID UNIQUE REFERENCES provider_nodes (id),
    revoked_at DATETIME(6),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    CHECK (expires_at > created_at),
    CHECK ((consumed_at IS NULL) = (node_id IS NULL)),
    CHECK (revoked_at IS NULL OR consumed_at IS NULL)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE INDEX provider_enrollment_invites_expiry_idx
    ON provider_enrollment_invites (expires_at);

CREATE TABLE provider_certificates (
    id UUID PRIMARY KEY,
    node_id UUID NOT NULL REFERENCES provider_nodes (id),
    certificate_sha256 CHAR(64) NOT NULL UNIQUE
        CHECK (certificate_sha256 REGEXP '^[0-9a-f]{64}$'),
    not_after DATETIME(6) NOT NULL,
    activated_at DATETIME(6),
    revoked_at DATETIME(6),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    CHECK (not_after > created_at),
    CHECK (activated_at IS NULL OR activated_at >= created_at),
    CHECK (revoked_at IS NULL OR revoked_at >= created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;



-- One active certificate may coexist with one staged replacement. The old
-- certificate is revoked only when the replacement authenticates successfully.
ALTER TABLE provider_certificates
    ADD COLUMN active_slot TINYINT AS (IF(revoked_at IS NULL AND activated_at IS NOT NULL, 1, NULL)) PERSISTENT,
    ADD UNIQUE INDEX provider_certificates_one_active_per_node_idx (node_id, active_slot);

ALTER TABLE provider_certificates
    ADD COLUMN staged_slot TINYINT AS (IF(revoked_at IS NULL AND activated_at IS NULL, 1, NULL)) PERSISTENT,
    ADD UNIQUE INDEX provider_certificates_one_staged_per_node_idx (node_id, staged_slot);

-- Operator review evidence is immutable history. A later GPU report may revoke
-- the current VERIFIED state without erasing the review that produced it.
CREATE TABLE provider_gpu_reviews (
    id UUID PRIMARY KEY,
    node_id UUID NOT NULL,
    gpu_uuid VARCHAR(100) NOT NULL,
    report_sha256 CHAR(64) NOT NULL CHECK (report_sha256 REGEXP '^[0-9a-f]{64}$'),
    evidence_sha256 CHAR(64) NOT NULL CHECK (evidence_sha256 REGEXP '^[0-9a-f]{64}$'),
    reviewer_subject VARCHAR(200) NOT NULL CHECK (length(trim(reviewer_subject)) > 0),
    decision VARCHAR(20) NOT NULL CHECK (decision = 'APPROVED'),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    FOREIGN KEY (node_id, gpu_uuid) REFERENCES provider_gpus (node_id, gpu_uuid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE INDEX provider_gpu_reviews_gpu_order_idx
    ON provider_gpu_reviews (node_id, gpu_uuid, created_at DESC);

ALTER TABLE jobs
    ADD COLUMN request_version SMALLINT NOT NULL DEFAULT 0
        CHECK (request_version IN (0, 1)),
    ADD COLUMN input_manifest_sha256 CHAR(64)
        CHECK (input_manifest_sha256 REGEXP '^[0-9a-f]{64}$'),
    ADD CONSTRAINT jobs_v1_manifest_required
        CHECK ((request_version = 1) = (input_manifest_sha256 IS NOT NULL));

-- Version 0 marks pre-existing internal records and test fixtures only.
-- All new service submissions use version 1 and compute request_sha256 server-side.

ALTER TABLE jobs
    ADD COLUMN input_verified_at DATETIME(6),
    ADD COLUMN verified_input_manifest_sha256 CHAR(64)
        CHECK (verified_input_manifest_sha256 REGEXP '^[0-9a-f]{64}$'),
    ADD COLUMN input_file_count SMALLINT
        CHECK (input_file_count BETWEEN 0 AND 256),
    ADD COLUMN input_total_bytes BIGINT
        CHECK (input_total_bytes BETWEEN 0 AND 33554432),
    ADD CONSTRAINT jobs_v1_verified_input_complete CHECK (
        request_version = 0 OR (
            input_verified_at IS NULL
            AND verified_input_manifest_sha256 IS NULL
            AND input_artifact_prefix IS NULL
            AND input_file_count IS NULL
            AND input_total_bytes IS NULL
        ) OR (
            input_verified_at IS NOT NULL
            AND verified_input_manifest_sha256 IS NOT NULL
            AND verified_input_manifest_sha256 = input_manifest_sha256
            AND input_artifact_prefix IS NOT NULL
            AND input_artifact_prefix LIKE CONCAT('jobs/', id, '/verified/%')
            AND input_file_count IS NOT NULL
            AND input_total_bytes IS NOT NULL
        )
    ),
    ADD CONSTRAINT jobs_v1_queued_input_required CHECK (
        request_version = 0 OR state NOT IN (
            'QUEUED', 'LEASED', 'STARTING', 'RUNNING',
            'UPLOADING_RESULTS', 'RETRY_WAIT', 'SUCCEEDED'
        ) OR input_verified_at IS NOT NULL
    );

CREATE UNIQUE INDEX jobs_verified_input_prefix_idx ON jobs (input_artifact_prefix);

-- Prepared commands are internal durable snapshots, not delivery or execution.
CREATE TABLE lease_execution_commands (
    id UUID PRIMARY KEY,
    gpu_uuid VARCHAR(100) NOT NULL,
    lease_id UUID NOT NULL UNIQUE REFERENCES gpu_leases (id),
    node_id UUID NOT NULL REFERENCES provider_nodes (id),
    fencing_token BIGINT NOT NULL CHECK (fencing_token > 0),
    image_repository VARCHAR(500) NOT NULL,
    image_digest VARCHAR(71) NOT NULL
        CHECK (image_digest REGEXP '^sha256:[0-9a-f]{64}$'),
    max_runtime_seconds INTEGER NOT NULL
        CHECK (max_runtime_seconds BETWEEN 1 AND 86400),
    verified_input_prefix VARCHAR(1000) NOT NULL,
    input_manifest_sha256 CHAR(64) NOT NULL
        CHECK (input_manifest_sha256 REGEXP '^[0-9a-f]{64}$'),
    input_file_count SMALLINT NOT NULL CHECK (input_file_count BETWEEN 0 AND 256),
    input_total_bytes BIGINT NOT NULL CHECK (input_total_bytes BETWEEN 0 AND 33554432),
    prepared_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- A new lease/attempt is required to change any prepared command bytes.
CREATE TRIGGER lease_execution_commands_no_update
    BEFORE UPDATE ON lease_execution_commands
    FOR EACH ROW SIGNAL SQLSTATE '45000' SET MESSAGE_TEXT = 'prepared execution commands are immutable';

-- A staging receipt proves the authenticated agent durably stored a command.
-- It does not prove that an image ran or that artifacts were produced.
CREATE TABLE lease_execution_command_staging (
    command_id UUID PRIMARY KEY REFERENCES lease_execution_commands (id),
    lease_id UUID NOT NULL UNIQUE REFERENCES gpu_leases (id),
    node_id UUID NOT NULL REFERENCES provider_nodes (id),
    fencing_token BIGINT NOT NULL CHECK (fencing_token > 0),
    staged_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

ALTER TABLE gpu_leases ADD COLUMN execution_started_at DATETIME(6);
ALTER TABLE jobs ADD COLUMN stop_requested_at DATETIME(6);
ALTER TABLE jobs ADD COLUMN result_sha256 CHAR(64)
    CHECK (result_sha256 IS NULL OR result_sha256 REGEXP '^[0-9a-f]{64}$');
ALTER TABLE jobs ADD COLUMN result_size_bytes BIGINT
    CHECK (result_size_bytes IS NULL OR result_size_bytes BETWEEN 1 AND 1048576);
ALTER TABLE jobs ADD CONSTRAINT jobs_result_evidence_pair
    CHECK ((result_sha256 IS NULL) = (result_size_bytes IS NULL));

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

ALTER TABLE provider_nodes ADD COLUMN display_name VARCHAR(48);

-- Bounds the signed-in owner's recent pairing view and active-invite quota lookup.
CREATE INDEX provider_enrollment_invites_owner_created_idx
    ON provider_enrollment_invites (owner_subject, created_at DESC, id DESC);

ALTER TABLE jobs ADD COLUMN staging_cleaned_at DATETIME(6);

CREATE INDEX jobs_staging_cleanup_idx ON jobs (updated_at, id);

-- Only invites created by a pairing-enabled workspace authorize its signer.
ALTER TABLE provider_enrollment_invites
    ADD COLUMN pairing_server_sha256 CHAR(64),
    ADD COLUMN pairing_csr_sha256 CHAR(64),
    ADD COLUMN pairing_leaf_pem VARCHAR(4096),
    ADD CONSTRAINT pairing_material_complete CHECK (
        (pairing_csr_sha256 IS NULL AND pairing_leaf_pem IS NULL)
        OR (pairing_server_sha256 IS NOT NULL AND node_id = id AND node_id IS NOT NULL
            AND pairing_csr_sha256 IS NOT NULL AND pairing_leaf_pem IS NOT NULL)
    );

-- NULL retains the shared queue for standard recipes. Never clear a private target on deletion.
ALTER TABLE jobs ADD COLUMN target_node_id UUID REFERENCES provider_nodes (id);
CREATE INDEX jobs_target_node_idx ON jobs (target_node_id);

CREATE TABLE provider_invite_locks (
    owner_subject VARCHAR(200) PRIMARY KEY
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE private_objects (
    object_key VARBINARY(1024) PRIMARY KEY,
    content MEDIUMBLOB NOT NULL,
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
