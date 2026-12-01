ALTER TABLE jobs ADD COLUMN staging_cleaned_at TIMESTAMPTZ;

CREATE INDEX jobs_staging_cleanup_idx ON jobs (updated_at, id)
    WHERE staging_cleaned_at IS NULL
      AND state IN ('SUCCEEDED', 'FAILED', 'CANCELED', 'EXPIRED');
