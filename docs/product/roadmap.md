# Roadmap

Each phase closes when its acceptance checks pass.

**0.13 in development.** The first reliability work covers withdrawal of a
single offer, local execution cancellation and rejection of late results.
The [Windows Circle isolation experiment](../development/circle-isolation.md)
starts before expanding the network. Qualification on physical GPUs, pause
and drain, controlled retries and recovery evidence are still open.

## From private pairing to a shared pool

Use the [GPU network plan](network-plan.md) for product decisions and the
[implementation backlog](network-plan.md#first-implementation-backlog) for the next changes.
Version numbers mark preview increments. The engineering phases below still
require their own evidence.

**Demonstrated on 21 December 2026.** A workspace owner selected a trusted Windows
laptop, sent an approved job and downloaded a [checked Intel UHD 620 result](../development/hosted-windows-job.md#intel-uhd-620-trial).
The owner and provider exchanged a private pairing code. The operator approved
one node and adapter in the service configuration. The provider allowed one job.
This works across networks, but requires coordination for each new provider.

**Setup progress in 0.9.0-private.** The [Windows agent](provider-installation-flow.md#automatic-windows-runtime)
can provision its own Python and DirectML packages. A Windows integration test
with a simulated adapter and no Python on PATH installed, verified and reused
the runtime. The fresh-install GPU test on physical hardware remains open.

**Next checkpoint · 0.10–0.11.** A provider signs into their own account,
passes a GPU check and only then registers the PC with that evidence. A Circle operator
can review two devices without a redeploy. A registered PC can stay private,
and an approved GPU can stay paused. See the [decision rules](network-plan.md#why-review-exists-and-when-it-disappears).

| Step | What changes | Acceptance check |
|---|---|---|
| Simplify setup | Detect the adapter and offer a verified, isolated runtime on supported PCs. | A clean test PC passes a local check without manual Python setup. Sharing stays off. |
| Enroll providers | Providers sign in to their own accounts, pass the local GPU check, register a device and opt in to a circle. Operators review or revoke access without redeploying the API. | No passing check means no registration. A provider can withdraw access. A requester never receives a device key or needs to send a pairing code. |
| Match one job | A requester selects an approved recipe and a circle. The scheduler checks consent, recent contact, runtime, memory and free capacity before issuing a time-limited lease. | With two providers, only one eligible machine gets the job. If neither qualifies, the UI explains why the job is waiting. |
| Recover safely | Handle stopped agents, expired leases and cancellations. Retry only when the workload permits it. | Disconnect a worker mid-job. A stale lease cannot publish a second result or overwrite the accepted one. |
| Pilot with a trusted group | Enforce workload isolation, scoped data access, resource limits and audit records before expanding access. | A requester can retrieve only their own results. A provider can stop sharing. Tests cover misuse and unexpected failures. |

The first shared pool would distribute **independent jobs** across machines.
Training one model across multiple hosts needs separate coordination, networking
and recovery tests. Internal credits are planned for the Circle pilot. Open
enrollment and paid access require separate decisions.

## Phase 0 — Engineering foundation

Status: complete. The [verification record](../development/phase-zero-verification.md) links the live-stack and component CI evidence.

- approved product and architecture baseline;
- modular monorepo scaffolding;
- local PostgreSQL and S3-compatible storage;
- compilable Spring Boot, Go, and Next.js foundations;
- OpenAPI and health endpoints;
- CI quality gates and security documentation.

Exit criterion: a new developer can understand the system, start dependencies, build each component, and distinguish implemented behavior from planned behavior.

## Phase 1 — Single-node vertical slice

**In progress.** The Linux amd64 NVIDIA target uses PostgreSQL leases, certificate-bound gRPC delivery and S3-compatible storage. Its software and focused database checks have passed. The signed CUDA image still needs approval and testing on a qualified host. The private Windows AMD test uses the same lease and transfer protocol. Both still need a witnessed end-to-end run. The hosted Intel trial used HTTPS and MariaDB, so it leaves these gates open. See the [verification record](../development/phase-one-verification.md).

### Remaining Phase 1 subphases (exit gates, not dates)

1. **1A — Host qualification:** a read-only provider preflight, then a witnessed Linux amd64 NVIDIA Container Toolkit and restricted-container smoke on the actual provider host. The preflight alone cannot qualify execution. An original Jetson Nano was tested separately; its [operator-reported host, root-container, and restricted non-root CUDA smokes](../development/jetson-host-survey.md) establish an ARM64 diagnostic baseline. The restricted run verified a kernel result and exact container cleanup, but not the agent's lease-bound runtime, PyTorch, artifact exchange, or remote execution. This does not satisfy the amd64 exit gate or make Jetson schedulable.
2. **1B — Trusted provider:** production certificate issuance and operator authorization, verified hardware evidence, and an explicit, revocable `AVAILABLE` transition. A trusted local manual GPU review record now binds an unchanged report to an operator-supplied evidence digest, but there is no automated attestation, authenticated reviewer, evidence custody, or live host qualification. A GPU report or review must never grant availability by itself.
3. **1C — Requester intake:** the v1 request contract, Python manifest builder, strict Java parser, opt-in OIDC/JWT API, owner-scoped reads, bounded S3 staging, verified snapshot, and queue transition exist. The Next.js requester console now signs in through a server-side OIDC/BFF flow and submits, tracks, stops, and downloads through those APIs. An opt-in, bounded worker cleans only aged terminal-job staging prefixes; verified inputs and results are retained. Production identity, GPU-host testing and image approval, ingress/abuse controls, bucket policy, and verified/result artifact retention remain open. This is not yet a qualified end-to-end run.
4. **1D — Orchestration:** bounded default-off claims, fenced lease/command staging, and mTLS verified-input read are wired. The agent now persists an execution-attempt marker, requests fenced start/running transitions, and renews while Docker runs. An owner stop request immediately blocks renewal/result acceptance; reconciliation revokes the lease and marks the job canceled. The agent aborts Docker when renewal fails. This is cooperative stop, not proof of instantaneous remote termination. Do not enable claim polling for real users until the entire execution and recovery path is qualified.
5. **1E — Execution and evidence:** the default-off Linux amd64 worker invokes a digest-pinned, Cosign-verified image with one GPU, restricted Docker settings, bounded input/output, and cleanup. The private Windows test lane permits only its pinned, bounded DirectML recipe and is **not sandboxed**. Both paths use the agent's mTLS result upload; the server validates backend-specific schema, digest, create-once storage/readback, and fenced completion. Focused database-backed tests pass, but a full mTLS GPU run, real NVIDIA host evidence, Windows RX 6500M evidence, crash/restart behavior, and orphan artifact cleanup remain open. Schema/integrity checks do **not** prove an untrusted provider computed an honest answer.
6. **1F — Usable delivery:** the requester job console and an owner-scoped, authenticated-contact-based provider status panel are implemented. The [installer and first-run flow](provider-installation-flow.md), authenticated operator pages, observability/runbooks, and a reproducible one-provider/one-requester end-to-end acceptance run remain open.

Phase 1 closes only when all six gates have passing evidence. Software work can proceed while 1A awaits a real Linux NVIDIA host; do not label the system executable or public-ready based on mocked Docker or database tests.

- one provider registers verified capabilities;
- one supported PyTorch recipe is submitted;
- scheduler creates a durable attempt and time-bounded lease;
- agent executes the approved image on one exclusive GPU;
- logs and status are visible;
- result artifacts are uploaded and retrievable;
- restart and disconnect behavior are demonstrated.

## Phase 2 — Multi-node reliability

- compatibility-aware scheduling;
- multiple provider nodes;
- lease renewal, expiry, fencing, retry, and cancellation;
- checkpoint-aware recipes;
- agent upgrade compatibility;
- measurable scheduling and completion SLOs.

### Provider compatibility sequence

The first execution-qualified provider target remains **Linux x86-64 with a supported NVIDIA GPU**. After that one-node path passes on real hardware, qualify Jetson/ARM64, AMD GPU hosts, and Windows hosts as separate tracks with their own driver/runtime, image, isolation, packaging, and recovery evidence. A Ryzen CPU alone is not GPU eligibility; an AMD GPU host must be qualified by its actual GPU and software stack. None of these later tracks is currently supported or promised for Phase 1.

The [experimental Windows AMD/DirectML lane](../development/windows-remote-execution-plan.md) has backend-aware protocol, recipe matching, result validation, an explicit opt-in provider report, and a fixed lease-bound runner wired in software. Focused Go, Python, Java, and live-PostgreSQL tests pass; the RX 6500M local smoke and full remote execution have **not** been witnessed. It remains a private, non-sandboxed test lane, not public Windows support or a replacement for the Linux/NVIDIA Phase 1 qualification gate. Follow the [one-laptop rehearsal](../development/windows-directml-remote-test.md) before making any stronger claim.

## Phase 3 — Security and verification

- signed agents and images;
- hardened sandbox policies;
- restricted egress and short-lived artifact credentials;
- metering evidence, challenge workloads, and selected result verification;
- abuse controls, audit tooling, and security review.

## Phase 4 — Community product

- Compute Circles;
- reservation and policy rules;
- append-only double-entry credit ledger;
- Compute Passport;
- invitation-only real-user pilot.

## Phase 5 — Public-network readiness

- public provider onboarding;
- dispute and moderation workflows;
- legal, privacy, tax, and abuse-response readiness;
- tested backup, recovery, incident response, and on-call operations.
