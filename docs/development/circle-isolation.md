# Preview Circle isolation and stop checks

The Windows x64 development agent uses an experimental AppContainer for
one built-in Preview Circle sample per grant. Restrict testing to trusted participants
and public sample data. The provider console, device identity, local setup,
private **Allow one job** path and LAN path still run under the Windows user.

See [GPU qualification and private inputs](qualified-workloads.md) for the
v0.15 development checks, resource limits and separate Linux CUDA rehearsal.

## Local test before sharing

1. Stop any older agent. Use **Compatibility → Set up automatically** to install
   the managed runtime. Keep 2 GiB free on the temporary volume for staging,
   in addition to the installed runtime. A custom Python path cannot be used
   for Circle work.
2. With sharing off, run `.\hyperlooms-agent.exe circle-sandbox-check` from
   PowerShell in the application folder. This uses the built-in four-row
   sample, without pairing, advertising a GPU, accepting files or uploading a
   result. A successful check prints a DirectML result for 20 epochs. A failed
   check exits with code 1. Record the adapter, driver, agent version and error.
3. On supported hardware compare the result with the [sample checker](../../scripts/check-directml-sample.py).
   Repeat with Intel UHD 620 and a discrete Radeon RX before claiming either
   as qualified. A passing Windows process test alone cannot establish GPU support.

## Hosted rehearsal

Deploy the core with signed `stop` and `retry-finish` support first. No new schema is needed
beyond V7. Use the [two-account rehearsal](preview-circle.md) with the updated
provider. Older clients can still offer a native sample, so verify the agent
version directly before testing. The server has no remote proof of isolation.

- During preparation the agent continues sending presence heartbeats. The
  setup budget is at most nine minutes inside the original 15-minute grant.
  Preparation must never advertise the GPU. A
  failed AppContainer launch or failed in-container GPU check ends the grant.
- Test **Pause sharing** during setup and while waiting. The PC cancels
  preparation or withdraws the offer. If the agent already accepted the
  lease, **Pause after this job** lets only that job finish. The agent
  serializes pickup and pause. A reserved job whose reply arrives after
  pause cannot start. **Stop sharing** overrides draining.
- After pause, **Resume** only unlocks local controls. A new offer still
  requires explicit permission. The pause latch is in memory. Restarting
  the agent always starts with sharing off.
- Use **Stop sharing** while waiting, just after matching and during training.
  Verify that the worker exits and the PC stays paired. The requester should
  see the offer disappear or the matched job become canceled. An active lease
  remains occupied until the reconciler releases it.
- A stop is scoped to one grant. An old browser tab cannot stop a later grant.
  A result already committed before stop remains available. With the API
  unreachable the agent stops locally and reports missing confirmation.
  The API must expire stale offers and leases. Check job activity before retrying.
- **Stop agent** remains the fallback for disconnecting the whole agent.

### Interruptions and completion

The worker accepts the fixed sample once. Canceling staging interrupts
the copy between chunks. An authorization failure during renewal stops the
worker. The agent never retries execution or silently moves the job.

If a result upload loses its reply, the agent can make two more signed
attempts after 250 and 500 ms. Transport failures and HTTP 502, 503 or 504
qualify. An explicit denial or malformed success response ends the upload.
The core checks the current approved grant, lease, fencing token, job binding
and result digest. It can return a committed receipt or accept the bytes
under a still-live lease. A canceled or expired unfinished lease cannot
complete. The agent keeps no disk queue of results.

Withdrawal omits result bytes and has a separate four-second budget.
If the server is unreachable, check Job activity after reconnecting.
An expired attempt may show **Retry wait**. Check the provider and cancel
the old request before starting a fresh sample with new consent.

## Boundary and limits

The agent stages a temporary copy of its managed interpreter with read and
execute rights for a new package SID. The worker starts suspended in a Windows
Job Object. The agent verifies the package SID, AppContainer flag and empty
capability list before resuming. Only standard I/O handles are passed. The
agent performs signed network requests outside the worker. Each invocation
has one process, 2 GiB of job memory, 16 KiB of output and a wall-clock
deadline. The fixed input, GPU identity and embedded recipe digest are checked.
The agent removes the staged directory and temporary profile on normal exit.

AppContainer shares the host kernel and GPU driver. It can access resources
Windows exposes to packaged applications. There is no confidential computing,
malicious-host protection, general code execution, hard GPU quota or secure
erasure guarantee. An abrupt host crash can leave temporary files. Do not
submit secrets, personal data, custom scripts or models. The agent never
falls back to a native worker for a Circle grant.

## Automated checks

From `agents/provider`, run `go test ./...` on Windows x64. The process test
checks a private canary file, staging writes, environment inheritance,
child process creation, a connection to a host-only loopback listener,
cancellation, output bounds and cleanup. A host-side connection first
checks the listener. A denied or timed-out worker connection passes this
specific check. This does not establish isolation on every network.
Set `HYPERLOOMS_TEST_CIRCLE_PYTHON=1`
to also run the pinned Python startup and JSON pipe test in a disposable
directory. It downloads the interpreter only.

For the larger opt-in test, set `HYPERLOOMS_TEST_CIRCLE_IMPORTS=1` and run
`go test -count=1 -timeout 35m -run '^TestCircleManagedImports$' ./internal/windowsdirectml`.
It downloads the locked runtime into a temporary profile, stages it and
imports PyTorch, NumPy and torch-directml inside AppContainer. The test
uses a CPU tensor to check startup and never registers a GPU. Run the
physical GPU check separately.

The enrollment tests simulate the GPU and control plane. The API cancellation tests use the disposable
MariaDB configuration in `MariaDbPreviewIntegrationTest`.

## Development run on 22 December 2026

On a Windows x64 PC with Intel HD 520, the original two-minute staging
budget expired before the copy finished. A separate one-minute limit also
expired on a cold import. The first import now shares the overall setup
budget. In a clean retest, staging took 3 min 34 s, the first import took
24 s and the next import took 13 s. Both processes ran a CPU tensor check.
These timings are one observation and can vary with memory and disk load.
The local GPU command declined the unsupported adapter as expected.
Physical DirectML computation and a two-account hosted sample remain open.
