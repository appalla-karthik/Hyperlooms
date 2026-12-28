-- Old grants are never promoted to the new capability.
ALTER TABLE hosted_trials ADD COLUMN batch_capable BOOLEAN NOT NULL DEFAULT FALSE;
CREATE INDEX circle_history_node_idx ON preview_allocations (node_id, provider, job_id);
CREATE INDEX circle_attempt_history_idx ON job_attempts (node_id, completed_at, job_id);

CREATE TABLE circle_batches (
    id UUID PRIMARY KEY,
    requester VARCHAR(200) NOT NULL REFERENCES preview_members(subject),
    request_id UUID NOT NULL,
    parts SMALLINT NOT NULL CHECK (parts BETWEEN 2 AND 4),
    created_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    stopped_at DATETIME(6) NULL,
    UNIQUE (requester, request_id),
    INDEX (requester, created_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

-- Each retry has a new signed grant and job. Previous assignments stay auditable.
CREATE TABLE circle_parts (
    job_id UUID PRIMARY KEY REFERENCES preview_allocations(job_id),
    batch_id UUID NOT NULL REFERENCES circle_batches(id),
    part_no SMALLINT NOT NULL CHECK (part_no BETWEEN 1 AND 4),
    attempt SMALLINT NOT NULL CHECK (attempt BETWEEN 1 AND 3),
    UNIQUE (batch_id, part_no, attempt)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE circle_retries (
    batch_id UUID NOT NULL REFERENCES circle_batches(id),
    request_id UUID NOT NULL,
    PRIMARY KEY (batch_id, request_id)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
