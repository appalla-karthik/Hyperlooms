const byId = (id) => document.getElementById(id);
const set = (id, value) => { byId(id).textContent = value; };
const date = (value) => value ? new Date(value).toLocaleString() : "Never";

function renderGPU(gpu) {
  const row = document.createElement("div");
  row.className = "gpu";
  const info = document.createElement("div");
  const name = document.createElement("div");
  name.className = "gpu-name";
  name.textContent = gpu.model;
  const id = document.createElement("div");
  id.className = "gpu-id";
  id.textContent = gpu.uuid;
  const spec = document.createElement("div");
  spec.className = "gpu-spec";
  spec.textContent = gpu.executionBackend === "EXECUTION_BACKEND_WINDOWS_DIRECTML"
    ? `${(gpu.vramBytes / 1073741824).toFixed(1)} GiB claimed VRAM / Driver ${gpu.driverVersion} / DirectML ${gpu.runtimeVersion}`
    : `${(gpu.vramBytes / 1073741824).toFixed(1)} GiB VRAM / Driver ${gpu.driverVersion} / CUDA ${gpu.cudaVersion}`;
  info.append(name, id, spec);
  const badge = document.createElement("span");
  badge.className = "gpu-status";
  badge.textContent = "DETECTED";
  row.append(info, badge);
  return row;
}

function renderExperimentalGPU(gpu) {
  const row = document.createElement("div");
  row.className = "gpu";
  const info = document.createElement("div");
  const name = document.createElement("div");
  name.className = "gpu-name";
  name.textContent = gpu.name;
  const detail = document.createElement("div");
  detail.className = "gpu-spec";
  detail.textContent = `Driver ${gpu.driverVersion || "unknown"} / Hardware ${gpu.hardwareIdHash} / ${gpu.discreteCandidate ? "discrete candidate" : "integrated or unknown"}`;
  info.append(name, detail);
  const badge = document.createElement("span");
  badge.className = "gpu-status";
  badge.textContent = "NOT QUALIFIED";
  row.append(info, badge);
  return row;
}

function render(data) {
  if (data.nodeId) {
    byId("pair-form").hidden = true;
    byId("manual-setup").hidden = true;
    byId("pair-code").value = "";
    set("pair-status", data.connection === "connected"
      ? "Online. This PC is connected to the owner dashboard."
      : "Paired. Waiting for a secure connection to the owner dashboard.");
  }
  const connection = data.connection.replaceAll("_", " ");
  set("connection-label", connection === "not configured" ? "Not configured" : connection.charAt(0).toUpperCase() + connection.slice(1));
  byId("connection-badge").className = `status-badge ${data.connection === "disconnected" ? "disconnected" : data.connection === "not_configured" ? "not-configured" : data.connection === "connected" ? "connected" : ""}`;
  set("agent-id", data.agentId);
  set("agent-version", `Version ${data.version}`);
  set("node-id", data.nodeId || "Not enrolled");
  set("control-plane", data.controlPlane || "Not configured");
  set("readiness", data.connection === "not_configured" ? "Local service only" : data.ready && data.connection === "connected" ? "Connected" : "Not ready");
  set("last-connected", date(data.lastConnected));
  set("heartbeat-detail", date(data.lastHeartbeat));
  set("last-heartbeat", data.lastHeartbeat ? `Heartbeat ${date(data.lastHeartbeat)}` : "No heartbeat yet");
  set("certificate-expiry", data.certificateExpiresAt ? date(data.certificateExpiresAt) : "Not installed");
  const certificateWarning = byId("certificate-warning");
  const expiry = data.certificateExpiresAt ? new Date(data.certificateExpiresAt).getTime() : NaN;
  const hoursRemaining = (expiry - Date.now()) / 3_600_000;
  certificateWarning.hidden = !Number.isFinite(hoursRemaining) || hoursRemaining > 24;
  if (!certificateWarning.hidden) {
    set("certificate-warning-message", hoursRemaining <= 0
      ? "This device certificate has expired. The operator must stage a replacement before this PC can authenticate again. Do not delete the device identity."
      : "This device certificate expires within 24 hours. Arrange a trusted operator rotation before it expires; connection alone will not renew it.");
  }

  const list = byId("gpu-list");
  list.replaceChildren();
  const gpus = Array.isArray(data.gpus) ? data.gpus : [];
  set("gpu-count", `${gpus.length} detected`);
  if (gpus.length) {
    gpus.forEach((gpu) => list.append(renderGPU(gpu)));
  } else {
    const empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = experimentalText(data);
    list.append(empty);
  }

  const experimental = Array.isArray(data.experimentalGpus) ? data.experimentalGpus : [];
  byId("experimental-hardware").hidden = experimental.length === 0;
  const experimentalList = byId("experimental-gpu-list");
  experimentalList.replaceChildren();
  experimental.forEach((gpu) => experimentalList.append(renderExperimentalGPU(gpu)));

  const diagnostic = byId("diagnostic");
  diagnostic.hidden = !data.lastError && !data.hardwareError;
  set("diagnostic-message", [data.lastError, data.hardwareError].filter(Boolean).join(" / "));
  const events = byId("event-list");
  events.replaceChildren();
  const recent = Array.isArray(data.events) ? data.events.slice(-8).reverse() : [];
  if (!recent.length) {
    const empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = "No events yet.";
    events.append(empty);
  } else {
    recent.forEach((event) => {
      const row = document.createElement("div");
      row.className = "event";
      const kind = document.createElement("span");
      kind.className = "event-kind";
      kind.textContent = event.kind;
      const message = document.createElement("span");
      message.className = "event-message";
      message.textContent = event.message;
      const when = document.createElement("time");
      when.className = "event-time";
      when.dateTime = event.at;
      when.textContent = date(event.at);
      row.append(kind, message, when);
      events.append(row);
    });
  }
  set("next-message", data.connection === "not_configured"
    ? "Open Pairing and paste the code from the owner dashboard to connect this PC."
    : data.connection === "connected"
      ? "Secure reporting is active. Connection alone does not approve a GPU or enable jobs; check your owner dashboard for review and availability."
      : "The agent is retrying its outbound secure connection. Check the diagnostic above, certificate trust, and control-plane LAN reachability. GPU qualification is a separate step.");
}

