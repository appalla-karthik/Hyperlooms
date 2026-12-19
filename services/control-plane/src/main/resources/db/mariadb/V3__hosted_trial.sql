-- A trusted Windows PC can opt into one job. The standard scheduler cannot use this grant.
CREATE TABLE hosted_trials (
    node_id UUID PRIMARY KEY REFERENCES hosted_device_keys (node_id),
    gpu_uuid VARCHAR(100) NOT NULL,
    grant_id UUID NOT NULL UNIQUE,
    deadline DATETIME(6) NOT NULL,
    poll_until DATETIME(6) NOT NULL,
    job_id UUID UNIQUE REFERENCES jobs (id),
    FOREIGN KEY (node_id, gpu_uuid) REFERENCES provider_gpus (node_id, gpu_uuid)
) ENGINE=InnoDB DEFAULT CHARSET=utf8mb4 COLLATE=utf8mb4_bin;
