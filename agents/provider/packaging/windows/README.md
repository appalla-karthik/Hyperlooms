# Windows provider private preview

This is a **developer/tester-only, unsigned** x64 installer. It packages the Go agent and a small GUI-subsystem launcher; it is not a public GPU-sharing release. The installer does not require administrator rights, install a Windows service, or open an inbound firewall port. The launcher starts the local agent in the user's session, records that session's log under `%LOCALAPPDATA%\Hyperlooms\logs\agent.log`, and opens `http://127.0.0.1:9091/`. An optional setup checkbox starts only the local agent at subsequent sign-ins. The owner dashboard must still show this PC as offline until trusted certificate enrollment and an authenticated mTLS heartbeat.

Build/download the private artifact from the **Windows provider private preview** GitHub Actions run. The run creates `Hyperlooms-Provider-Private-Preview-0.1.0-private-windows-x64.exe` and a SHA-256 checksum file. Verify the checksum before testing. Do not treat the checksum or GitHub-hosted artifact as a code signature. Never send this unsigned package to public providers.

On a test PC:

1. Run the installer as the intended provider user, without **Run as administrator**. Keep or change the per-user install directory. Opt into sign-in startup only if wanted.
2. On the finish page, open Hyperlooms Provider. The same entry appears in the Start menu. The local console's **Compatibility** tab runs GPU discovery and a small PyTorch/DirectML calculation on the host; check the detailed result. No data is sent to the control plane by this button.
3. A passed local calculation is **not** enrollment, an online indicator, GPU approval, or permission to receive jobs. For now, a trusted operator must still provision a distinct certificate and connection profile through the private testing workflow. The customer-facing pairing wizard and pinned Python runtime installer are not built yet.
4. To stop the running preview agent, use Task Manager on `hyperlooms-agent.exe`; uninstall from Windows Settings. Uninstall removes installed binaries and shortcuts, **not** private enrollment state, certificates, or logs in `%LOCALAPPDATA%\Hyperlooms`. Those are deliberately preserved until an explicit secure cleanup workflow exists.

The CI workflow compiles this script with Inno Setup on `windows-2025`; local Inno Setup is not required to test the Go agent. The package has no signing key or shared certificate. The eventual signed release needs verified runtime dependencies, first-run pairing, update/rotation, background lifecycle, support export, and a clean secret-aware uninstall before it can be offered to contributors.