function experimentalText(data) {
  return Array.isArray(data.experimentalGpus) && data.experimentalGpus.length
    ? "No execution-qualified GPU detected. Experimental AMD adapters are listed below."
    : "No supported NVIDIA GPU detected. The agent needs a compatible driver and nvidia-smi on PATH.";
}

let refreshing = false;
let stopping = false;
async function loadSetupProgress() {
  try {
    const response = await fetch("/api/setup/progress", { cache: "no-store" });
    if (!response.ok) throw new Error("Setup progress unavailable");
    const progress = await response.json();
    for (const step of progress.steps || []) {
      const row = byId(`progress-${step.id}`);
      if (!row) continue;
      row.dataset.state = step.state;
      row.querySelector("strong").textContent = step.title;
      row.querySelector("small").textContent = step.detail;
      row.querySelector(".progress-state").textContent = step.state.toUpperCase();
    }
  } catch {
    // The network badge already reports a console outage. Keep the last known steps.
  }
}
async function refresh() {
  if (refreshing || stopping) return;
  refreshing = true;
  byId("refresh-button").disabled = true;
  try {
    const response = await fetch("/api/status", { cache: "no-store" });
    if (!response.ok) throw new Error(`Status request failed (${response.status})`);
    render(await response.json());
    await loadSetupProgress();
    set("last-updated", `Updated ${new Date().toLocaleTimeString()}`);
  } catch {
    set("connection-label", "Console offline");
    byId("connection-badge").className = "status-badge disconnected";
    set("last-updated", "Status could not be refreshed");
  } finally {
    refreshing = false;
    byId("refresh-button").disabled = false;
  }
}

