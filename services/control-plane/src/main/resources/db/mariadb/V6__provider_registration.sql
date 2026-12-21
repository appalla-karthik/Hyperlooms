-- A browser login grants no device privileges. Only the key holder can finish.
CREATE TABLE provider_authorizations (
    challenge CHAR(64) PRIMARY KEY,
    owner_subject VARCHAR(200) NOT NULL,
    account_label VARCHAR(200) NOT NULL,
    expires_at DATETIME(6) NOT NULL,
    node_id UUID NULL REFERENCES provider_nodes(id),
    INDEX (expires_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- One active adapter per PC in the private preview Circle.
CREATE TABLE hosted_reviews (
    node_id UUID PRIMARY KEY REFERENCES hosted_device_keys(node_id),
    circle_id VARCHAR(32) NOT NULL DEFAULT 'preview' CHECK (circle_id = 'preview'),
    owner_subject VARCHAR(200) NOT NULL,
    gpu_uuid VARCHAR(100) NOT NULL,
    digest CHAR(71) NOT NULL,
    runtime_versions VARCHAR(150) NOT NULL,
    evidence CHAR(64) NOT NULL,
    report TEXT NOT NULL,
    checked_at DATETIME(6) NOT NULL,
    revision UUID NOT NULL UNIQUE,
    decision VARCHAR(16) NOT NULL CHECK (decision IN ('PENDING','APPROVED','REJECTED','SUSPENDED','REVOKED')),
    reason VARCHAR(200) NOT NULL DEFAULT '',
    INDEX (decision, checked_at),
    FOREIGN KEY (node_id, gpu_uuid) REFERENCES provider_gpus(node_id, gpu_uuid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE hosted_review_history (
    revision UUID PRIMARY KEY,
    node_id UUID NOT NULL REFERENCES provider_nodes(id),
    circle_id VARCHAR(32) NOT NULL,
    actor VARCHAR(200) NOT NULL,
    owner_subject VARCHAR(200) NOT NULL,
    decision VARCHAR(16) NOT NULL,
    reason VARCHAR(200) NOT NULL,
    evidence CHAR(64) NOT NULL,
    report TEXT NOT NULL,
    recorded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    INDEX (node_id, recorded_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
