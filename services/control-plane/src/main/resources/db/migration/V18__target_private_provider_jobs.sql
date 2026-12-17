-- NULL retains the shared queue for standard recipes. Never clear a private target on deletion.
ALTER TABLE jobs ADD COLUMN target_node_id UUID REFERENCES provider_nodes (id);
CREATE INDEX jobs_target_node_idx ON jobs (target_node_id) WHERE target_node_id IS NOT NULL;