byId("refresh-button").addEventListener("click", refresh);
byId("stop-button").addEventListener("click", async () => {
  if (stopping || !window.confirm("Stop the provider agent on this PC? Any running job will be canceled. Restart it from the Hyperlooms Provider shortcut.")) return;
  const button = byId("stop-button");
  button.disabled = true;
  try {
    const response = await fetch("/api/agent/stop", {
      method: "POST",
      headers: { "X-Hyperlooms-Action": "stop-agent" },
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`Agent stop was rejected (${response.status}). Check the local log.`);
    stopping = true;
    byId("refresh-button").disabled = true;
    set("connection-label", "Stopping on this PC");
    set("last-updated", "Restart from the Hyperlooms Provider shortcut");
    set("next-message", "The local agent is stopping. Any running lease must expire or reconcile on the control plane. Open Hyperlooms Provider again to restart it.");
  } catch (error) {
    button.disabled = false;
    set("last-updated", error instanceof Error ? error.message : "Could not stop the agent.");
  }
});
function renderSetupReport(report) {
  const status = byId("setup-check-status");
  const details = byId("setup-check-details");
  status.className = `setup-check-status ${report.localGpuSmokePass ? "passed" : "failed"}`;
  status.textContent = report.localGpuSmokePass
    ? `Local GPU check passed on ${report.adapterName}. Enrollment and operator approval are still required.`
    : "Local GPU check did not pass. This machine cannot join the Windows test lane yet.";
  details.replaceChildren();
  const labels = { host_platform: "Host platform", amd_discovery: "AMD adapter", directml_smoke: "GPU compute", adapter_match: "Adapter match" };
  (Array.isArray(report.checks) ? report.checks : []).forEach((check) => {
    const item = document.createElement("div");
    item.className = "setup-check-item";
    const heading = document.createElement("strong");
    heading.textContent = `${check.passed ? "PASS" : "CHECK"} / ${labels[check.name] || check.name}`;
    const detail = document.createElement("span");
    detail.textContent = check.detail;
    item.append(heading, detail);
    details.append(item);
  });
}
let setupState = "not_run";
async function loadSetupCheck() {
  try {
    const response = await fetch("/api/setup/check", { cache: "no-store" });
    if (!response.ok) throw new Error(`Compatibility status unavailable (${response.status})`);
    const result = await response.json();
    setupState = result.state;
    if (result.state === "complete" && result.report) {
      renderSetupReport(result.report);
    } else if (result.state === "running") {
      byId("setup-check-status").className = "setup-check-status";
      set("setup-check-status", "Local GPU check is running. The result will appear here.");
      byId("setup-check-details").replaceChildren();
    } else {
      byId("setup-check-status").className = "setup-check-status";
      set("setup-check-status", "No compatibility result for this agent session yet.");
      byId("setup-check-details").replaceChildren();
    }
    return result.state;
  } catch {
    set("setup-check-status", "Could not read the compatibility result. Check the local agent log.");
    return "unavailable";
  }
}
async function performSetupCheck() {
  const button = byId("setup-check-button");
  const status = byId("setup-check-status");
  const details = byId("setup-check-details");
  button.disabled = true;
  setupState = "running";
  status.className = "setup-check-status";
  status.textContent = "Running a bounded local GPU calculation. This can take about a minute.";
  details.replaceChildren();
  try {
    const response = await fetch("/api/setup/check", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: "{}",
      cache: "no-store",
    });
    if (response.status === 409) {
      await loadSetupCheck();
      return;
    }
    if (!response.ok) throw new Error(`Compatibility check unavailable (${response.status})`);
    renderSetupReport(await response.json());
    setupState = "complete";
  } catch (error) {
    setupState = "unavailable";
    status.classList.add("failed");
    status.textContent = error instanceof Error ? error.message : "Compatibility check unavailable.";
  } finally {
    button.disabled = false;
  }
}
let setupCheckTask = Promise.resolve();
function runSetupCheck() {
  setupCheckTask = setupCheckTask.catch(() => {}).then(performSetupCheck);
  return setupCheckTask;
}
byId("setup-check-button").addEventListener("click", runSetupCheck);
async function loadPythonSelection() {
  try {
    const response = await fetch("/api/setup/runtime", { cache: "no-store" });
    if (response.status === 404) {
      byId("python-form").hidden = true;
      byId("python-status").hidden = true;
      byId("managed-runtime").hidden = true;
      byId("runtime-install-status").hidden = true;
      return false;
    }
    if (!response.ok) throw new Error("Runtime selection unavailable");
    const selection = await response.json();
    byId("python-path").value = selection.pythonPath || "";
    set("python-status", selection.pythonPath
      ? "Python runtime selected. Run the GPU check to verify it."
      : "No Python runtime selected. Local check will try python.exe on PATH.");
    return true;
  } catch {
    set("python-status", "Could not read runtime selection. Check the local agent log.");
    return false;
  }
}
let runtimeInstallState = "not_started";
async function loadRuntimeInstallStatus() {
  try {
    const response = await fetch("/api/setup/runtime/install", { cache: "no-store" });
    if (response.status === 404) {
      byId("managed-runtime").hidden = true;
      byId("runtime-install-status").hidden = true;
      return;
    }
    if (!response.ok) throw new Error("Managed runtime status unavailable");
    const result = await response.json();
    const previous = runtimeInstallState;
    runtimeInstallState = result.state;
    const status = byId("runtime-install-status");
    status.className = `setup-check-status ${result.state === "complete" ? "passed" : result.state === "failed" ? "failed" : ""}`;
    status.textContent = result.detail;
    const button = byId("runtime-install-button");
    button.disabled = result.state === "running" || result.state === "unavailable";
    button.firstChild.textContent = result.state === "selected" || result.state === "complete"
      ? "Verify runtime " : "Install runtime ";
    if (result.state === "complete" && previous === "running") {
      await loadPythonSelection();
      void runSetupCheck();
    }
  } catch {
    set("runtime-install-status", "Could not read managed runtime status. Check the local agent log.");
  }
}
byId("runtime-install-button").addEventListener("click", async () => {
  const alreadySelected = runtimeInstallState === "selected" || runtimeInstallState === "complete";
  const confirmation = alreadySelected
    ? "Verify the selected managed DirectML runtime? This does not enroll this PC or enable jobs."
    : "Install the private-preview DirectML runtime? This downloads about 230 MiB of pinned packages into your user profile and requires Python 3.11 x64. It does not enroll this PC or enable jobs.";
  if (!window.confirm(confirmation)) return;
  const button = byId("runtime-install-button");
  button.disabled = true;
  set("runtime-install-status", "Starting managed runtime setup.");
  try {
    const response = await fetch("/api/setup/runtime/install", {
      method: "POST",
      headers: { "X-Hyperlooms-Setup": "runtime-install" },
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`Runtime setup could not start (${response.status}). Check whether another setup action is running.`);
    runtimeInstallState = "running";
    await loadRuntimeInstallStatus();
  } catch (error) {
    byId("runtime-install-status").className = "setup-check-status failed";
    set("runtime-install-status", error instanceof Error ? error.message : "Runtime setup could not start.");
    button.disabled = false;
  }
});
byId("python-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = byId("python-save-button");
  button.disabled = true;
  set("python-status", "Saving selected runtime on this PC.");
  try {
    const response = await fetch("/api/setup/runtime", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ pythonPath: byId("python-path").value.trim() }),
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`Python selection rejected (${response.status}). Use an existing absolute path to python.exe.`);
    set("python-status", "Python path saved locally. Running a GPU check now.");
    await runSetupCheck();
  } catch (error) {
    set("python-status", error instanceof Error ? error.message : "Python selection failed.");
  } finally {
    button.disabled = false;
  }
});
byId("pair-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const input = byId("pair-code");
  const button = byId("pair-button");
  if (button.disabled) return;
  button.disabled = true;
  input.disabled = true;
  set("pair-status", "Verifying the owner and creating a local device key…");
  try {
    const response = await fetch("/api/setup/pair", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Hyperlooms-Action": "pair" },
      body: JSON.stringify({ code: input.value.trim() }),
    });
    if (!response.ok) {
      set("pair-status", await response.text());
      return;
    }
    input.value = "";
    byId("pair-form").hidden = true;
    byId("manual-setup").hidden = true;
    set("pair-status", "Paired. Waiting for a secure connection…");
    await refresh();
  } catch {
    set("pair-status", "Could not reach the local agent. Refresh its status before retrying.");
  } finally {
    button.disabled = false;
    input.disabled = false;
  }
});

