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

   The directory must be **new**, absolute, and outside every Git worktree; the server address must be a private or loopback IP. This command refuses a malformed, wrongly signed, non-P-256, or differently identified CSR. It emits a short-lived local CA (`ca.pem`, private `ca.key`), a server certificate/key whose IP SAN matches `$serverIp`, and a client-auth `client.pem` bound to the CSR's public key and `urn:hyperlooms:provider:<NODE_ID>`. It never receives or creates the provider's private key. CA validity is 24 hours; server/client leaves expire after 12 hours. Keep the directory access-controlled and dispose of it after the rehearsal; do not reuse it as production infrastructure.
4. On the trusted operator PC, set the Spring control-plane gRPC variables to `$bundleDir\server.pem`, `$bundleDir\server.key`, and `$bundleDir\ca.pem` for `HYPERLOOMS_AGENT_GRPC_CERTIFICATE`, `HYPERLOOMS_AGENT_GRPC_PRIVATE_KEY`, and `HYPERLOOMS_AGENT_GRPC_CLIENT_CA`, with `HYPERLOOMS_AGENT_GRPC_ENABLED=true`. Bind the **public** client certificate fingerprint with `operator bind-certificate NODE_ID client.pem` against the same database before starting the agent connection. The operator CLI must have the client CA path configured. Do not expose the Java operator CLI or database to the provider PC.
5. Transfer only `client.pem` and `ca.pem` to the provider PC through a protected channel. In its local **Activate connection** form, enter the same node ID, `$serverIp:9090`, signed client PEM, and CA PEM. The agent checks the signed leaf against its device key, saves the profile, and attempts outbound mTLS. The owner dashboard shows **Online** only after an authenticated hello/heartbeat; GPU approval and remote jobs remain separate, default-off gates.

The helper makes certificate creation reproducible for a LAN test. It does **not** authenticate the person approving a CSR, verify a GPU, sandbox Windows Python, provide revocation distribution, perform production key custody, or prove the two-PC test succeeded. Record the actual runtime evidence before making any of those claims.
