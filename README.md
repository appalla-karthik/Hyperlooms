# Hyperlooms

Community-owned, verifiable GPU compute for AI workloads.

> **Development status:** Phase 0 is complete; Phase 1 is in progress. The opt-in requester console, owner-scoped API, PostgreSQL scheduler/lease, certificate-bound gRPC command/input transfer, Linux amd64 Docker worker, bounded renewal/stop, and digest-checked result path are wired in software. A separate, default-off Windows AMD/DirectML test lane is also wired for one fixed recipe; it is not sandboxed or public provider support. Local PostgreSQL/S3, mTLS component, and focused backend-aware database tests have passed, but no complete Go-agent-to-control-plane PyTorch GPU run on either host has passed. A signed CUDA recipe candidate is not an approved public workload. Production PKI, provider onboarding, supported-host qualification, crash/recovery acceptance, and live remote GPU execution remain open; do not treat the repository as a usable public compute network yet.

Hyperlooms is being built as a distributed compute network in which independently owned provider machines contribute opt-in GPU capacity and consumers submit supported AI workloads without owning equivalent hardware. The initial architecture decentralizes compute ownership while retaining a centrally operated, auditable control plane.

## Product direction

The first usable product will focus on trusted **Compute Circles**—universities, AI clubs, open-source teams, research groups, and friends pooling compatible GPUs. Providers will eventually earn reciprocal compute credits for useful, measured work, and each node will build a factual Compute Passport from reliability and execution history.

The first supported execution model is intentionally narrow:

- Linux NVIDIA provider nodes;
- approved, immutable AI workload images;
- one exclusive GPU lease per job;
- batch inference or fine-tuning workloads;
- centrally coordinated scheduling and accounting;
- object-storage-based input and result transfer.

Arbitrary containers, public cash payouts, blockchain tokens, worldwide synchronous training, Windows providers, GPU time slicing, and game streaming are not part of the first release.

## Architecture at a glance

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

The browser-facing API uses REST. OpenAPI is the machine-readable contract for that REST API, enabling interactive documentation, typed client generation, and compatibility checks. Provider agents use gRPC because they require typed, long-lived, bidirectional communication.

## Technology baseline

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

## Phase 0 quick start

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

The Phase 1 agent gRPC listener is disabled by default. Enabling it requires an operator-issued CA, server certificate/key, a bound provider client certificate, and the corresponding `.env.example` settings. The Linux NVIDIA qualification path additionally requires an approved image, qualified host, enabled scheduler/reconciler/input/execution gates, and a witnessed acceptance run. The separate Windows AMD lane is only for the controlled, fixed-recipe test described below; it does not satisfy public execution requirements. Build the control-plane Docker image from the repository root so Gradle can access the shared protocol: `docker build -f services/control-plane/Dockerfile .`.

## Documentation

- [Product vision](docs/product/vision.md)
- [Scope and non-goals](docs/product/product-scope.md)
- [Roadmap](docs/product/roadmap.md)
- [System overview](docs/architecture/system-overview.md)
- [Job lifecycle](docs/architecture/job-lifecycle.md)
- [Execution-core invariants](docs/architecture/execution-core.md)
- [Threat model](docs/security/threat-model.md)
- [Provider identity operations](docs/security/provider-identity-operations.md)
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
