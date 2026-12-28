-- One immutable transfer represents equal debit and credit. No balance column.
-- Each accepted part may settle once across all of its attempts.
ALTER TABLE circle_parts ADD UNIQUE INDEX circle_part_identity (job_id, batch_id, part_no);
ALTER TABLE preview_allocations ADD UNIQUE INDEX circle_part_members (job_id, requester, provider);
CREATE TABLE circle_transfers (
    job_id UUID PRIMARY KEY,
    batch_id UUID NOT NULL,
    part_no SMALLINT NOT NULL,
    debit VARCHAR(200) NOT NULL,
    credit VARCHAR(200) NOT NULL,
    units SMALLINT NOT NULL DEFAULT 1 CHECK (units = 1),
    recorded_at DATETIME(6) NOT NULL DEFAULT CURRENT_TIMESTAMP(6),
    CHECK (debit <> credit),
    FOREIGN KEY (job_id, batch_id, part_no) REFERENCES circle_parts(job_id, batch_id, part_no),
    FOREIGN KEY (job_id, debit, credit) REFERENCES preview_allocations(job_id, requester, provider),
    UNIQUE (batch_id, part_no),
    INDEX (debit, recorded_at),
    INDEX (credit, recorded_at)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