byId("identity-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = byId("identity-button");
  const status = byId("identity-status");
  const output = byId("identity-output");
  const nodeId = byId("identity-node-id").value.trim();
  button.disabled = true;
  status.className = "setup-check-status";
  status.textContent = "Creating or verifying this PC's device request.";
  output.hidden = true;
  try {
    const response = await fetch("/api/setup/identity", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({ nodeId }),
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`Device request failed (${response.status}). Check the pending node ID and local agent log.`);
    const result = await response.json();
    byId("identity-csr").value = result.csrPem;
    byId("download-csr-button").dataset.nodeId = result.nodeId;
    output.hidden = false;
    status.classList.add("passed");
    status.textContent = "Device request ready. Only the public request is shown; the private key remains on this PC. The operator must sign and bind it before connection.";
  } catch (error) {
    status.classList.add("failed");
    status.textContent = error instanceof Error ? error.message : "Device request failed.";
  } finally {
    button.disabled = false;
  }
});
byId("download-csr-button").addEventListener("click", () => {
  const nodeId = byId("download-csr-button").dataset.nodeId;
  const csr = byId("identity-csr").value;
  if (!/^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(nodeId || "") ||
      !csr.startsWith("-----BEGIN CERTIFICATE REQUEST-----")) {
    set("identity-status", "Create a valid public device request before downloading it.");
    return;
  }
  const url = URL.createObjectURL(new Blob([csr], { type: "application/pkcs10" }));
  const link = document.createElement("a");
  link.href = url;
  link.download = `hyperlooms-provider-${nodeId}.csr`;
  link.click();
  setTimeout(() => URL.revokeObjectURL(url), 60000);
});
byId("copy-csr-button").addEventListener("click", async () => {
  try {
    await navigator.clipboard.writeText(byId("identity-csr").value);
    byId("copy-csr-button").textContent = "Copied";
    setTimeout(() => { byId("copy-csr-button").textContent = "Copy request"; }, 2000);
  } catch {
    byId("identity-status").textContent = "Clipboard unavailable. Select and copy the public request manually.";
  }
});
byId("activation-file").addEventListener("change", async (event) => {
  const file = event.target.files?.[0];
  if (!file) return;
  const status = byId("activation-file-status");
  status.className = "setup-check-status";
  try {
    if (file.size < 1 || file.size > 48 * 1024) throw new Error("Activation file must be a nonempty JSON file under 48 KiB.");
    const bundle = JSON.parse(await file.text());
    const keys = Object.keys(bundle).sort().join(",");
    if (keys !== ["schemaVersion", "nodeId", "grpcAddress", "clientCertPem", "serverCaPem"].sort().join(",") ||
      bundle.schemaVersion !== 1 ||
      !/^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(bundle.nodeId) ||
      typeof bundle.grpcAddress !== "string" || bundle.grpcAddress.length > 255 ||
      typeof bundle.clientCertPem !== "string" || !bundle.clientCertPem.startsWith("-----BEGIN CERTIFICATE-----") ||
      typeof bundle.serverCaPem !== "string" || !bundle.serverCaPem.startsWith("-----BEGIN CERTIFICATE-----")) {
      throw new Error("Activation file format is invalid. Ask the trusted operator for a new provider-activation.json.");
    }
    byId("activation-node-id").value = bundle.nodeId;
    byId("activation-address").value = bundle.grpcAddress;
    byId("activation-cert").value = bundle.clientCertPem;
    byId("activation-ca").value = bundle.serverCaPem;
    status.classList.add("passed");
    status.textContent = "Public activation details loaded. Review the node ID and control-plane address, then select Activate connection. This PC verifies the certificate against its device key.";
  } catch (error) {
    status.classList.add("failed");
    status.textContent = error instanceof Error ? error.message : "Could not read the activation file.";
  } finally {
    event.target.value = "";
  }
});
byId("activation-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const button = byId("activation-button");
  const status = byId("activation-status");
  button.disabled = true;
  status.className = "setup-check-status";
  status.textContent = "Validating the signed certificate and this PC's device key.";
  try {
    const response = await fetch("/api/setup/activate", {
      method: "POST",
      headers: { "Content-Type": "application/json" },
      body: JSON.stringify({
        nodeId: byId("activation-node-id").value.trim(),
        grpcAddress: byId("activation-address").value.trim(),
        clientCertPem: byId("activation-cert").value.trim() + "\n",
        serverCaPem: byId("activation-ca").value.trim() + "\n",
      }),
      cache: "no-store",
    });
    if (!response.ok) throw new Error(`Connection setup rejected (${response.status}). Check the signed certificate, server CA, and node ID.`);
    status.classList.add("passed");
    status.textContent = "Connection configured. Waiting for an authenticated mTLS session; watch Network Session above. Jobs remain off.";
    byId("activation-cert").value = "";
    byId("activation-ca").value = "";
    await refresh();
  } catch (error) {
    status.classList.add("failed");
    status.textContent = error instanceof Error ? error.message : "Connection setup failed.";
  } finally {
    button.disabled = false;
  }
});
const navLinks = [...document.querySelectorAll(".nav-link")];
function updateActiveLink() {
  const selected = navLinks.find((link) => link.hash === window.location.hash) || navLinks[0];
  navLinks.forEach((link) => link.classList.toggle("active", link === selected));
}
window.addEventListener("hashchange", updateActiveLink);
updateActiveLink();
refresh();
void (async () => {
  const windowsSetup = await loadPythonSelection();
  if (windowsSetup) await loadRuntimeInstallStatus();
  const state = await loadSetupCheck();
  if (windowsSetup && state === "not_run") void runSetupCheck();
})();
setInterval(refresh, 3000);
setInterval(() => { if (setupState === "running") void loadSetupCheck(); }, 3000);
setInterval(() => { if (runtimeInstallState === "running") void loadRuntimeInstallStatus(); }, 3000);
