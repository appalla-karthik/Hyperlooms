# Local operator workspace (Windows private preview)

This is the operator/requester PC's supervised **local preview**, not a public deployment or a production installer. It starts the browser console, the Spring control plane, and local PostgreSQL, S3-compatible storage, and OIDC identity. Database, object-storage, identity, REST, and web ports bind to loopback. A provider PC on the trusted LAN uses the separate mTLS gRPC listener only when the operator supplies certificates. The provider's own installed console remains on that PC's loopback address.

## Start

Install Java 17+, Node.js 22+, Docker Desktop/Compose, and the repository's web dependencies (`pnpm install --frozen-lockfile` from the repository root). The launcher fingerprints the Java and web source/configuration inputs and rebuilds each component if its current build is absent or stale. It reuses unchanged builds; `-Build` forces both rebuilds. This prevents the localhost console from serving an older UI after a source update. The browser is served by the generated standalone production server, with its static/public assets copied into that build and its listener bound to loopback. Set local infrastructure credentials in a private `.env` only if you need to override the development defaults. Never commit `.env` or use this Keycloak `start-dev` realm on a public network.

From the repository root in PowerShell:

```powershell
.\scripts\start-local-workspace.ps1
```

The script checks that Docker Desktop's Linux engine answers within 15 seconds, validates Compose settings, keeps infrastructure ports on `127.0.0.1`, starts services, waits for the identity issuer and application health endpoints, and opens `http://localhost:3000/console`. A stalled engine fails with `tmp/local-workspace/docker-preflight.err.log` for diagnosis rather than leaving setup waiting without an explanation; the launcher does not restart Docker or stop unrelated containers. It prints the log directory if a service fails. Leave its PowerShell window open; **Ctrl+C** stops the Java and web processes it launched. Docker infrastructure remains running for reuse. The web session key is random per launch, so previous local browser sessions must sign in again after a restart. Open [Get started](http://localhost:3000/auth/login?mode=signup) to register or [Sign in](http://localhost:3000/auth/login) with your existing local account. For an existing Keycloak volume, apply the one-time [local realm settings](../../infrastructure/identity/README.md#accounts-and-recovery) first.

After sign-in, the workspace shows your jobs, approved recipes, and linked machines from owner-scoped control-plane APIs. An Online machine has authenticated recent presence; Available is a separate, stronger scheduling state. API errors show unavailable counts and hide stale machine/job records rather than presenting old status as current. The browser test uses mock responses for this UI; a real two-PC Online report still requires certificate onboarding and an authenticated heartbeat.

To force a source rebuild without opening a browser:

```powershell
.\scripts\start-local-workspace.ps1 -Build -NoBrowser
```

This default workspace enables authenticated requester and owner-scoped provider-status APIs, but **does not enable GPU scheduling, command staging, input transfer, or execution**. A submitted job cannot run until a recipe, qualified provider, certificate identity, and every test gate are deliberately configured. It never changes the Windows firewall.

## Optional LAN presence

For a trusted two-PC presence rehearsal, put the operator-only `hyperlooms-lan-test-pki-windows-amd64.exe` from the **same reviewed commit** in `agents/provider/dist/` (or pass its absolute path with `-PkiHelper`). Use an RFC1918 IPv4 address actually assigned to this operator PC:

```powershell
.\scripts\start-local-workspace.ps1 -LanPrivateIp '192.168.1.10'
```

Use `-Build` on the first run after updating the workspace. The launcher checks the helper for HL1 support and creates or verifies a short-lived test issuer in `%LOCALAPPDATA%\Hyperlooms\lan-test-issuer`. Keep this directory and the helper on the operator PC. The Java process invokes the helper to sign public device requests. Treat both processes and the operator account as trusted. For a changed IP or expired issuer choose a new absolute `-LanIssuerDirectory` outside Git and arrange re-enrollment for existing devices. Preserve the old credentials.

