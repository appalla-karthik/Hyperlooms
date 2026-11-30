# Operator-only LAN test certificates

This helper is for a **single trusted local-network rehearsal**, not production issuance or public provider onboarding. The CA key stays on the operator PC, outside the repository and outside the running control plane. Never give `ca.key`, `server.key`, database credentials, or an operator token to a provider. The helper is intentionally absent from the provider installer. Use a managed, audited external PKI for real users.

1. Issue a short-lived owner invitation in the signed-in `/console` (when private onboarding is enabled), or through the trusted operator CLI. On the operator PC, redeem its token with `operator redeem-invite`, reading the token from **standard input**. Keep the resulting `NODE_ID`; never put the token on a command line or URL. [Provider identity operations](../security/provider-identity-operations.md) describes the database and certificate-binding prerequisites.
2. On the provider PC, open the local Pairing page at `http://127.0.0.1:9091/`, enter that pending node ID, and create the device request. Only the public CSR is displayed; the device-held private key stays there. Copy the CSR to a bounded regular file on the trusted operator PC, outside the repository. Verify that the node ID you are authorizing matches the invitation you redeemed.
3. On the operator PC, use the unsigned `hyperlooms-operator-lan-test-pki-unsigned` artifact from the same reviewed GitHub Actions commit as the provider preview, or build `./cmd/hyperlooms-lan-test-pki` from `agents/provider` with Go 1.27.4. In PowerShell, substitute the real operator LAN IP, node ID, and CSR location:

   ```powershell
   $nodeId = '00000000-0000-0000-0000-000000000000'
   $serverIp = '192.168.1.10'
   $bundleDir = Join-Path $env:LOCALAPPDATA "Hyperlooms\lan-test-pki\$nodeId"
   $csrPath = 'C:\Users\Operator\Downloads\provider-request.csr'
   .\hyperlooms-lan-test-pki-windows-amd64.exe -dir $bundleDir -server-ip $serverIp -node-id $nodeId -csr $csrPath
   ```

   The directory must be **new**, absolute, and outside every Git worktree; the server address must be a private or loopback IP. This command refuses a malformed, wrongly signed, non-P-256, or differently identified CSR. It emits a short-lived local CA (`ca.pem`, private `ca.key`), a server certificate/key whose IP SAN matches `$serverIp`, and a client-auth `client.pem` bound to the CSR's public key and `urn:hyperlooms:provider:<NODE_ID>`. It also writes `provider-activation.json` with only the public client/CA certificates, pending node ID, and `$serverIp:9090`. It never receives or creates the provider's private key. CA validity is 24 hours; server/client leaves expire after 12 hours. Keep the directory access-controlled and dispose of it after the rehearsal; do not reuse it as production infrastructure.
4. On the trusted operator PC, set the Spring control-plane gRPC variables to `$bundleDir\server.pem`, `$bundleDir\server.key`, and `$bundleDir\ca.pem` for `HYPERLOOMS_AGENT_GRPC_CERTIFICATE`, `HYPERLOOMS_AGENT_GRPC_PRIVATE_KEY`, and `HYPERLOOMS_AGENT_GRPC_CLIENT_CA`, with `HYPERLOOMS_AGENT_GRPC_ENABLED=true`. Bind the **public** client certificate fingerprint with `operator bind-certificate NODE_ID client.pem` against the same database before starting the agent connection. The operator CLI must have the client CA path configured. Do not expose the Java operator CLI or database to the provider PC.
5. Transfer **only `provider-activation.json`** to the provider PC through a protected channel; never transfer the containing directory, `ca.key`, or `server.key`. In its local **Activate connection** section, load that file, review the node ID and LAN address, then select **Activate connection**. The agent checks the signed leaf against its device key, saves the profile, and attempts outbound mTLS. Manual entry of the same public values remains available. The owner dashboard shows **Online** only after an authenticated hello/heartbeat; GPU approval and remote jobs remain separate, default-off gates.

The helper makes certificate creation reproducible for a LAN test. It does **not** authenticate the person approving a CSR, verify a GPU, sandbox Windows Python, provide revocation distribution, perform production key custody, or prove the two-PC test succeeded. Record the actual runtime evidence before making any of those claims.

## Stable operator issuer for a running LAN control plane

The one-shot command above creates a new CA and server certificate for each provider. For a repeatable private rehearsal, bootstrap the short-lived operator issuer **once before starting** the gRPC listener. Keep the issuer directory outside Git and on the trusted operator PC:

