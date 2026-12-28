# Private digit recognition · 0.18–0.23 development build

One approved recipe can run on several GPU APIs. This is a development target
list. A built binary does not certify physical GPU support. The earlier
Windows Intel UHD 620 linear run is separate evidence.

| Increment | New path | Host prerequisite |
| --- | --- | --- |
| 0.18 | Automatic selection, model pin and local numerical check | A supported 64-bit desktop host with a working GPU driver |
| 0.19 | Windows x64 CUDA and GPU OpenCL | NVIDIA driver or an Intel/AMD GPU OpenCL implementation |
| 0.20 | Linux x64 CUDA, HIP and GPU OpenCL | glibc plus an NVIDIA driver, ROCm HIP with HIPRTC under /opt/rocm/lib, or a working GPU ICD |
| 0.21 | Apple Silicon arm64 Metal | macOS with a working Metal device |
| 0.22 | Linux arm64 CUDA, experimental Jetson path | glibc-based Jetson OS with a compatible CUDA driver and PTX JIT |
| 0.23 | Reviewed private offers, recipe-specific picker, inputs, replay and download | Matching API, MariaDB V12, web and provider builds |

The worker uses installed driver libraries. No separate Python, CUDA SDK,
compiler command, Docker daemon or global PATH edits are needed for this recipe.
The installer does not change drivers, install JetPack, grant administrator
rights or replace system software. Missing components mean no offer. Native
macOS Intel, CPU execution and arbitrary programs are outside this experiment.
Linux NVIDIA container qualification and Windows DirectML regression remain
separate. The new worker is a short-lived process under the user's account.
It is not a sandbox. Use only trusted, owner-controlled devices and public data.
Keep the native recipe out of cross-account Circle offers.

## Combined rehearsal

1. Back up the target database, drain active work and rehearse migration V12
   on a disposable MariaDB copy. Update the API before the site and agents.
   Verify that existing DirectML offers and operator decisions still work.
2. For a release build run `python scripts/package-provider.py` on a build host
   with Go. Pick the matching archive under dist, compare SHA-256, extract
   and run hyperlooms-launcher.exe (Windows), start.sh (Linux), or
   Start.command (Apple Silicon). The test packages are unsigned. Follow
   local application security policy. Do not disable OS security controls.
   The agent also runs directly in a terminal. Open the local console at
   http://127.0.0.1:9091/#setup on the provider.
3. In Compatibility select **Set up digit recognition**. Let the local check
   verify 640 GPU distances on 64 images including altered glyphs. The
   automatic picker prefers CUDA, Metal, HIP, then GPU OpenCL where available.
   A failed calculation, missing driver or timeout cannot turn into a CPU job.
   The CLI equivalent is `hyperlooms-agent native-gpu-check`. Record the OS,
   adapter, driver, backend, elapsed time and result for each hardware test.
4. Use **Start registration** or **Submit GPU for review**. Confirm the account,
   have an operator compare the report and approve, then allow one private job.
   A node has one current reviewed profile. Switching between native digits
   and DirectML replaces that report and requires fresh approval. Check other
   jobs have drained first. Consent lasts for one job or 15 minutes.
5. In the owner's dashboard choose **New workload → Digit recognition**.
   Only active private slots matching the recipe should appear. The Machines
   view retains unavailable devices for diagnostics. Start with the sample
   or import a UTF-8 JSON file up to 4096 bytes. Use 1–64 strings of 35
   binary pixels, row-major from top left, 1 for ink. Example for a two

   ```json
   {"images":["01110100010000100010001000100011111"]}
   ```

6. Check the three defaults give 2, 5, 8 in order. Change a pixel, repeat,
   download the predictions CSV and compare with the archived JSON. The
   model chooses the closest of ten fixed glyphs by Hamming distance with
   lowest-digit tie breaking. It cannot classify photos or general handwriting.
   The API replays every prediction against the verified input. Agreement does
   not prove GPU identity, honest accounting or performance.
7. Try a different account, an expired offer, the wrong recipe, an invalid
   image, 65 images, a driver change, stop during execution and a stale result.
   Each must be blocked. Verify stale offers disappear and that the original
   owner alone can download the result. Recheck DirectML and Circle separately.
   Test the original Nano and Orin independently. An arm64 build alone is
   insufficient. Record failure cases before qualifying any model.

## Compute Passport and matching

The owner sees the reported GPU, workload family, review status, current
offer and prior outcomes. History describes the past. The API performs the
authorization. It checks ownership, current approval, GPU and runtime evidence,
recipe and backend, memory policy, heartbeat, one-use permission and expiry.
The agent binds the selected driver and adapter again before GPU work. Inventory
identifiers can be logical device indices where hardware UUIDs are unavailable.
No dedicated memory claim is inferred from shared system RAM.

A 64-image qualification permits only this tiny bounded task. It confers no
training capability. Beyond the limit the service rejects the request. It
does not split the data, buy capacity or send pixels to another account.
Any larger model needs its own reviewed recipe, memory limits, independent
qualification and input policy. Circle credits remain restricted to existing
verified Circle batches. There is no fee or credit movement for this recipe.
