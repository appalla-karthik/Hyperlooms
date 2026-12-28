# Hyperlooms · From a shared laptop to a global GPU network

**Product and delivery plan · 21 December 2026**

Baseline reviewed at `8a6aee5`. The milestones below are proposals. The
[engineering roadmap](roadmap.md) defines the evidence required for release.

**Read by decision**

[Registration and approval](#3-check-first-register-once-share-by-choice) ·
[Provider, requester and operator views](#4-three-views-of-the-same-network) ·
[Live network](#5-what-the-live-network-should-feel-like) ·
[Matching](#6-how-matching-should-work) ·
[Build order](#7-build-sequence-and-release-tests) ·
[Pilot test](#the-first-live-acceptance-run) ·
[Credits and earnings](#contribution-credits-and-possible-earnings)

## 1. The outcome we are building for

**A student with an ordinary laptop should be able to finish a useful AI task
on a GPU contributed by someone else, without arranging access to that person's
PC. The contributor should be able to earn compute for their own next project
and take their machine back whenever they need it.**

Start with one university AI club or open-source team. A member selects a task,
sees the input requirements, expected wait and sharing rules, and gets a usable
result. A second member contributes an idle machine after class. Neither needs
to administer a server, exchange device credentials or coordinate a time to meet.

The [original vision](vision.md) gives us four product decisions to preserve.

| Pillar | What a member should experience | What we must demonstrate |
|---|---|---|
| Compute Circles | “I know which community can use my machine.” | Membership, reservations and recipe rules apply to every assignment. |
| Workload recipes | “I can ask for an outcome and understand the result.” | Each version defines inputs, hardware, limits, isolation, outputs and how to check them. |
| Compute Passport | “I can see how this machine has actually performed.” | History includes sample size, failures, interruptions and verification outcomes. |
| Reciprocal credits | “Contributing today helps me run my own work tomorrow.” | Accepted, measured work produces one auditable credit entry that can be spent inside the network. |

**Primary measure:** weekly distinct members who download a validated result
from another member's GPU for a useful recipe. Exclude demos, self-tests, retries
and duplicate downloads. Track successful contribution by distinct providers
alongside it. A globe full of connected PCs is valuable only if members can finish work.

## 2. What we have actually proved

| Evidence | Boundary |
|---|---|
| [Hosted Intel trial](../development/hosted-windows-job.md#intel-uhd-620-trial) | A paired Windows laptop ran one four-row, 20-epoch DirectML sample. The downloaded numbers agreed with an independent calculation. This says nothing about throughput, private data protection or an unknown provider's honesty. |
| [Agent 0.9.0](provider-installation-flow.md#automatic-windows-runtime) | A Windows test installed and reused private Python and DirectML with a simulated adapter and no Python on PATH. Repeat the fresh install on a physical supported GPU before calling that path qualified. |
| [Hosted setup](../development/render-core-mariadb.md) | Next.js, Keycloak, Spring Boot, signed outbound HTTPS and MariaDB support private trials. The operator configures one exact node/GPU combination. Both requester and node belong to the same owner. |
| [Production qualification track](../development/phase-one-verification.md) | Linux amd64, NVIDIA, signed containers, PostgreSQL leases, mTLS and object storage remain subject to separate physical execution and recovery tests. The Windows result does not close them. |

### Why an online machine can say “GPU not reported”

Today, pairing and a recent authenticated heartbeat can make a PC visible to
its owner. [JobPlacement](../../services/control-plane/src/main/java/dev/hyperlooms/controlplane/job/JobPlacement.java)
checks the configured device. [HostedTrialService](../../services/control-plane/src/main/java/dev/hyperlooms/controlplane/job/HostedTrialService.java)
records GPU details when the approved one-job session opens. A passing local
test alone does not populate that remote record. Pairing again can change the
node ID and invalidate the configured combination.

**First engineering change:** accept an authenticated hardware report before
review or sharing. The operator needs to see evidence before deciding.

## 3. Check first, register once, share by choice

Keep **Private Compute** for personal machines, labs and trusted teams. Preserve
existing private pairing. Build the **Shared Network** through invitation-only
Circles first. Later, eligible providers may opt into a wider community or global
pool. No private device, dataset or failed job moves to a wider scope by default.

| Action | Who decides | Result |
|---|---|---|
| Sign in | Provider, in their own account | Sign-in alone creates no machine. |
| Check this GPU | Agent runs a local test | Show “Check passed” for a matching adapter or offer local diagnostics. A missing, failed or stale check blocks registration. |
| Register this PC | Provider confirms in the browser, server validates the signed report | Only after a successful check may the service create a provider-owned machine. It appears in **My machines** with sharing off. Existing private pairing stays separate. |
| Request to join a Circle | Provider chooses a Circle they belong to | A passing report and membership create a review request. The Circle reviewer can see it. Other requesters cannot schedule it. |
| Approve this GPU for this Circle | Designated operator during the pilot | The GPU enters the approved inventory. It can remain paused, offline or busy. Approval itself never turns on sharing. |
| Allow one job or start sharing | Provider on the PC | A bounded permission becomes active. Only eligible requests in the selected scope can use it. |
| Assign a job | Scheduler and the agent's final local policy check | Reserve one eligible GPU for one attempt. Show **Busy**. Consume a one-job permission once. |
| Pause, stop or revoke | Provider can stop locally. Operator can suspend or revoke access. | Block new assignments, prevent stale completions and show what happened to active work. No operator can turn sharing back on remotely. |

### Why review exists, and when it disappears

The local check answers “Can this adapter run this test?” A Circle's decision
answers “May this device run these recipes for these members?” A device signature
identifies the reporting key. It cannot establish the truth of every hardware claim.

- **Private pilot.** The platform owner designates the first operator through a
  restricted account role. A reviewer checks membership, device identity, fresh
  test evidence, hardware limits, agent version and the exact permitted recipe.
  Record a reason and reviewer identity. Give a declined provider a fix and a
  resubmission path. Keep raw hardware identifiers out of member views.
- **Repeat runs.** Keep approval for the unchanged device, adapter, scope and
  policy. Do not ask a human for every job or every heartbeat. A stale heartbeat
  removes availability. A changed device key, GPU, incompatible runtime or
  materially changed policy requires fresh evidence. A suspension survives rechecks.
- **Automatic admission.** First compare automated decisions with human reviews
  without granting access. Once the supported configuration passes the safety
  and false-acceptance tests, let a Circle opt into automatic approval for known
  profiles. Check device binding, fresh test results, supported versions, duplicate
  claims, policy and prior revocations. Queue exceptions for an operator. Keep a
  switch to disable automatic admissions. A new provider can then register,
  qualify and start sharing in one visit without waiting for a human.

For the UI, store **ownership**, **online status**, **GPU qualification**,
**Circle approval**, **provider permission** and **current lease** separately.
Derive availability for the selected job. A GPU can be available for a sample
and ineligible for a larger model at the same time.

## 4. Three views of the same network

### Provider · My machines

The Windows launcher opens **Sign in with Hyperlooms** in the system browser.
Show the account, PC alias and requested access before confirmation. The agent
keeps a local device key. Existing users can keep private pairing, disconnect,
or switch workspaces explicitly. A new login must never silently transfer an
already paired device.

Show one clear next action per device. Examples include **Set up runtime**,
**Join Circle**, **Waiting for review**, **Allow one job** and **Stop now**.
Show which recipe is running, the local resource use, time left, activity and
eventual credit history. Give providers two distinct controls:

- **Pause after this job** blocks new work and lets the current attempt finish.
- **Stop now** terminates local work and withdraws permission. If offline, show
  that server reconciliation is pending until the lease expires or contact resumes.

Start with the existing one-job, 15-minute maximum. Later offer weekday and
overnight schedules with a time zone, idle-only or plugged-in operation, pause
while gaming, recipe restrictions, maximum job duration and cooling limits.
Expose a hard memory or temperature cap only where the agent can enforce it.
Shared system memory must never appear as dedicated VRAM. A minimum price
belongs only in a future paid mode.

### Requester · New workload

Choose an outcome, then a scope. Show a sample input, supported format, data
visibility, expected output, compatible hardware, estimated queue and run time,
and eventually a maximum credit spend. Omit estimates until there is evidence.

Default to **Auto-match**. Offer **Choose a machine** only within an authorized
scope. Make a pinned choice explicit. If the PC leaves, wait or ask the requester
to change the choice. Never silently send its inputs elsewhere.

Show queue reasons such as “Two eligible GPUs are busy”, “Sharing window too
short” and “This recipe needs 12 GiB dedicated VRAM”. Show progress only when
reported. Keep attempt history, cancellation, checks, charges and downloads together.

### Operator · Device approvals

Show pending requests, the prior decision, report changes, supported recipes,
recent test evidence and conflicts. Offer **Approve**, **Request re-test**,
**Decline**, **Suspend** and **Revoke** with reasons and an audit trail.
Scope decisions to the operator's Circle. Keep platform-wide emergency suspension
separate. Check authorization on the server for every action, including direct API calls.

## 5. What the live network should feel like

Use the energy of a live game lobby. Give people something real to watch, a
reason to contribute and a clear way to run a workload. Keep the current
Hyperlooms wordmark, dark surfaces and restrained orange motion.

| Surface | Show | Keep private |
|---|---|---|
| **Explore Network** | Public aggregate capacity, active jobs, recent completions, broad regions, recipe trends and contributed GPU hours | Personal identities, precise locations, IPs, raw device IDs and low-count regions that could identify a participant |
| **Live pool** | Circle-authorized aliases, backend, usable memory, availability, compatibility reason, history and last refresh | Other Circles' inventory and unapproved reports |
| **Live activity** | Opted-in, delayed events such as “A training job finished” and “Capacity added” | Input names, prompts, logs, exact endpoints, job IDs and private outputs |
| **Compute Passport** | Sample size, reliability period, comparable benchmarks, interruptions, validation history and last successful run | Private diagnostics, credentials, moderation notes and requester data |
| **Community** | Voluntary team pages, club challenges, donated hours and contribution milestones | Forced public profiles and rankings based solely on hardware cost |

Build the live list first. Read authorized snapshots and incremental events with
a cursor, deduplicate reconnects and show **Last updated**. A sleeping API makes
the view stale. It does not mean every GPU went offline. Add a reduced-motion
globe once there is enough consented regional activity. Draw aggregate regional
flows, suppress sparse groups and provide a list equivalent on mobile. An empty
network should offer a sample and a provider invitation. Never seed live metrics with demo traffic.

## 6. How matching should work

1. **Filter first.** Require an authorized scope, current membership, approved
   recipe digest, compatible runtime, sufficient verified capacity, fresh
   authenticated presence, active provider permission, a long enough window,
   no suspension and no conflicting lease. Respect the requester's budget and
   data policy when those features exist. No score overrides these checks.
2. **Rank eligible machines.** Begin with fair rotation. As history grows, use
   measured performance for the same recipe, expected transfer time, reliability,
   queue delay and cost. Reserve some low-risk trials for qualified newcomers.
3. **Reserve atomically.** In one transaction, recheck eligibility, reserve the
   one-job grant, claim the attempt and acquire an exclusive lease with a fresh
   fencing token. Two users racing for the last slot must produce one winner.
4. **Execute within policy.** The agent checks local permission again before
   starting. Renew only while the assignment remains valid. A failed renewal
   stops the local runner. An expired lease blocks late writes even if a process
   is still finishing.
5. **Validate and return.** Check input and output digests, schema, ownership,
   current attempt and recipe-specific correctness evidence. Reject invalid
   results. Show exactly which checks passed. A matching checksum alone proves
   neither honest computation nor physical GPU usage.
6. **Recover deliberately.** Retry only eligible, repeatable workloads within
   their original scope, remaining budget and attempt limit. Require a valid new
   grant. Resume only from a verified, compatible checkpoint. Keep canceled
   jobs terminal and reconcile late or duplicate submissions without extra credit.

**Example.** For an Intel sample, an available UHD 620 with 48 accepted runs
out of 49 may be a stronger choice than a new one with 3 out of 3. Show both
counts and their time window. For a CUDA recipe requiring 12 GiB of dedicated
VRAM, neither Intel machine qualifies. No amount of reputation changes that.

The Passport should separate availability from successful completion. Track
provider-attributable failures, platform outages, invalid requester inputs,
voluntary cancellations and failed output checks independently. Publish the
denominator and time window. Treat sparse history as **New**. Do not penalize a
provider for pausing before accepting a job. Maintain an appeal and correction log.

## 7. Build sequence and release tests

These version labels organize proposed increments. [Phases 1–5](roadmap.md)
remain engineering and safety gates. A hosted preview can advance independently
without claiming that a production gate passed.

| Increment | Deliverable | Evidence required to move on |
|---|---|---|
| **0.9 follow-up** | Finish the physical automatic setup check. | Fresh Windows x64 test on an actual supported GPU. Install, restart, reuse, test the adapter, run the known sample and compare results. Check that existing Python and editor settings stay unchanged. |
| **0.10 · Provider identity** | Browser sign-in, mandatory GPU check, provider-owned registration, hardware report, personal inventory and device revocation. | Two accounts register independently. Repeated registration is idempotent. Unsupported PCs stay local. Expired, replayed or mismatched sign-in attempts fail. |
| **0.11 · Approval without redeploy** | Minimal Circle membership, reviewer role, evidence snapshots, persistent policy decisions, audit and local one-job permission. | An operator approves two different devices without touching Render. Approval survives an API restart. A report change invalidates stale approval. A normal member cannot approve. Approved but paused machines receive no work. |
| **0.12 · Shared allocation** | Circle-scoped jobs, automatic matching, optional pinning, truthful availability and queue reasons. | Two distinct accounts complete one public-data sample inside a trusted Circle. Race two requests for one device, then test two eligible providers. No private job falls into the shared queue. |
| **0.13 · Reliability** | Pause, drain, emergency stop, interruption recovery, bounded retry, Passport evidence and decision explanations. | Disconnect a busy provider, submit its late result, restart the API and replay completion. Only one result wins. Stop and revoke block further work. Show stale data correctly during an outage. |
| **0.14 · Network experience** | Member lobby, activity feed, useful filters, aggregate metrics and a privacy-reviewed Explore view. | Cross-account and cross-Circle visibility tests pass. No private identifiers in public responses. Counts reconcile after reconnect. Empty, idle and unavailable states remain distinct. |
| **0.15 · Qualified workloads** | Complete production host qualification, signed delivery, isolation, retention, verification and one useful recipe beyond the sample. | Repeat an approved Linux NVIDIA job on real hardware, test access boundaries, cleanup and recovery, then review the evidence against the threat model. No anonymous execution on the native Windows runner. |
| **0.16 · Circle batches** | Start one public experiment on 2–4 consenting PCs, retry missing work and download a combined report. | Run the [multi-PC checklist](../development/circle-pilot.md) across accounts. Stop a batch, lose a provider and independently check the ordered results. |
| **0.17 · Test credits** | Reserve one trial unit per part and transfer it only after verification. Show private account history. | Reconcile requester and provider accounts across retries, cancellation and restart. Confirm unused holds release and replay does not pay twice. Credits carry no cash value. |
| **1.0 invitation-only pilot** | One real Circle, useful batch work, reservations, contribution history, support and a closed-loop ledger. | Members independently contribute and consume work. Demonstrate fair scheduling, reconciliation, a restore drill, opt-out and incident handling. Publish pilot outcomes and unresolved risks before expanding. |
| **Expansion** | Automated admission for qualified profiles, more hardware, additional Circles, then a voluntary global pool. | Test each supported host/runtime matrix, moderation, fraud prevention, privacy, limits and operational recovery. Review exceptions and stop expansion when controls fail. |

### First implementation backlog

Deliver 0.10 and 0.11 in this order. The first release changes the agent,
API and dashboard together. Subsequent device approvals are data changes.

1. **Model ownership and scope.** Reuse the Keycloak identity, the existing
   [provider nodes and GPU records](../../services/control-plane/src/main/resources/db/mariadb/V1__control_plane.sql)
   and the agent's device identity. Keep account owner, requester, provider,
   Circle member and reviewer distinct. Bind ownership on the server. Never infer it
   from a name, email, a client-supplied role or the PC's hardware string.
2. **Create the registration flow.** The agent initiates a short-lived,
   single-use browser authorization bound to its device key. Show the owner and
   alias before confirmation. Support cancel, expiry, replay rejection,
   reinstallation, lost-device revocation and deliberate account switching.
   Keep login credentials in the browser and the device key on the PC.
3. **Report before approval.** Add a signed inventory report independent of
   the job session. Include a version, GPU identity, driver, runtime, memory
   type, recipe digest, check result and freshness evidence. Retain a reviewed
   snapshot and identify the fields that require requalification. A new heartbeat
   alone must not reset approval or erase a rejection.
4. **Store review decisions.** The existing
   [hardware review service](../../services/control-plane/src/main/java/dev/hyperlooms/controlplane/provider/ProviderHardwareReviewService.java)
   checks certificate-backed devices and the initial review table records
   approvals only. Adapt the evidence checks for hosted device keys. Add scoped
   membership, policy, decision history and revocation records through new
   migrations. Test both database profiles. Keep operator actions auditable.
5. **Replace the hosted device switch.** Separate the hosted execution enable
   flag from device eligibility. Replace `HYPERLOOMS_HOSTED_TRIAL_DEVICE` with
   the current scoped decision for each node and adapter. Keep a global emergency
   stop and lease expiry. Use the same checks for listing, opening a session,
   submitting, claiming, renewing and accepting a result. Missing or conflicting
   decisions must deny execution.
6. **Introduce explicit shared jobs.** Preserve the current owner equality
   check for private jobs. A Circle job needs an explicit Circle ID, authorized
   requester, provider membership and permission for the exact recipe. Keep the
   requester as result owner. A provider may see its own operational status,
   never another user's job history, tokens or unrestricted artifact links.
7. **Roll out safely.** Back up the database. Add the schema first, keep
   sharing disabled and compare old versus new decisions without scheduling.
   Reconfirm any existing exception against fresh evidence. Switch to the new
   policy only after denied cases pass. Drain outstanding grants before retiring
   the old setting. On failure, disable new claims, reconcile leases and retain
   audit history. Never fall back to a stale approval or auto-enroll paired PCs.

### The first live acceptance run

Use **A** as requester, **B** as provider and a designated reviewer. Add **C**
outside the Circle as a negative test. Use only consenting testers and the
existing fixed sample. Save redacted evidence in the verification record.

| Action | Expected observation |
|---|---|
| B signs in and tries to register before a successful GPU check. | Registration is blocked. No machine, GPU or approval request is created. |
| B passes a GPU check and registers. | B sees their machine. A cannot dispatch. No pairing code is exchanged with A. |
| B requests Circle access. The reviewer approves. | The decision persists. No Render changes. A sees zero available capacity while B is paused. |
| B allows one job. A selects the Circle and runs the sample. | Exactly one attempt owns the GPU. The UI explains the match. C cannot list, claim or download anything from this Circle. |
| A retrieves the JSON. | The [reference checker](../../scripts/check-directml-sample.py) passes. B returns to sharing off. The operator cannot initiate a second job without B's permission. |
| Repeat with a disconnection, revocation and a changed GPU report. | Stale results and approvals fail. The UI shows a reason and a safe next step. The existing private flow still works. |

## 8. From a demonstration to useful work

**First useful candidate:** batch image classification on a public, non-sensitive
dataset using a fixed, approved model. A member selects a sample set, previews
limits, runs the job and downloads a predictions CSV, label summary and model
version. Compare a reference subset and check missing, duplicated and malformed
rows. Measure transfer overhead and total time against a local baseline.
Retain the linear regression recipe as a diagnostic.

After that, consider batch embeddings, bounded fine-tuning with checkpoints
and other recipes chosen from pilot demand. Each recipe needs a pinned version,
input and output schemas, supported hardware, resource ceilings, data policy,
validation, cost estimate, interruption behavior and cleanup tests. Custom
datasets enter only after the corresponding data-handling checks pass.

### Safety and operations before wider access

- The current native Windows runner uses the signed-in user's privileges.
  Limit it to trusted testers and reviewed fixed inputs. A GPU check or a high
  Passport score cannot authorize arbitrary scripts or protect a private dataset.
- Qualify one whole GPU per attempt on the [Linux NVIDIA target](../decisions/ADR-005-linux-nvidia-first.md).
  Require signed agents and images, restricted execution, bounded resources,
  limited filesystem access, restricted network access and verified cleanup.
  Keep driver and runtime updates in the qualification matrix. Follow the
  [isolation strategy](../security/workload-isolation.md) and [threat model](../security/threat-model.md).
- Scope artifact credentials to an attempt, object and time window. Test
  wrong-owner access, deletion, retention, orphan cleanup and backup restoration.
  A host operator may observe plaintext during execution. Keep sensitive data
  out of untrusted pools unless a separate protection model is validated.
- Keep the existing GoDaddy and Render setup for bounded trials while it meets
  measured needs. Record cold starts, API errors, database pressure, transfer size
  and lease renewal failures. Test the [target deployment](../architecture/deployment-model.md)
  and a reversible migration before larger inputs or wider participation. No paid
  infrastructure change follows automatically from this plan.

### Contribution, credits and possible earnings

First record useful work and show a shadow statement. Compare actual completed
work for equivalent recipes. Do not reward idle heartbeats or self-reported
hardware. Once measurement is defensible, reserve an estimated maximum at
submission, settle once on acceptance, release unused reservations and make
disputes and corrections traceable through a balanced, append-only ledger.
Define member allowances and donated capacity so a student without a GPU can start.

Keep credits internal. Public prices, minimum provider rates, currency budgets
and payouts are a separate future decision after cost, abuse, dispute, tax,
privacy and payment reviews. Do not advertise earnings in the pilot.

### What “distributed” means at each stage

1. **One job, one GPU.** Find an eligible provider without introductions.
2. **Many jobs, many GPUs.** Run independent jobs concurrently with fair queues.
3. **One batch, many workers.** Partition independent inputs, retry only missing
   parts and merge verified outputs deterministically.
4. **One model across hosts.** Research synchronized training only after
   measuring bandwidth, latency, communication cost, recovery and speedup
   against one qualified machine. Do not add the VRAM of unrelated laptops
   together in the UI.

## 9. How we decide what to build next

At each milestone record the version, host matrix, test scope, outcome,
remaining risk and rollback procedure. Track time to first useful result,
queue wait, completion and retry rates, failure causes, provider stop latency,
accepted work per contributor and disputed credits. Break down by recipe and
hardware. Keep trials separate from member traffic.

Before adding a feature, ask which user outcome it improves, which of the
four pillars it serves, what trust boundary changes and what test would
demonstrate improvement. If those answers are missing, defer it.

**Next decision point:** prove that B can register and withdraw their own PC
and an operator can review two devices without a deployment. Then demonstrate
one scoped job from A to B. Only after those tests should we expand the pool.
