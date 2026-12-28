# Hyperlooms 0.15–0.17 · private pilot

This is a development build. The earlier live Intel UHD 620 test was one
private job. The cross-account, sandboxed multi-PC run still needs physical
evidence. Use machines and participants you trust and public data only.

## What the three increments cover

| Increment | Working path | Limit |
| --- | --- | --- |
| 0.15 | [GPU rehearsal, runtime controls and input verification](qualified-workloads.md), matching, owner history and independent result replay | A matching answer cannot establish which machine did the work. |
| 0.16 | One public calibration experiment split into 2–4 independent training jobs. Each wave uses distinct PCs. | Each PC trains one line. This does not combine VRAM or synchronize a model across PCs. |
| 0.17 | Internal trial allowance, credit holds, verified transfers, history and release of unused holds | No currency, withdrawals, open marketplace or cash value. |

## Prepare a single test session

1. Back up the target core database, stop new offers and drain active jobs.
   Deploy the control plane first. Check Flyway V10 and V11 in a disposable
   environment before upgrading any hosted instance. V10 stores the signed
   capability, batch header, part attempts and replay keys. V11 adds the
   transfer journal. No change to the Keycloak database is required.
2. Update the Next.js site, then the Windows agents. The new agent includes
   a signed batch permission the older API cannot parse. Old agents remain
   eligible for the unchanged single sample on the upgraded API. No after-the-fact
   promotion of old offers is possible.
3. Use separate browser profiles for requester A and providers B and C. Admit
   all three to [Preview Circle](preview-circle.md) and have an operator approve
   each provider's exact GPU report. Account A can participate without a GPU.
   Keep another non-member account for the access checks.
4. Use two Windows x64 machines. At least one must have a supported Radeon RX.
   Intel UHD 620 can handle only part 2. A four-part test requires three Radeon
   PCs and one Intel or Radeon PC. Do not count the requester's own machines.
5. Extract the matching private Windows ZIP into a new folder. Check its SHA-256
   against the accompanying checksum. The local preview is unsigned. Stop the
   previous agent and open `hyperlooms-launcher.exe`. Confirm the displayed
   version, use **Compatibility → Set up automatically**, then run the local GPU
   check. Follow the [isolation checklist](circle-isolation.md) with sharing off.
6. For each provider choose **Allow one Circle sample** and confirm the one-use
   permission. Wait for each AppContainer check to finish. Each agent has up to
   15 minutes of consent. A batch needs at least 3 minutes remaining on each
   offer when selected. Local consent can end sooner.
7. On A open **Console → GPU lobby → Multi-GPU batches**. Choose **2 GPUs**.
   The capacity counts batch-capable offers with enough time and compatible
   hardware. It can differ from the lobby's total. No extra GPU environment
   variable or pairing code is needed.

## Expected results

Use fresh test members for the numeric examples.

| Check | Expected observation |
| --- | --- |
| A starts a two-part batch | Two jobs, two distinct machines, two credits held. A has six available. |
| A repeats the request after a lost response | Same batch ID and holds. Use **Retry same request**. |
| B completes one part | One hold converts into a debit for A and an equal credit for B. A still has six available. |
| C stops before pickup | Its hold returns. A has seven available. B's completed part stays credited. |
| A retries the missing part | Offer a new compatible GPU first. Only the missing part gets a new job. Up to three attempts per part. |
| Both parts verify | A has six available, the providers have earned two in total. Only A can download the combined report. |
| A stops another batch | Unfinished jobs are canceled or fenced until lease cleanup. Completed work remains credited. Stopped batches cannot be retried. |
| No capacity or insufficient credits | The whole new wave rolls back, including reservations and input staging. |
| A member leaves | Affected grants expire. Access is blocked. Rejoining never creates a new allowance or reopens an old grant. |
| Single sample or private job | No credit movement. Replaying a stored receipt never earns another credit. |

Each part fits `y = part number × x` on x values 1 through 4 with 20 training
rounds and a learning rate of 0.01. The combined JSON contains the batch ID,
fits sorted by part number, and the mean of their final training errors. The
same number of rows is used for each part. From the repository root, run

```powershell
python scripts/check-directml-sample.py --batch "C:\path\to\hyperlooms-<batch-id>.json"
```

Compare the ID with the dashboard. A two-part report should have an average
error near 0.04694. A successful calculation verifies numerical agreement,
not the identity of the hardware. Never accept this sample as proof of billable work.

## Matching and account rules

The single-run automatic selector prefers grants with at least 180 seconds
left. It lowers priority when over half of at least five completed Circle
executions in 30 days failed. Earlier offers break ties. Explicit pins and
filtered selections remain exact. Expired leases, lost nodes, voluntary stops
and queued cancellations do not count as execution failures. Availability
and reliability are different. The data cannot distinguish a driver failure
from every platform fault. Inspect the record before any moderation action.

The batch view's Compute Passport lists the signed-in owner's Circle history.
The existing Machines view covers all workloads. No public device ratings
or cross-account identity directory are created.

The development allowance is 8 units per active subject. A batch part costs
one test unit after verified acceptance. A hold is an outstanding part, and
the spendable balance is allowance + earned − spent − held. The account row
is locked during reservation. Each transfer has both accounts and one positive
unit. The job and batch-part uniqueness constraints prevent duplicate settlement.
The application only inserts transfers. A database administrator can still
modify records. A fraud review process, correction journal and meaningful
pricing remain prerequisites for anything of monetary value.

## API and evidence

All routes use the existing authenticated requester scopes. The browser uses
`/api/console/circle/work`. The Spring endpoint is
`/api/v1/circles/preview/work`.

- GET returns capacity, the member's balances, latest 12 transfers, latest
  12 batches and owner-only Circle history.
- GET with `batchId` retrieves a specific owned batch. Add `result=true` for
  the combined report once all parts succeed.
- POST accepts `START` with integer `parts` and a fresh UUID `requestId`,
  `RETRY` with `batchId` and a fresh UUID `requestId`, or `STOP` with `batchId`.
  Repeat the same request ID after a transport error. A 409 means refresh
  availability or check batch state. A 422 means insufficient test credits.

Record agent build, GPU model, driver, observed timestamps, batch ID, ordered
fit count, final credit deltas, cancellation behavior and cleanup outcome.
Keep account labels, local keys, tokens and input files out of shared logs.
Repeat the [Linux NVIDIA rehearsal](qualified-workloads.md) separately.
No simulated provider or local database test replaces it.
