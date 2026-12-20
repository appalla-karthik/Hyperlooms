# One hosted Windows GPU job

This is a private rehearsal between trusted PCs. Only the embedded PyTorch linear regression
recipe can run. It runs under the signed-in Windows user without a sandbox. A result hash
checks transfer and storage integrity. It cannot prove that an untrusted PC used its GPU.

## Before the laptop arrives

1. Build the Windows x64 **0.7.0-private** installer using the Windows provider private preview
   workflow. Keep its checksum with the installer. Older HL2 clients only send presence.
2. Back up the **core** database before rolling out the MariaDB API revision. Flyway V3 adds
   the hosted_trials table. V4 adds the [Intel UHD 620 sample](intel-uhd620-guide.md) and reserves zero dedicated memory for this shared-memory path. Use the existing [MariaDB service](render-core-mariadb.md).
   Keep scheduling, gRPC and LAN pairing off. No website, Keycloak or new storage settings
   are needed. Leave the device approval empty until the laptop has passed its checks.
3. For local validation, use the disposable MariaDB test described in the deployment guide.
   The integration tests use signed requests through Spring MVC and fixture result bytes.
   The Go tests use an HTTPS test server and a substitute runner. Neither is GPU evidence.

## On the trusted laptop

1. Use Windows x64 with a discrete AMD Radeon RX GPU or an Intel UHD Graphics 620, Python 3.11 x64 and at least 2 GiB free.
   Stop any older agent. Check the installer SHA-256 against the workflow checksum and
   install the unsigned private preview. Use a fresh dashboard code to pair **this laptop**
   if it has no hosted profile. Leave the other paired PC alone.
2. In **Compatibility**, install the managed runtime or select an existing compatible Python.
   Run **Run GPU check**. Stop if it fails or selects the wrong adapter.
3. In **Private GPU session → Details for operator review**, compare the Node with the
   paired laptop, the GPU and its model with the local smoke report, and the recipe SHA-256
   with the reviewed release. The operator needs only the **Operator device** value
   (`<node-uuid>:GPU-<adapter-uuid>`). Never share the device seed, profile or pairing code.
4. On the existing Render **core API**, set `HYPERLOOMS_LEASE_EXPIRY_ENABLED=true` and
   `HYPERLOOMS_HOSTED_TRIAL_DEVICE` to that exact reviewed value. Deploy the tested revision.
   One adapter is allowed at a time. Wait for the API and agent to reconnect. If the GPU was
   previously rejected, investigate it separately. These settings cannot undo a rejection.
5. For Radeon RX, enter **dedicated** VRAM in GiB. On Intel the field stays hidden. Choose **Allow one job** and confirm.
   Consent lasts at most 15 minutes including the run. Send promptly. Use **Stop agent**
   to revoke locally. Restarting never restores consent.
6. In the owner's **Machines** tab select **Send job** on that laptop and confirm the
   four-row example. In **Job activity** check for success, **Training result** and
   **Download verified artifact**. For the unchanged example with targets [2,4,6,8],
   20 epochs and learning rate 0.01, the calculated reference values are approximately
   weight 1.7583, bias 0.5584 and mean squared error 0.0751. Small rounding differences
   are expected. Record the job ID, reported device, metrics and result checksum.
7. Verify the laptop is still online but sharing has ended. A second run requires new
   consent. Repeat with cancellation and a deliberate disconnect. Check that Python stops,
   late results cannot be uploaded and no work is replayed. A lost lease can enter
   RETRY_WAIT. Cancel that job before submitting a new one. Remove the device approval
   after the test and keep expiry enabled until every active lease is reconciled.

## Private transport

The agent initiates outbound HTTPS only. POST /api/v1/presence/trial accepts a maximum
32 KiB JSON body and a distinct signed proof over the node, timestamp and exact body hash.
Open binds one random grant to the paired owner and approved adapter. Polling every five
seconds refreshes a 30-second pickup window. Submission reserves that grant once, before
input staging. The server sends only the verified request.json and a fenced lease.
The agent checks the adapter again and requests running authorization before launching
the fixed recipe. Renewal checks continue during startup and training. A failed check
cancels the runner. The server checks ownership, approval, cancellation, deadline, lease,
result schema and digest before completing the job. Result retrieval remains owner-only.
