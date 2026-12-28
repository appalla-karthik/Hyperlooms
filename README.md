![Hyperlooms — An AI job travels across a pixel-art skyline to a shared GPU and returns with a verified result.](docs/assets/night-shift.gif)

**Run AI jobs on GPUs shared by people you trust.**

With Hyperlooms, you can start an approved training job on a teammate’s PC, track its progress, and download the result from your browser. Your teammate decides when to share their GPU and can stop the job at any time.

> **Private preview · 21 December 2026** — A hosted job completed on a separate Windows laptop with Intel UHD Graphics 620. The dashboard showed **Succeeded** and returned a downloadable training result. The numbers matched an independent reference calculation. [See the run and verification steps](docs/development/hosted-windows-job.md#intel-uhd-620-trial).

## Provider registration in development

The [0.10–0.11 rollout guide](docs/development/provider-registration.md) explains how providers register after a successful GPU check, how an operator reviews signed reports from **Machines**, and how to revoke access. This requires a coordinated API, web and agent update. Private jobs remain owner-only.

[Preview Circle](docs/development/preview-circle.md) lets approved testers share one built-in calculation at a time. Requesters can select an offer or let the server compare the time left and recent runs. A live cross-account run is still pending.

The [0.15–0.17 development build](docs/development/circle-pilot.md) can split a public regression experiment across two to four PCs, verify each fit and return an ordered report. Members can inspect their own history and exchange internal test credits for accepted parts. Physical multi-PC verification is pending.

## What works today

1. **Connect a trusted PC.** The workspace owner generates a single-use pairing code. The Windows agent connects over outbound HTTPS. An online machine can still have sharing switched off.
2. **Set up the GPU.** In agent `0.9.0-private`, choose **Compatibility → Set up automatically**. On a supported Windows PC, the agent [installs its own Python and DirectML runtime](docs/product/provider-installation-flow.md#automatic-windows-runtime) and tests the GPU. Existing Python projects stay untouched.
3. **Approve one run.** The operator approves the exact node and GPU. The person sharing the PC then selects **Allow one job** for a window of up to 15 minutes.
4. **Submit and check the result.** The workspace owner chooses **Machines → Send job** and downloads the result from **Job activity**. The Intel trial runs one built-in, four-row PyTorch regression sample for 20 epochs.

The private Windows job runs under the local user. The development agent uses an [experimental Windows AppContainer](docs/development/circle-isolation.md) for built-in Preview Circle samples only. Use trusted machines and public sample data. The trial establishes a remote round trip for one sample. Public matching, arbitrary code uploads and training one model across several GPUs are outside this preview.

## Product direction

Read the [GPU network plan](docs/product/network-plan.md) for the provider experience, approval rules, shared scheduling, and the tests that will take us from private jobs to a community pilot.

The next goal is a shared pool inside a trusted **Compute Circle**, such as a university lab or an AI club. Providers would enroll their own machines and choose what to share. Requesters would submit a job to the circle without exchanging device codes with individual providers. The scheduler would match each job to one eligible, consenting machine. See the [roadmap and acceptance criteria](docs/product/roadmap.md#from-private-pairing-to-a-shared-pool).

The first production target is batch inference or fine-tuning on Linux NVIDIA hosts. Each job would use an approved, immutable image, an exclusive GPU lease and object storage for inputs and results. The control plane would coordinate scheduling and accounting. Later phases propose reciprocal compute credits and a **Compute Passport** recording each node's reliability and execution history.

The first release excludes arbitrary containers, public cash payouts, blockchain tokens, worldwide synchronous training, general Windows provider support, GPU time slicing and game streaming.

## Two execution paths

| Component | Hosted Windows trial | Phase 1 qualification target |
|---|---|---|
| Provider | Windows x64, Intel UHD 620 tested | Linux amd64, NVIDIA |
| Assignment | Owner selects a reviewed PC | Scheduler selects an eligible GPU |
| Agent connection | Signed requests over outbound HTTPS | Bidirectional gRPC over mTLS |
| Storage | MariaDB with bounded artifacts | PostgreSQL and S3-compatible storage |
| Runtime | Native PyTorch with DirectML | Restricted Docker container with CUDA |
| Evidence | One successful private sample | [Hardware and recovery checks still open](docs/development/phase-one-verification.md) |

### Phase 1 target architecture

```text
Next.js dashboard
      |
      | REST/JSON described by OpenAPI
      v
Spring Boot control plane ---- PostgreSQL
      |                         source of truth
      |
      | bidirectional gRPC over mTLS (Phase 1)
      v
Go provider agent ----------- S3-compatible artifact storage
      |
      | verified execution policy
      v
Isolated Python/PyTorch workload container -> selected NVIDIA GPU
```

The browser-facing API uses REST. OpenAPI describes the contract for documentation, typed client generation and compatibility checks. The Linux agent uses gRPC for a long-lived, bidirectional connection.

## Phase 1 technology baseline

| Area | Decision |
|---|---|
| Dashboard | Next.js, TypeScript, Tailwind CSS |
| Control plane | Java, Spring Boot, modular monolith |
| Provider agent | Go |
| AI workloads | Python and PyTorch in approved OCI images |
| Browser API | REST/JSON with an OpenAPI contract |
| Agent protocol | Protocol Buffers and bidirectional gRPC over mTLS |
| Primary database | PostgreSQL |
| Initial durable queue | PostgreSQL leases, `SKIP LOCKED`, transactional outbox |
| Artifact storage | S3-compatible storage; SeaweedFS for local development |
| Execution | containerd/Docker with NVIDIA Container Toolkit |
| Stronger sandbox | gVisor only where its GPU/driver matrix is compatible |
| Image verification | Cosign/Sigstore |
| Observability | Structured logs, OpenTelemetry, Prometheus, Grafana |
| Local environment | Docker Compose |

## Repository layout

```text
apps/web/                    Next.js operator and user dashboard
services/control-plane/      Spring Boot control plane
agents/provider/             Go provider agent
workloads/python-sdk/        Input manifest and requester intake SDK
workloads/recipes/           Bounded PyTorch recipe candidate; image approval pending
proto/                       Shared versioned gRPC contracts
infrastructure/              Local compose, identity, monitoring, and certificate assets
docs/                        Product, architecture, security, and ADRs
.github/workflows/           CI quality gates
```

## Local development quick start

For the current Windows operator/requester preview, the [local workspace launcher](docs/development/local-workspace.md) supervises the identity provider, control plane, and browser console from one PowerShell command:

```powershell
.\scripts\start-local-workspace.ps1
```

It keeps the database, object storage, identity, REST API, and web UI on loopback. Optional certificate paths enable a trusted-LAN mTLS **presence** listener, not GPU execution. An actual provider laptop and approved job still require the separate controlled rehearsal.

The component-level Phase 0 commands below remain useful for development and debugging.

Prerequisites:

- Java 17+
- Node.js 22+
- pnpm
- Go 1.27+ (or Docker for an isolated Go build)
- Docker Desktop/Engine with Compose

Copy `.env.example` to `.env` only when overriding local defaults. Do not commit `.env`.

```powershell
# Start PostgreSQL and S3-compatible storage
docker compose -f infrastructure/compose/compose.yaml up -d

# Start the control plane
cd services/control-plane
./gradlew bootRun

# Start the dashboard in another terminal
cd apps/web
pnpm install --frozen-lockfile
pnpm dev

# Run provider-agent health mode in another terminal (no network session by default)
cd agents/provider
go run ./cmd/hyperlooms-agent
```

Local endpoints:

- Dashboard: `http://localhost:3000`
- Control-plane status: `http://localhost:8080/api/v1/system/status`
- Health: `http://localhost:8080/actuator/health`
- OpenAPI JSON: `http://localhost:8080/v3/api-docs`
- API explorer: `http://localhost:8080/swagger-ui.html`
- SeaweedFS Admin UI: `http://localhost:9001`
- Provider-agent health: `http://127.0.0.1:9091/health/live`

The Phase 1 agent gRPC listener is disabled by default. Enabling it requires an operator-issued CA, server certificate/key, a bound provider client certificate, and the corresponding `.env.example` settings. The Linux NVIDIA qualification path additionally requires an approved image, qualified host, enabled scheduler/reconciler/input/execution gates, and a witnessed acceptance run. The separate Windows AMD path is limited to a controlled, fixed-recipe test. Build the control-plane Docker image from the repository root so Gradle can access the shared protocol: `docker build -f services/control-plane/Dockerfile .`.

## Documentation

- [Product vision](docs/product/vision.md)
- [GPU network plan and release tests](docs/product/network-plan.md)
- [Scope and non-goals](docs/product/product-scope.md)
- [Roadmap](docs/product/roadmap.md)
- [System overview](docs/architecture/system-overview.md)
- [Job lifecycle](docs/architecture/job-lifecycle.md)
- [Execution-core invariants](docs/architecture/execution-core.md)
- [Threat model](docs/security/threat-model.md)
- [Provider identity operations](docs/security/provider-identity-operations.md)
- [Hosted Windows job and Intel trial results](docs/development/hosted-windows-job.md)
- [Hosted MariaDB setup](docs/development/render-core-mariadb.md)
- [Private Windows AMD remote-job rehearsal](docs/development/windows-directml-remote-test.md)
- [Architecture decisions](docs/decisions/README.md)
- [Engineering standards](docs/development/engineering-standards.md)
- [Testing strategy](docs/development/testing-strategy.md)
- [Phase 0 verification record](docs/development/phase-zero-verification.md)
- [Contribution guide](CONTRIBUTING.md)
- [Security policy](SECURITY.md)

## Engineering principles

- Persist every authoritative state transition.
- Treat retries and duplicate delivery as normal distributed-system behavior.
- Use leases and fencing tokens for remote execution ownership.
- Make externally visible mutations idempotent.
- Never describe planned functionality as implemented.
- Prefer a modular monolith until a measured boundary justifies another service.
- Deny workload capabilities by default and add them deliberately.
- Optimize for an observable failure over a silent one.

## License

No open-source license has been selected yet. Until the owner chooses one, all rights are reserved. Adding a license is a product and business decision, not an automatic scaffolding step.
