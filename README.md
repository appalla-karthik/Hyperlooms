![Hyperlooms — An AI job travels across a pixel-art skyline to a shared GPU and returns with a verified result.](docs/assets/night-shift.gif)

# Hyperlooms

**Share a GPU for one job at a time.**

A student has a dataset and a laptop. A teammate has an idle GPU. With Hyperlooms, the student can submit an approved experiment from a browser, follow the run and download the result. The teammate chooses when to share the machine and can stop the job.

[First remote run](docs/development/hosted-windows-job.md#intel-uhd-620-trial) · [Try digit recognition](docs/development/native-gpu-pilot.md) · [Share with a Circle](docs/development/preview-circle.md) · [Run locally](#local-development-quick-start)

> **v0.23 · Private development preview**
>
> A Windows laptop with Intel UHD Graphics 620 completed a remote regression job and returned a result that matched an independent calculation. The new native GPU targets and cross-account batches still need physical testing.

## What can I run?

| Experiment | What you send | What comes back | Availability |
| --- | --- | --- | --- |
| [Train a line](docs/development/hosted-windows-job.md) | A four-row sample for 20 training rounds | Weight, bias and mean squared error | Demonstrated on Windows with Intel UHD 620 |
| [Read pixel digits](docs/development/native-gpu-pilot.md) | Draw a digit or import 1–64 binary 5 × 7 images | One prediction per image, downloadable as CSV | v0.23 private build, owner’s machines only |
| [Compare independent fits](docs/development/circle-pilot.md) | A fixed public experiment divided into 2–4 parts | An ordered report of verified fits | Moderated Preview Circle, hardware rehearsal pending |
| [Fit your own numeric data](docs/development/qualified-workloads.md#private-numeric-input--python-sdk) | 2–256 rows with 1–64 features and one target per row | A fitted linear model and its error | Separate opt-in Linux CUDA test environment |

The digit classifier compares each input with ten built-in patterns. It performs inference with a fixed model. The Circle experiment trains independent models on separate PCs. Each model must fit on one machine.

Hyperlooms accepts data for approved recipes. Importing a Hugging Face checkpoint, uploading a training script and pooling GPU memory across machines are outside this preview.

## A first experiment in v0.23

1. **Check the provider.** Open the local agent and choose **Compatibility → Set up digit recognition**. The agent selects a GPU backend and checks 640 calculations against reference results. A failed check keeps sharing off.
2. **Register and review.** Sign in to register the machine. An operator reviews the [signed GPU report](docs/development/provider-registration.md). The provider can then allow one private job for up to 15 minutes.
3. **Choose a machine.** In the same account, open **New workload → Digit recognition**. Choose an eligible PC and submit the sample. The three default images should return `2`, `5` and `8`.
4. **Inspect the result.** Open **Job activity**. The control plane recomputes the predictions from the submitted pixels before accepting the result. Download the CSV, change a pixel and try again with fresh permission.

### How matching works

**Machines** shows your inventory, including PCs that are offline or unavailable. **New workload** filters private offers for the selected recipe. The control plane checks ownership, approval, the GPU and runtime report, memory policy, heartbeat and current permission. The agent checks the adapter and driver again before execution.

The **Compute Passport** shows device information and run history. Passing a small digit test qualifies a device for that recipe alone. A correct answer establishes agreement with the reference calculation. It cannot prove which physical GPU performed the work.

### Provider build targets

| Host | Native digit backend | Host requirements |
| --- | --- | --- |
| Windows x64 | CUDA or GPU OpenCL | NVIDIA driver or Intel/AMD GPU OpenCL support |
| Linux x64 | CUDA, HIP or GPU OpenCL | NVIDIA driver, ROCm with HIPRTC, or GPU OpenCL support |
| macOS on Apple Silicon | Metal | A working Metal device |
| Linux ARM64 · experimental Jetson | CUDA | Compatible Jetson OS, driver and PTX JIT |

Linux builds require glibc for dynamic driver loading. The native digit worker uses installed driver libraries. It needs no separate Python environment, Docker daemon or compiler on the provider. It leaves system drivers and existing Python projects alone. Windows regression uses a separate [managed DirectML runtime](docs/product/provider-installation-flow.md#automatic-windows-runtime).

Build all four portable packages from the repository root with Go and Python installed on the build machine.

```sh
python scripts/package-provider.py
```

The unsigned test archives and checksums appear in `dist/`. See the [hardware test plan and upgrade order](docs/development/native-gpu-pilot.md) before testing. The hosted preview needs the MariaDB V12 migration and matching control plane, dashboard and agent versions.

## Who can run what?

- **Private jobs** run on the owner's approved devices under the local user account. The native worker has no sandbox. Use trusted machines and public, non-sensitive inputs.
- **Preview Circle** lets approved members share fixed Windows samples. The [experimental AppContainer](docs/development/circle-isolation.md) applies to those samples only. Providers must opt in separately. Trial credits have no cash value.
- **Linux CUDA qualification** tests a restricted, signed container with an exclusive device lease. The [rehearsal and recovery checks](docs/development/phase-one-verification.md) must pass before a broader rollout.

## Architecture

The hosted private preview uses a Next.js dashboard, a Spring Boot control plane and a Go agent. The provider initiates signed requests over outbound HTTPS. MariaDB stores job state and bounded results.

```text
Requester browser  ──►  Next.js dashboard  ──►  Spring Boot  ──►  MariaDB
                                                   ▲
Provider GPU  ◄──►  Go agent  ───── signed HTTPS ──┘
```

The separate Linux qualification path uses gRPC over mTLS, PostgreSQL leases and S3-compatible storage. The [network plan](docs/product/network-plan.md) describes how trusted groups could share capacity. The [roadmap](docs/product/roadmap.md) lists the evidence needed to expand access.

<details>
<summary>Linux qualification architecture and engineering stack</summary>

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

### Linux technology baseline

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

</details>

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

On Windows, the [local workspace launcher](docs/development/local-workspace.md) starts the identity provider, control plane and browser console. This local stack uses PostgreSQL. The [hosted private preview](docs/development/render-core-mariadb.md) uses MariaDB.

```powershell
.\scripts\start-local-workspace.ps1
```

It keeps the database, object storage, identity, REST API, and web UI on loopback. Optional certificate paths enable a trusted-LAN mTLS **presence** listener, not GPU execution. An actual provider laptop and approved job still require the separate controlled rehearsal.

The component-level Phase 0 commands below remain useful for development and debugging.

Install these tools for local development.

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

### Local services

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
