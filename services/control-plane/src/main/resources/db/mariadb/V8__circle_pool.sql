-- Read the live pool directly from provider grants. Private grants and old
-- deadlines should not require scanning the entire provider inventory.
CREATE INDEX hosted_trials_circle_deadline_idx ON hosted_trials (circle_id, deadline);
