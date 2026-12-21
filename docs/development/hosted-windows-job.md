# One hosted Windows GPU job

This is a private rehearsal between trusted PCs. Only the embedded PyTorch linear regression
recipe can run. It runs under the signed-in Windows user without a sandbox. A result hash
checks transfer and storage integrity. It cannot prove that an untrusted PC used its GPU.

## Intel UHD 620 trial

On 21 December 2026 (IST), a requester used the hosted dashboard to send
`windows-directml-uhd620-linear-v1-test` to a separate Windows laptop running
agent `0.8.1-private`. The local check verified 256 computed values and matched
one Intel UHD Graphics 620 adapter. After device approval and local consent,
the job reached **Succeeded**. The owner downloaded the JSON result.

The sample fits `y = weight × x + bias` to the pairs (1, 2), (2, 4), (3, 6)
and (4, 8). It starts at zero and trains for 20 epochs at a learning rate of 0.01.

| Reported device | Weight | Bias | Mean squared error |
|---|---:|---:|---:|
| `directml` | 1.758315 | 0.558448 | 0.075109 |

From the repository root, replace the example path with the downloaded file.

```sh
python scripts/check-directml-sample.py "path/to/result.json"
```

The [checker](../../scripts/check-directml-sample.py) reproduced the three values
within 0.001 using standard Python. The dashboard checks the artifact digest,
while the checker compares the calculated numbers. Neither establishes which
physical device performed the work. This run did not test throughput, recovery
after disconnect, another GPU model or multi-machine training.

## Prepare the hosted service

1. Use the [Windows x64 private preview](../../agents/provider/packaging/windows/README.md)
   and verify its checksum. The original trial used **0.8.1-private**. Automatic Python setup starts with **0.9.0-private**.
2. Back up the **core** database before rolling out the MariaDB API revision. Flyway V3 adds
   the hosted_trials table. V4 registers the Intel sample and reserves zero dedicated
   memory on this shared-memory adapter. [V5](../../services/control-plane/src/main/resources/db/mariadb/V5__intel_directml_adapter_name.sql)
   updates the recipe digest for the Intel adapter name fix. Confirm that the
   [MariaDB service](render-core-mariadb.md) has applied both migrations.
   Keep scheduling, gRPC and LAN pairing off. No website, Keycloak or new storage settings
   are needed. Leave the device approval empty until the laptop has passed its checks.
3. For local validation, use the disposable MariaDB test described in the deployment guide.
   The integration tests use signed requests through Spring MVC and fixture result bytes.
   The Go tests use an HTTPS test server and a substitute runner. Neither is GPU evidence.

## On the trusted laptop

1. Use Windows x64 with a discrete AMD Radeon RX GPU or an Intel UHD Graphics 620 and at least 2 GiB free.
   Stop any older agent. Check the installer SHA-256 against the workflow checksum and
   install the unsigned private preview. Use a fresh dashboard code to pair **this laptop**
   if it has no hosted profile. Leave the other paired PC alone.
2. In **Compatibility**, choose **Set up automatically** and confirm the download
   (about 255 MiB). The agent installs its own Python, PyTorch and DirectML and
   runs the local check. If you already have a working runtime, **Run GPU check**
   reuses it. Stop if the check fails or selects the wrong adapter.
3. In **Private GPU session → Details for operator review**, compare the Node with the
   paired laptop, the GPU and its model with the local smoke report, and the recipe SHA-256
   with the reviewed release. Give the operator the **Operator device** value
   (`<node-uuid>:GPU-<adapter-uuid>`) privately. Keep device keys and profiles local.
4. On the existing Render **core API**, set `HYPERLOOMS_LEASE_EXPIRY_ENABLED=true` and
   `HYPERLOOMS_HOSTED_TRIAL_DEVICE` to that exact reviewed value. Deploy the tested revision.
   One adapter is allowed at a time. Wait for the API and agent to reconnect. If the GPU was
   previously rejected, investigate it separately. These settings cannot undo a rejection.
5. For Radeon RX, enter **dedicated** VRAM in GiB. On Intel the field stays hidden. Choose **Allow one job** and confirm.
   Consent lasts at most 15 minutes including the run. Send promptly. Use **Stop agent**
   to revoke locally. Restarting never restores consent.
6. In the owner's **Machines** tab select **Send job** on that laptop and confirm the
   four-row example. In **Job activity** check for success, **Training result** and
   **Download verified artifact**. For the unchanged example, run the
   [reference check](#intel-uhd-620-trial). Record the job ID, reported device,
   metrics and result checksum privately.
7. Verify the laptop is still online but sharing has ended. A second run requires new
   consent. Repeat with cancellation and a deliberate disconnect. Check that Python stops,
   late results cannot be uploaded and no work is replayed. A lost lease can enter
   RETRY_WAIT. Cancel that job before submitting a new one. Remove the device approval
   after the test and keep expiry enabled until every active lease is reconciled.

## If the machine is online but cannot take a job

| Symptom | Check |
|---|---|
| Online, GPU not reported | Pairing confirms presence. Check the local GPU result, operator approval and one-job consent separately. |
| Windows sees the Intel GPU but DirectML cannot match it | Use the tested agent and V5 recipe together. The older matcher could reject a driver name ending in a NUL character. |
| Allow one job fails after pairing again | Compare the full current **Operator device** with the approved value. Pairing again can change the node ID even if the GPU ID stays the same. Check Windows time, API health and outstanding jobs before retrying. |
| Send job is missing | Confirm the workspace, adapter approval and active consent. After a restart or expiry, check the GPU again and request fresh consent. |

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