1. Keep both machines on the same trusted LAN. Restrict inbound TCP 9092 (HTTPS pairing) and 9090 (mTLS agent) on the operator PC to the test laptop. The launcher leaves firewall rules unchanged.
2. Sign in to `/console`. Under **Provider machines**, select **Create pairing code** and **Copy code**. Send the entire `HL1-` code privately to one intended provider. It expires after 15 minutes. Revoke an unused code if it leaks. Avoid screenshots, logs and public chat.
3. In the Windows preview (0.2.0 or later), paste it under **Pairing** and click **Connect this PC**. No GPU check, address, certificate file or command is required on that PC. The owner can rename the new machine. Only verified sessions with a fresh hello or heartbeat show **Online**. GPU sharing stays off.
4. Stop the provider and wait 90 seconds plus a refresh for **Offline**. Restart from the shortcut while the certificates are valid. The same machine should return **Online** without a second code.

An ordinary manual invitation has no `HL1-` prefix and requires the [operator handoff](lan-test-pki.md#guided-operator-handoff-windows-private-rehearsal). If you expected one-code pairing, check the launcher flags, helper version, and that the latest JAR and web build are running.

If you already manage server certificate/key and client CA files, pass all three absolute paths instead:

```powershell
.\scripts\start-local-workspace.ps1 `
  -GrpcServerCertificate 'C:\private\hyperlooms\server.pem' `
  -GrpcServerPrivateKey 'C:\private\hyperlooms\server.key' `
  -GrpcClientCa 'C:\private\hyperlooms\ca.pem'
```

All three paths must be absolute existing files. The launcher then enables **only** the mTLS gRPC listener on port 9090; it does not open a firewall rule or enable compute sharing. Restrict any manually configured firewall rule to the trusted LAN and verify the provider uses the exact address named by the server certificate. The laptop must have its own bound device certificate; the owner dashboard shows Online only after authenticated hello/heartbeat, never merely because this listener started. For a controlled Windows AMD job, follow the [separate remote-job rehearsal](windows-directml-remote-test.md), which requires operator review and explicit execution gates. No RX 6500M remote GPU result has been witnessed yet.

## Controlled Windows AMD job mode

The same launcher can run the operator side of the **private, non-sandboxed** DirectML rehearsal after the real laptop passes its local GPU check and its certificate is bound. This is an explicit opt-in for a trusted LAN and a fixed approved recipe, not a customer-facing mode. It requires `-LanPrivateIp` with the operator-only helper **or** all three mTLS certificate paths. First start with `-PrivateDirectMlTest` and **without** `-EnableScheduling`:

```powershell
.\scripts\start-local-workspace.ps1 -PrivateDirectMlTest `
  -GrpcServerCertificate 'C:\private\hyperlooms\server.pem' `
  -GrpcServerPrivateKey 'C:\private\hyperlooms\server.key' `
  -GrpcClientCa 'C:\private\hyperlooms\ca.pem'
```

This enables the DirectML test recipe, command staging, input read, execution protocol, and lease expiry on the control plane, but **not** scheduling. The provider agent still needs its own separate explicit execution opt-in. Register the exact recipe and review the real GPU evidence as described in the [remote-job rehearsal](windows-directml-remote-test.md); neither installation nor Online presence approves a GPU. Stop the launcher with Ctrl+C, then restart with the **same issuer/IP or three certificates** plus `-PrivateDirectMlTest -EnableScheduling`. Wait for an authenticated reconnect, check the report is unchanged, and only then use the operator's one-time `enable-directml-test-node` command. The requester can submit the approved example job in `/console` after that gate. Without `-PrivateDirectMlTest`, scheduling cannot be enabled through this launcher. Do not use this mode with untrusted providers or expose it to the internet.

## Boundaries and recovery

- `http://localhost:3000/console` is the requester/owner browser UI. `http://127.0.0.1:8080/actuator/health` is the control-plane health probe. `http://localhost:8180` is development identity only.
- If a startup step fails, inspect `tmp/local-workspace/control-plane.err.log` or `web.err.log` without sharing credentials or private-key material. The script stops only the Java and web processes it owns; it does not stop a pre-existing service on an occupied port.
- Docker Compose volumes persist across restarts. Changing the PostgreSQL or S3 password in `.env` does not rewrite credentials already initialized inside an existing volume; diagnose that mismatch deliberately rather than deleting volumes.
- This launcher is a developer/operator convenience, not a signed service manager, installer, or proof of a remote GPU workload. Never enable its development credentials or insecure-local HTTP flags on a public interface.