```powershell
$pki = (Resolve-Path .\agents\provider\dist\hyperlooms-lan-test-pki-windows-amd64.exe).Path
$issuerDir = Join-Path $env:LOCALAPPDATA 'Hyperlooms\lan-test-issuer'
$serverIp = '192.168.1.10' # this operator PC's private LAN IP
& $pki bootstrap -dir $issuerDir -server-ip $serverIp
$env:HYPERLOOMS_AGENT_GRPC_CERTIFICATE = Join-Path $issuerDir 'server.pem'
$env:HYPERLOOMS_AGENT_GRPC_PRIVATE_KEY = Join-Path $issuerDir 'server.key'
$env:HYPERLOOMS_AGENT_GRPC_CLIENT_CA = Join-Path $issuerDir 'ca.pem'
$env:HYPERLOOMS_AGENT_GRPC_ENABLED = 'true'
```

The directory must be new; the helper refuses overwrite, public IPs, and Git-worktree targets. Start the control plane with these server credentials and keep it running. After redeeming a private invitation and receiving the provider's public CSR, issue only that node's client certificate:

Before reusing an existing issuer, the operator launcher calls `verify-issuer -dir $issuerDir -server-ip $serverIp`. This checks the CA and server keys, chain, validity, and exact private-IP SAN without printing private material. If it fails because the certificate expired or the PC's IP changed, create a new issuer directory and re-enroll affected test providers; never silently overwrite a trust root while an agent uses it. `start-local-workspace.ps1 -LanPrivateIp $serverIp` can bootstrap and verify the issuer automatically on this trusted operator PC, while still keeping CA signing outside the control plane.

```powershell
$nodeId = 'REDEEMED_NODE_UUID'
$csr = 'C:\Users\Operator\Downloads\hyperlooms-provider-REDEEMED_NODE_UUID.csr'
$jar = (Resolve-Path .\services\control-plane\build\libs\hyperlooms-control-plane-0.1.0-SNAPSHOT.jar).Path
.\scripts\operator-pair-lan.ps1 -ControlPlaneJar $jar -NodeId $nodeId -PkiHelper $pki `
    -CsrPath $csr -IssuerDirectory $issuerDir
```

This command signs the CSR with the existing CA, binds its public certificate to the pending database node, and prints the public-only activation file under `providers\<NODE_ID>`. The server certificate and CA do **not** rotate for each provider. Transfer only the activation JSON after reviewing the intended owner and device. Duplicate node directories, mismatched CSRs, an expired issuer/server, and a mismatched CA/server key are rejected. The lab CA still expires after 24 hours and the server certificate after 12 hours; a long-lived customer network requires managed PKI and rotation. This is operator-assisted pairing, **not** one-code customer self-service.

## Guided operator handoff (Windows private rehearsal)

The repository also includes `scripts/operator-pair-lan.ps1` to reduce the operator's repeated commands. It keeps the same trust boundary: it runs **only on the operator PC** with Java/database access and the separate test-PKI helper. It never runs in the provider installer. The owner first creates the invitation in `/console`; do not paste its token into a command argument or shared log.

From the repository root, after building the control-plane JAR and obtaining the matching `hyperlooms-lan-test-pki-windows-amd64.exe` artifact:

```powershell
$jar = (Resolve-Path .\services\control-plane\build\libs\hyperlooms-control-plane-0.1.0-SNAPSHOT.jar).Path
.\scripts\operator-pair-lan.ps1 -ControlPlaneJar $jar -RedeemInvitation
```

Paste the invitation token only into the hidden prompt. The command returns `NODE_ID`; provide that ID to the intended provider. The provider enters it under **Pairing** at `http://127.0.0.1:9091/`, selects **Create request**, then **Download public request**. Transfer only the `.csr` file back to the trusted operator. The private key stays on the provider PC. Verify the node ID and intended owner before signing.

```powershell
$nodeId = 'REDEEMED_NODE_UUID'
$pki = (Resolve-Path .\agents\provider\dist\hyperlooms-lan-test-pki-windows-amd64.exe).Path
$csr = 'C:\Users\Operator\Downloads\hyperlooms-provider-REDEEMED_NODE_UUID.csr'
$issuerDir = Join-Path $env:LOCALAPPDATA 'Hyperlooms\lan-test-issuer' # previously bootstrapped above
.\scripts\operator-pair-lan.ps1 -ControlPlaneJar $jar -NodeId $nodeId -PkiHelper $pki -CsrPath $csr -IssuerDirectory $issuerDir
```

This second stage validates the CSR's provider URI and key, issues a short-lived client certificate from the already-running server's trust root, binds the exact public client certificate fingerprint in PostgreSQL, and prints the **public-only** activation JSON path. Transfer **only** that file to the provider. The provider reviews/imports it in the local console; the owner dashboard becomes Online only after the authenticated hello/heartbeat. GPU approval and execution remain off. If any step fails, do not transfer the activation file; keep the bundle private for operator recovery. This is still a two-stage, human-reviewed lab flow, not self-service production issuance.
