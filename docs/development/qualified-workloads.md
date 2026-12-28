# GPU qualification and private inputs

The v0.15 development agent tests the approved linear regression recipe on
the selected GPU. Use public samples and trusted machines. A correct answer
does not attest the GPU, prove honest execution or grant operator approval.
The machine owner can inspect plaintext while the job runs.

## What counts as a pass

The agent trains on four rows, mapping 1 through 4 to twice their value.
Go computes a reference independently of PyTorch. The returned backend,
schema and epoch count must match. Weight, bias and mean squared error must
each be within 0.001 of the reference after 20 rounds. Unexpected or
duplicate fields fail the check.

### Windows x64 · Preview Circle

With sharing off, install the managed runtime through **Compatibility**.
From the folder containing the development agent, run

```powershell
.\hyperlooms-agent.exe circle-sandbox-check
```

The AppContainer worker checks the adapter and runs the reference job before
offering capacity. On pickup it checks the adapter again and validates the
assigned sample result. In a batch, Radeon RX can also run one of the other
three fixed slopes. The Windows Job Object limits the worker to
one process, 2 GiB and 50% CPU. A failed setup blocks the offer.

Follow the [Circle checklist](circle-isolation.md) for consent, cancellation
and cleanup. Test Intel UHD 620 and Radeon RX separately. Circle accepts
only the allowlisted public samples. The private **Allow one job** and LAN paths
still run outside this boundary.

### Linux amd64 · NVIDIA

Use a trusted test machine with NVIDIA Container Toolkit, Docker, Cosign
and a preloaded, approved image from
`ghcr.io/appalla-karthik/hyperlooms-linear-regression-v1`. Use its full
immutable digest. Leave `DOCKER_CONTEXT` unset and use the local
`unix:///var/run/docker.sock` socket. The agent never pulls the image.
The host needs access to signature verification services.

Run the host check, then substitute the exact NVIDIA UUID and approved
digest in the second command.

```sh
./hyperlooms-agent preflight
./hyperlooms-agent cuda-sandbox-check 'GPU-<uuid>' 'sha256:<64-lowercase-hex-digits>'
```

The second command runs a local rehearsal without creating a server lease.
Expect exit code zero and `referenceMatched` set to true. Record the agent
build, driver, GPU model and image digest. This check does not enroll the GPU.

For a leased job, signature verification, rehearsal and the real run share
one time budget bounded by the lease. The rehearsal uses a separate container
on the same GPU and digest, with a maximum of 90 seconds. Only the public
sample is mounted there. A failed signature, calculation or rehearsal cleanup
blocks the real run. The agent requests start authorization immediately
before starting the workload container.

Both containers run as an unprivileged user with no external network, a
read-only root, two CPUs, a memory limit, 256 processes, 64 MiB of temporary
space and a 1 MiB file size limit. The agent attempts container and workspace
removal on return, including cancellation. After a crash, check for leftover
managed containers and temporary directories before enabling more work.

## Private numeric input · Python SDK

Use an authenticated requester client and an operator-approved private CUDA
recipe in a test environment with intake, storage, scheduling and mTLS
execution enabled. These features remain opt-in. This example queues a job
and does not wait for its result.

```python
job = client.submit_linear(
    recipe_id,
    features=[[1], [2], [3], [4]],
    targets=[2, 4, 6, 8],
    idempotency_key="linear-rehearsal-001",
)
print(job["jobId"], job["state"])
```

Reuse the key only for a retry with identical inputs. The SDK takes one
in-memory snapshot of 2–256 rows with 1–64 numeric columns and one target
per row. Each value must be finite and within ±1000. Use 1–100 epochs and
a learning rate greater than zero and at most 0.1. Valid input can still
produce divergent training.

The provider transfer accepts one `request.json` up to 1 MiB. The server
checks authorization before each chunk. The agent checks the stream digest
and reconstructs the canonical manifest from the bytes. The file length and
manifest digest must match the staged command. The read stops at the earlier
of lease expiry or 30 seconds. Buffer clearing is best effort. Server-side
[staging cleanup](staging-cleanup.md) is separate and excludes verified
snapshots and results.

Before storing a result for a known linear recipe the core reads the verified
input again, checks its manifest and calculates the expected weights, bias and
final loss using an independent CPU implementation. A difference above
`0.001 + 0.0001 × abs(expected)` rejects the result. The agent's public
fixture check still uses the stricter absolute threshold. Large or unstable
learning rates can cause numerical divergence. This check adds CPU time and
one extra input read to each completion.

### Private cross-validation

The Python SDK can split a small public numeric dataset into independent
training folds. For example, predict a synthetic sensor reading and compare
the predictions against rows excluded from each training run.

```python
from hyperlooms_sdk import LinearStudy

study = LinearStudy(
    recipe_id, [[0.1], [0.2], [0.3], [0.4], [0.5], [0.6]],
    [1.1, 1.9, 3.0, 4.2, 4.9, 6.1], "sensor-001", folds=3, epochs=80,
)
jobs = study.submit(client)
print(jobs)
# After every job succeeds
print(study.score(client))
```

The study trains 2–4 models using the existing private recipe. Each fold
holds out every Nth row and must retain at least two training rows. The
requester scores the held-out rows locally in original order. Mean squared
error is weighted by row count. These splits assume independent observations.
Do not use them to evaluate a time series. Every row is sent in other folds.

Submission queues separate jobs. Reuse the same study and key after a
connection failure. Check `study.jobs` for confirmed IDs. Cancel each
outstanding job separately with `client.cancel(job_id)`. Reconstruct the same
ordered data, key and settings after a restart. Capacity determines actual
parallelism. This path uses no Circle grants, test credits or custom code.

## Before enabling a real pilot

1. Run the matching hardware check and record its result for each device.
2. In a controlled environment, verify an unapproved image or wrong sample
   cannot start requester work. Revoke access during transfer and verify
   no further authorized chunks or workload start.
3. Submit a public test matrix on the private path. Check the result belongs
   to that job, retry the same key and confirm no duplicate execution.
4. Cancel during execution, inspect cleanup, then test a restart. Rehearse
   Windows Circle separately with two accounts and explicit provider consent.
