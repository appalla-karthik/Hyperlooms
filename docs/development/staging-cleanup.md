# Terminal-job staging cleanup

Requester uploads first land under `jobs/<job UUID>/staging/`. The verified snapshot
under `jobs/<job UUID>/verified/` and any result objects are separate. Once a job
reaches `SUCCEEDED`, `FAILED`, `CANCELED`, or `EXPIRED`, its staging copy is no
longer needed for execution. This worker removes only that staging prefix after
the job has remained terminal for the configured retention period.

The worker is **off by default**. To opt in, enable the requester API and set
`HYPERLOOMS_STAGING_CLEANUP_ENABLED=true`. The default retention is 168 hours;
`HYPERLOOMS_STAGING_CLEANUP_RETENTION_HOURS` accepts 24–8760 hours. Polling
defaults to one minute. Provision the control-plane S3 credential with list and
delete permission for `jobs/*/staging/*` only, in addition to its existing
read/write permissions. Keep the S3 bucket private.

Each poll examines at most four job batches of 64 keys. A PostgreSQL row lock
with `SKIP LOCKED` prevents concurrent instances from cleaning the same job.
Deletion is retryable: if S3 fails, the database marker remains unset and the
next poll sees the remaining keys. The marker is set only after a short final
listing finds fewer than 64 keys. The job row, verified snapshot, and results
are never removed by this worker. Review bucket lifecycle and audit retention
separately before enabling any policy for those other prefixes.

Do not enable this worker against a shared bucket until its IAM policy and
retention policy have been reviewed. A local integration test uses live
PostgreSQL and MinIO to verify the scoped adapter and retry behavior.
