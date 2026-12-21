-- A review allows a device to run. Membership and a signed, single-use offer allow sharing.
CREATE TABLE preview_members (
    subject VARCHAR(200) PRIMARY KEY,
    label VARCHAR(200) NOT NULL,
    revision UUID NOT NULL UNIQUE,
    status VARCHAR(12) NOT NULL CHECK (status IN ('PENDING', 'ACTIVE', 'REVOKED'))
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

CREATE TABLE preview_membership_history (
    revision UUID PRIMARY KEY,
    subject VARCHAR(200) NOT NULL REFERENCES preview_members(subject),
    actor VARCHAR(200) NOT NULL,
    status VARCHAR(12) NOT NULL,
    recorded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;

ALTER TABLE hosted_trials
    ADD COLUMN circle_id VARCHAR(32) NULL,
    ADD COLUMN offer_id UUID NULL UNIQUE,
    ADD COLUMN opened_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    ADD CONSTRAINT offer_scope CHECK ((circle_id IS NULL AND offer_id IS NULL)
        OR (circle_id IS NOT NULL AND circle_id = 'preview' AND offer_id IS NOT NULL));

CREATE TABLE preview_allocations (
    job_id UUID PRIMARY KEY REFERENCES jobs(id),
    offer_id UUID NOT NULL UNIQUE,
    node_id UUID NOT NULL REFERENCES provider_nodes(id),
    provider VARCHAR(200) NOT NULL REFERENCES preview_members(subject),
    requester VARCHAR(200) NOT NULL REFERENCES preview_members(subject),
    request_id UUID NOT NULL,
    pinned BOOLEAN NOT NULL,
    UNIQUE (requester, request_id),
    CHECK (provider <> requester)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
