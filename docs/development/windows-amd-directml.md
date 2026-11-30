# Windows AMD DirectML compatibility experiment

This is an **experimental Windows test lane**, not a public provider release. It targets a native Windows laptop with a discrete AMD Radeon RX GPU (initially the operator's RX 6500M). The agent's Windows preflight and local console enumerate healthy AMD display adapters through `Win32_VideoController`; the dedicated adapter is only a *candidate*. WMI's `AdapterRAM` is a 32-bit hint, not verified VRAM. An enrolled capability hello can include one DirectML GPU only behind explicit Windows execution opt-in, a matching DirectML smoke, and an operator-supplied memory claim. That report still needs independent operator approval and an explicit availability transition before scheduling.

The fixed Go-embedded Python recipe uses PyTorch with DirectML. It selects exactly one `AMD Radeon ... RX ...` DirectML device, avoiding the integrated Radeon adapter, runs a 256-value tensor-square smoke, then can run the same bounded linear-regression input contract as the CUDA recipe. The result says `device: directml`; the server now checks that against a matching DirectML lease. A kill-on-close Windows Job Object terminates agent-owned descendants on agent exit; a native Windows subprocess test passed, but the RX host still needs a witnessed crash/stop rehearsal. The Python process is **not sandboxed**. Do not send untrusted workload data to `directml-run`, and do not enable the remote test gate for public providers. See the [remote execution stages](windows-remote-execution-plan.md).

## Try it on the AMD laptop

Use PowerShell in a copy of this repository, starting in its root directory. Install Python 3.11. Build the Windows agent with Go, or copy the unsigned development executable from `agents/provider/dist/hyperlooms-agent-windows-amd64.exe` in the development workspace. `torch-directml` installs PyTorch and may take substantial disk space; this is a tiny *workload*, not a tiny package download. Do not install it on the storage-constrained Jetson.

```powershell
cd .\agents\provider
py -3.11 -m venv .venv-directml
.\.venv-directml\Scripts\python.exe -m pip install --upgrade pip
.\.venv-directml\Scripts\python.exe -m pip install torch-directml
$env:HYPERLOOMS_DIRECTML_PYTHON = (Resolve-Path .\.venv-directml\Scripts\python.exe).Path
.\dist\hyperlooms-agent-windows-amd64.exe preflight
.\dist\hyperlooms-agent-windows-amd64.exe directml-smoke
.\dist\hyperlooms-agent-windows-amd64.exe directml-recipe
.\dist\hyperlooms-agent-windows-amd64.exe directml-run ..\..\workloads\recipes\linear-regression-v1\example-request.json
```

If Go is installed in that checkout instead, replace each `./dist/...exe` invocation with `go run ./cmd/hyperlooms-agent` followed by the same argument. The executable is not a signed release or an installer.

`preflight` prints the experimental AMD inventory and exits 1 **by design**, even if discovery succeeds. `directml-smoke` must print `backend: directml`, `verifiedValues: 256`, and the RX adapter name. `directml-run` must print bounded JSON with `device: directml`, the configured epoch count, learned weights, bias, and mean-squared error. If the smoke fails, save its exact error and the `preflight` JSON; do not treat a CPU fallback as a pass. Even a passing DirectML tensor check is not by itself a utilization measurement or isolation proof. No control plane or enrollment is needed for these local checks. The agent's loopback console at `http://127.0.0.1:9091/` also displays the experimental inventory when the normal agent process is running; it is informational, not a start-job button.

## What remains before calling Windows remote execution verified

1. Witness both local commands on the actual RX 6500M, confirm the selected adapter, and verify the trained result numerically.
2. Design and qualify an isolation boundary for untrusted requester data on Windows. A native Python child process alone is insufficient; Docker's Linux/NVIDIA runtime cannot be reused unchanged.
3. Repeat the backend-aware scheduler/result checks, already covered by live PostgreSQL integration tests, through actual mTLS transport and S3 on the RX host. The embedded script is digest-pinned, but the Windows process/agent package is not signed or sandboxed.
4. Witness lease start/renewal/stop, scoped artifact read, bounded result upload, and requester download on the real Windows host. The Job Object subprocess test is not a substitute for a full agent-crash and child-process cleanup rehearsal on that host.
5. Run a witnessed one-provider/one-requester remote job and deliberately test disconnect, stale tokens, stop, and crash recovery before considering any broader Windows provider support.

Microsoft's [PyTorch with DirectML setup](https://learn.microsoft.com/en-us/windows/ai/directml/gpu-pytorch-windows) and [DirectML repository](https://github.com/microsoft/DirectML/tree/master/PyTorch) describe the Windows backend. Compatibility with this particular GPU and driver must be measured on that laptop, not inferred from its model name.
