# Register and review a Windows GPU

This guide covers the coordinated 0.11 private preview in development. The operator needs to roll out the API, web app and Windows agent once. Every later GPU decision is saved from the dashboard. A provider owns their machine and only the same account can submit its private jobs. Cross-account dispatch belongs to the next phase.

## One-time rollout

1. Let outstanding sessions finish. Back up `hl_core` and record the current API and web versions. Keep the existing Keycloak issuer, audience, database credentials and SSH tunnel.
2. In the **hyperlooms** realm, create the realm role `hyperlooms-operator`. Assign it only to designated reviewers under **Users → Role mapping**. Never add it to default roles. For the existing `hyperlooms-web` client, check its effective access token in **Client scopes → Evaluate**. Verify the reviewer has `realm_access.roles` containing that role and an ordinary provider does not. Verify `preferred_username`, `sub`, the API audience, and both job scopes. Do not share tokens.
3. If absent, add the **User Realm Role** mapper to the client's dedicated scope with claim `realm_access.roles`, String, multivalued, access token enabled. Include the role in the client's scope if full scope is off. Map the **User Property** `username` to `preferred_username` in the access token for the account label. The [hosted realm template](../../infrastructure/identity/hosted/hyperlooms-realm.json) covers fresh realms. Never overwrite a populated realm. Sign out and sign in again.
4. Deploy the matching core API. Flyway applies [V6](../../services/control-plane/src/main/resources/db/mariadb/V6__provider_registration.sql) on MariaDB. Confirm onboarding, requester API and lease expiry are enabled. The API ignores the former per-device variable. No pairing or previous exception grants approval. Keep the scheduler and gRPC disabled on this hosted service. The optional global `HYPERLOOMS_HOSTED_TRIAL_ENABLED=false` switch stops trial exchanges for every device.
5. Deploy the matching web app at `https://hyperlooms.adrsk.com`, including `/register` and `/api/console/reviews`. No new web secret is required. Use the matching 0.11 Windows agent. Older agents can report presence but lack the new evidence fields required for jobs. Retire the old per-device variable after verification so a rollback cannot silently restore an old grant.

## Provider

1. Open **Compatibility** on the Windows PC. Set up automatically or run the GPU check. A successful DirectML test verifies 256 computed values on a matched Intel UHD 620 or Radeon RX. For Radeon, enter dedicated memory in GiB. Only submit a report for your own account.
2. Choose **Start registration** and open **Sign in to Hyperlooms**. If prompted, sign in in the new tab and return to the registration tab. Match the ten characters on this PC, then **Confirm account**. Never confirm a link sent by someone else.
3. In the agent choose **Check account**, verify the name, then **Register this PC**. Cancel if the account is wrong. The browser confirmation lasts ten minutes. The GPU check must be less than fifteen minutes old. After expiry run the check again. Browser confirmation alone creates no node.
4. Open **Machines → My GPU reviews**. Refresh after the operator reviews the report. Existing privately paired PCs use **Submit GPU for review** with the original workspace account. To take ownership under another account, stop sharing, unpair locally, then register under the new account. The previous owner can revoke the former device. Local unpairing does not revoke a server key.
5. When approved, choose **Allow one job** locally. The owner can now send one approved sample for up to 15 minutes. Keep the laptop awake. Stop the agent to end sharing. Use **Revoke device** to permanently retire a registered key, including on a lost laptop.

## Operator

Open **Machines → GPU approvals**. Compare the node, GPU, driver, runtime, memory and recipe with the trusted tester's report. Wait for the first signed heartbeat. Approve only a known machine. Reject with a reason or suspend an approved machine. A reviewer can reconsider the same report. Approval never starts sharing. Suspension blocks renewals and burns the current grant. A running process can take time to stop.

The preview has one review scope. Registration explicitly submits the report to that scope. It provides no public inventory, paid work or cross-account execution. The agent signs its local check. A modified client can lie about hardware, so keep this restricted to trusted testers. The Windows job runs under the local user without a sandbox.

## Acceptance and recovery

- Test two independent providers. A failed or stale check must leave no new node. A normal provider must see only their reports and must not approve anything.
- Approve both from the operator account, restart the API, check that decisions persist and that neither PC is available until local consent. Retry a stale decision from another tab. It must fail.
- Repeat an unchanged report and check that the prior decision remains. Change the driver or runtime and resubmit to verify a new review is required. Resolve a rejection or suspension with the reviewer before submitting changes.
- Exercise the [fixed sample](hosted-windows-job.md#intel-uhd-620-trial), suspend during a grant, and verify that reapproval cannot revive that grant. Confirm another account cannot submit, inspect or retrieve the private job.
- On rollout failure stop trial exchanges, let leases expire, and reconcile any queued work. Keep the V6 history. Revert service versions together with sharing disabled and no legacy device exception.
