# Private Windows RX 6500M remote-job rehearsal

This procedure is for **one trusted laptop and one controlled test job**. It is not a public provider setup: the Windows Python process has no untrusted-workload sandbox, the development agent is unsigned, and GPU execution has not yet been witnessed on the RX 6500M. Keep every gate off outside this test.

Use two machines on a trusted LAN: the **RX 6500M laptop** runs the provider agent; the **operator/requester PC** runs PostgreSQL, S3-compatible storage, local identity, Spring control plane, and Next.js console. Do not expose the development identity server, database, object storage, operator CLI, or agent console to the internet. Only the control-plane gRPC port needs to be reachable from the laptop, scoped to that LAN. The server certificate must identify the exact DNS name or IP address used in `HYPERLOOMS_AGENT_GRPC_ADDRESS`.

## Installed provider flow

Use this path with the **0.4.0 private preview** and matching control plane and web app. The numbered sections below contain the operator commands and an alternative developer setup. The installed provider does not need a repository checkout, Go, or the execution environment variables in section 3.

1. On the operator PC, use [managed LAN mode](local-workspace.md#optional-lan-presence) with `-PrivateDirectMlTest`. Keep scheduling off for initial setup. Pair the laptop if needed. Keep the test issuer, helper and operator credentials on the operator PC. Pairing uses TCP 9092 and agent traffic uses TCP 9090.
2. On the laptop, open **Compatibility**. Choose an absolute Python path or the managed DirectML runtime, then pass the discrete GPU check. In **Private GPU session → Details for operator review**, read the node ID, GPU UUID and embedded recipe digest. Compare the digest with the trusted build's `directml-recipe` output before registering it using section 2. Check the laptop's actual dedicated VRAM and retain independent evidence for review.
3. With no outstanding test jobs or enabled test nodes, restart the operator workspace using the same LAN IP and issuer with `-PrivateDirectMlTest -EnableScheduling`. Only the operator can enable a reviewed node. Restarting the workspace ends previous web sessions. Sign in as the account that paired this laptop.
4. After the laptop reconnects, enter the actual dedicated VRAM in GiB under **Private GPU session** and confirm **Allow one job**. The agent reconnects, checks that the same GPU still passes and reports it over mTLS. The 15-minute window includes review and execution. During it, the runtime selection is locked. **Stop agent** cancels the local session.
5. On the operator PC use section 3's `inspect-gpu`, `approve-gpu` and `enable-directml-test-node` with this fresh report. Review is manual. If the session ends, do not reuse stale approval. Inspect the new report and review it again as necessary.
6. In **Machines**, choose **Send job** on the reviewed PC, check its name and node ID, then confirm the four-row sample. **Job activity** opens that job. A successful run shows weights, bias and mean squared error with the downloadable JSON. The output check covers schema and storage integrity only.

The server requires an explicit owner-matched `targetNodeId` for Windows DirectML. The job identity includes this target. An unavailable target never falls back to the shared pool. A queued job can wait for the next approved session on that PC. Cancel stale jobs before enabling the PC again. DirectML jobs created by older versions without a target must be canceled and resubmitted. The general CUDA queue stays separate.

## 0. Prepare the operator PC before the laptop test

In the repository root, note the Git commit and bring up the local dependencies. The `.env` file configures Compose but does **not** automatically export settings into an independently started Java or Next.js process; set their required variables in those shells as described below.

```powershell
git rev-parse --short HEAD
docker compose -f infrastructure/compose/compose.yaml --profile identity up -d
cd services/control-plane
.\gradlew.bat bootJar
```

Confirm PostgreSQL, S3-compatible storage, and the [local identity service](../../infrastructure/identity/README.md) are healthy. On the operator PC, use [Get started](http://localhost:3000/auth/login?mode=signup) for a temporary requester account or sign in to your existing account. Do not share the identity admin password or any signing key with the provider laptop.

Before involving the RX laptop, the operator can run `scripts/test-operator-lan-presence.ps1` with the current control-plane JAR, Windows agent, operator test-PKI helper, OpenSSL, and an RFC1918 IPv4 address assigned to this PC. It exercises the real Spring process and a local Windows agent through that private IP, while keeping GPU reporting, scheduling and execution off. It creates only a temporary lab node, revokes it, and removes the test keys; it does **not** replace the two-PC or DirectML test. Use binaries built from the same reviewed commit—an older PKI helper without `bootstrap` will fail before any invitation is issued.

```powershell
$operatorIp = '192.168.1.10' # replace with this PC's private LAN IPv4
.\scripts\test-operator-lan-presence.ps1 `
  -ControlPlaneJar (Resolve-Path 'services/control-plane/build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar').Path `
  -Agent (Resolve-Path 'agents/provider/dist/hyperlooms-agent-windows-amd64.exe').Path `
  -PkiHelper (Resolve-Path 'agents/provider/dist/hyperlooms-lan-test-pki-windows-amd64.exe').Path `
  -OpenSsl 'C:\Program Files\Git\usr\bin\openssl.exe' -PrivateIp $operatorIp
```

The expected marker is `LAN_PRESENCE_SMOKE_PASS`. PostgreSQL must already be running under the repository's Docker Compose project, ports 8080/9090/19091 must be free, and Java 17 must be available. A pass is a prerequisite check, not evidence of remote Windows GPU execution.

## 1. Local GPU prerequisite

On the RX laptop, first clone/copy the same repository commit. If Go 1.27+ is installed, build the executable from `agents/provider` with `New-Item -ItemType Directory -Force .\dist | Out-Null` followed by `go build -trimpath -o .\dist\hyperlooms-agent-windows-amd64.exe .\cmd\hyperlooms-agent`; otherwise copy the unsigned development `.exe` into that checkout's `agents/provider/dist` directory. Do not use a binary from a different source revision without checking its embedded digest. Run these local checks in PowerShell from the checkout root before any enrollment:

```powershell
Get-CimInstance Win32_VideoController | Select-Object Name,DriverVersion,PNPDeviceID,AdapterRAM,Status
py -3.11 --version
cd .\agents\provider
py -3.11 -m venv .venv-directml
.\.venv-directml\Scripts\python.exe -m pip install --upgrade pip
.\.venv-directml\Scripts\python.exe -m pip install torch-directml
$env:HYPERLOOMS_DIRECTML_PYTHON = (Resolve-Path .\.venv-directml\Scripts\python.exe).Path
.\dist\hyperlooms-agent-windows-amd64.exe preflight
.\dist\hyperlooms-agent-windows-amd64.exe directml-setup-check
.\dist\hyperlooms-agent-windows-amd64.exe directml-smoke
.\dist\hyperlooms-agent-windows-amd64.exe directml-recipe
.\dist\hyperlooms-agent-windows-amd64.exe directml-run ..\..\workloads\recipes\linear-regression-v1\example-request.json
```

`preflight` exits 1 by design: its AMD adapter inventory is diagnostic, not approval. The smoke must report `backend: directml`, `verifiedValues: 256`, and the **RX 6500M** adapter rather than integrated Radeon. The recipe result must say `device: directml` and contain finite weights, bias, and loss. Keep the sanitized output and exact `sha256:` digest; do not share private keys, certificates' private-key material, invite tokens, or OIDC access tokens. If either GPU command fails, **stop here** and investigate it before enabling any remote gate. A tiny workload does not mean a tiny PyTorch/DirectML package download; check laptop disk space first.

For the installed Windows preview, the local provider console can opt into a hash-locked DirectML dependency download **after** a supported adapter is found. Version 0.9.0 includes private Python setup. It can also accept the absolute `.venv-directml\Scripts\python.exe` path under **Compatibility**. The choice stays per-user and is used for local GPU checks and the fixed test runner without requiring a permanent PowerShell environment variable. Neither path qualifies the GPU for other users or opts into remote jobs; the real RX 6500M smoke remains mandatory.

## 2. Control plane and identity

On the operator PC, follow [provider identity operations](../security/provider-identity-operations.md): issue an invite to the test provider owner, redeem it through standard input, and record the `NODE_ID`. The signed-in owner can create a 15-minute private invitation from `/console` if `HYPERLOOMS_PROVIDER_ONBOARDING_ENABLED=true`; otherwise the trusted operator can issue one by CLI. Both paths still require the operator to redeem the token, sign the laptop-generated CSR, and bind its public certificate. Do not send the token in a URL or expose it in a public issue. From `services/control-plane`, with the operator's database and client-CA environment configured:

```text
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator issue-invite OWNER_SUBJECT 30
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator redeem-invite
```

Use the temporary provider owner's issuer-scoped `ownerSubject` returned by authenticated `GET /api/v1/providers/identity` for `OWNER_SUBJECT`, not their raw username, display name, or email. This must be the same signed-in account that will view the machine in `/console`; the value is a stable `oidc:<sha256>` identifier, not a secret. For `redeem-invite`, enter the one-time token on standard input; do **not** put it in the command line or a shared log. Generate the provider private key on the laptop. Have the trusted CA sign its CSR with client-auth usage and URI SAN `urn:hyperlooms:provider:<NODE_ID>`; issue a separate server-auth certificate whose SAN matches the laptop's gRPC address. Then bind **only the public client certificate**:

```text
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator bind-certificate NODE_ID client-chain.pem
```

Copy the server CA certificate and the signed client chain to the laptop, but never the CA private key or operator database credentials. For a trusted local rehearsal, the [operator-only LAN test-PKI helper](lan-test-pki.md) can generate short-lived CA/server/client certificates from the laptop's public CSR. The CA key still stays on the operator PC; a human still verifies the intended node, runs `bind-certificate`, and imports only the public files into the provider console. This does not create a production issuance service or a step to skip or fake.

Start the control plane with the local database/S3 settings, the gRPC server certificate/key/client CA paths, and the local requester OIDC settings from [the identity README](../../infrastructure/identity/README.md). Keep Keycloak and web login on the operator PC's loopback address; do not point the laptop at `localhost` for gRPC. Confirm the Spring health endpoint is `UP` and its gRPC port is reachable from the laptop before enabling scheduling. Configure the Next.js console in a separate shell per [its README](../../apps/web/README.md), then sign in with the temporary requester user.

For the private rehearsal only, enable these control-plane settings: `HYPERLOOMS_WINDOWS_DIRECTML_TEST_ENABLED=true`, `HYPERLOOMS_AGENT_GRPC_ENABLED=true`, `HYPERLOOMS_AGENT_COMMAND_STAGING_ENABLED=true`, `HYPERLOOMS_AGENT_INPUT_READ_ENABLED=true`, `HYPERLOOMS_AGENT_EXECUTION_ENABLED=true`, and `HYPERLOOMS_LEASE_EXPIRY_ENABLED=true`. Enable the requester API and its local OIDC configuration separately. Keep `HYPERLOOMS_SCHEDULER_ENABLED=false` through recipe registration and first GPU review; then restart the control plane with it set to `true`, wait for the agent to reconnect, and only then make the reviewed node available. The [local workspace launcher](local-workspace.md#controlled-windows-amd-job-mode) can set these operator-side switches in two explicit stages while keeping HTTP, identity, PostgreSQL, and S3 on loopback. It does not replace certificate binding, recipe registration, GPU review, provider opt-in, or the physical two-PC test. Do not expose the test control plane or Python worker to untrusted users.

The trusted operator can register the **exact** agent-embedded test recipe after building the control-plane JAR. Set `HYPERLOOMS_WINDOWS_DIRECTML_TEST_ENABLED=true` in the operator process too:

```text
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator register-directml-test-recipe sha256:<64 lowercase hex characters from agent directml-recipe>
```

Record the printed `RECIPE_ID`. Registration is idempotent only for an identical approved recipe; it refuses to overwrite a changed digest.

## 3. Enrolled Windows provider

On the laptop, from `agents/provider`, set the enrolled identity and private state directory first. Substitute the real LAN server address, node ID, and local certificate paths; the address's host must match the server certificate SAN. The agent connects **outbound** and its local browser console stays on loopback.

```powershell
$env:HYPERLOOMS_AGENT_GRPC_ADDRESS = 'SERVER_LAN_NAME_OR_IP:9090'
$env:HYPERLOOMS_AGENT_NODE_ID = 'NODE_ID'
$env:HYPERLOOMS_AGENT_SERVER_CA = 'C:\private\hyperlooms-test\server-ca.pem'
$env:HYPERLOOMS_AGENT_CLIENT_CERT = 'C:\private\hyperlooms-test\client-chain.pem'
$env:HYPERLOOMS_AGENT_CLIENT_KEY = 'C:\private\hyperlooms-test\client-key.pem'
$env:HYPERLOOMS_AGENT_STATE_DIR = (Join-Path $env:LOCALAPPDATA 'Hyperlooms\agent-test')
```

Then explicitly opt into this one private test:

```powershell
$env:HYPERLOOMS_AGENT_INPUT_READ_ENABLED = 'true'
$env:HYPERLOOMS_AGENT_EXECUTION_ENABLED = 'true'
$env:HYPERLOOMS_AGENT_WINDOWS_DIRECTML_EXECUTION_ENABLED = 'true'
$env:HYPERLOOMS_WINDOWS_AMD_VRAM_BYTES = '4294967296' # operator-declared 4 GiB; verify independently
$env:HYPERLOOMS_AGENT_RUNTIME_RECOVERY_ENABLED = 'false'
$env:HYPERLOOMS_DIRECTML_PYTHON = (Resolve-Path .\.venv-directml\Scripts\python.exe).Path
.\dist\hyperlooms-agent-windows-amd64.exe
```

The agent runs the DirectML smoke before its mTLS hello, matches it to one RX WMI adapter, and sends one **unverified** GPU claim. Its synthetic `GPU-...` identifier is derived from the device's Windows PNP ID; it is not a hardware attestation. The VRAM value is an explicit claim and **not** taken from WMI's truncated `AdapterRAM`.

After the agent authenticates and heartbeats, the trusted operator uses `inspect-gpu`, independently checks the laptop evidence, stores its evidence SHA-256, then runs `approve-gpu` as in the identity guide. Finally, while the node is fresh and idle, enable it **once** for the test:

```text
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator inspect-gpu NODE_ID GPU_UUID
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator approve-gpu NODE_ID GPU_UUID REPORT_SHA256 EVIDENCE_SHA256 REVIEWER_SUBJECT
```

Take `GPU_UUID` from the agent's preflight inventory and confirm it matches the control-plane inspection. Take `REPORT_SHA256` from `inspect-gpu`; calculate `EVIDENCE_SHA256` from the exact retained, independently witnessed laptop evidence file. This review is manual and **not** cryptographic GPU attestation. The node remains `OFFLINE` after review. Now restart the control plane with `HYPERLOOMS_SCHEDULER_ENABLED=true`, wait for a fresh agent heartbeat/reconnect, and inspect the GPU again. If its report changed, review it again; do not reuse a stale approval. Then enable it once:

```text
java -jar build/libs/hyperlooms-control-plane-0.1.0-SNAPSHOT.jar operator enable-directml-test-node NODE_ID GPU_UUID
```

A reconnect makes the node `OFFLINE` again; repeat review only if the reported attributes changed. Completion also returns it to `OFFLINE`, so another job needs an explicit operator enable.

## 4. Submit and verify

With scheduling enabled and the reviewed node available, open **Machines** in the pairing owner's dashboard and confirm **Send job** for that PC with its prefilled sample. Confirm a single lease and command for the Windows node, `STARTING`/`RUNNING` and bounded renewals, then `SUCCEEDED`. Download `result.json` as the same requester and verify `device: directml`, finite weights/bias/MSE, the expected input epoch count, and the result SHA-256. The control plane validates backend/schema and artifact integrity, **not** provider honesty or mathematical correctness.

Stop/cancel, disconnected agent, stale fencing token, and agent crash still need witnessed rehearsals on the RX laptop. The Windows runner joins the agent to a non-breakaway, kill-on-close Job Object before launching DirectML Python; a Windows subprocess test verified that abrupt agent exit terminates its descendant. Each Python invocation also gets a nested kill-on-close job: a second native Windows test canceled a guarded process while the agent stayed alive and verified its descendant exited. This reduces orphan risk, but process assignment occurs just after creation, and these tests do **not** prove full lease recovery, hardware cancellation, or sandboxing. After any failed/crashed test, check for leftover Python processes before re-enabling this node. Never run untrusted requester data in this lane.
