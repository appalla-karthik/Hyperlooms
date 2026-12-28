-- Sharing is forward-only. Leaving a Circle or withdrawing consent clears
-- the timestamp. Existing allocations are intentionally not backfilled.
ALTER TABLE preview_members ADD COLUMN activity_since DATETIME(6) NULL;
ALTER TABLE preview_allocations ADD COLUMN model VARCHAR(150) NULL;
CREATE INDEX circle_completed_window_idx ON jobs (state, updated_at);
