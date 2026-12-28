const byId = (id) => document.getElementById(id);
const set = (id, value) => {
  byId(id).textContent = value;
};
const date = (value) => (value ? new Date(value).toLocaleString() : "Never");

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
  spec.textContent =
    gpu.executionBackend === "EXECUTION_BACKEND_WINDOWS_DIRECTML"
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
  detail.textContent = `Driver ${gpu.driverVersion || "unknown"} / Hardware ${gpu.hardwareIdHash} / ${gpu.sharedCandidate ? "shared memory · fixed sample only" : gpu.discreteCandidate ? "discrete candidate" : "integrated or unknown"}`;
  info.append(name, detail);
  const badge = document.createElement("span");
  badge.className = "gpu-status";
  badge.textContent = "NOT QUALIFIED";
  row.append(info, badge);
  return row;
}

let latestEvents = [];
function renderEvents() {
  const list = byId("event-list");
  const overview = document.body.dataset.view === "overview";
  const query = overview ? "" : byId("filter-events").value.trim().toLowerCase();
  const events = overview
    ? latestEvents.slice(0, 3)
    : latestEvents.filter((e) => (e.kind + " " + e.message).toLowerCase().includes(query));
  list.replaceChildren();
  if (!events.length) {
    const empty = document.createElement("p");
    empty.className = "empty";
    empty.textContent = query ? "No matching events." : "No events yet.";
    list.append(empty);
  }
  for (const event of events) {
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
    list.append(row);
  }
}
function ask(title, info, action) {
  drawer.close();
  const dialog = byId("confirm");
  set("confirm-title", title);
  set("confirm-info", info);
  set("proceed", action);
  dialog.returnValue = "";
  dialog.showModal();
  return new Promise((resolve) =>
    dialog.addEventListener("close", () => resolve(dialog.returnValue === "ok"), { once: true }),
  );
}
byId("dismiss").addEventListener("click", () => byId("confirm").close("cancel"));
byId("proceed").addEventListener("click", () => byId("confirm").close("ok"));

function showOffline(message) {
  byId("trial-panel").hidden = true;
  byId("agent-health").dataset.state = "error";
  set("agent-health-text", stopping ? "Stopping" : "Agent offline");
  set("connection-label", "Offline");
  byId("connection-badge").className = "status-badge disconnected";
  set("readiness", "Unknown");
  if (byId("manual-setup").hidden) {
    byId("pair-status").className = "setup-check-status";
    set("pair-status", "Connection status unavailable while the local agent is offline.");
  }
  set("offline", message);
  byId("offline").hidden = false;
  set("last-updated", "Live status paused");
  set("progress-count", "Unavailable");
  set("gpu-total", "—");
  set("compute-label", "—");
  set("last-heartbeat", "—");
  for (const row of document.querySelectorAll(".steps li")) {
    row.dataset.state = "pending";
    row.querySelector(".progress-state").textContent = "Unknown";
  }
}

function render(data) {
  if (trialAgent?.nodeId && !data.nodeId) {
    window.location.reload();
    return;
  }
  trialAgent = data;
  renderTrial();
  byId("offline").hidden = true;
  byId("agent-health").dataset.state = "ready";
  set("agent-health-text", "Agent running");
  byId("workspace-actions").hidden = !data.canChangeWorkspace;
  const sharing = Boolean(data.trialUntil);
  byId("switch-workspace").disabled = byId("unpair").disabled = sharing;
  set("workspace-hint", sharing
    ? "Wait for the current sharing session to finish before disconnecting."
    : "Use a code from a trusted workspace. Switching keeps GPU sharing off.");
  set("pair-link-text", data.nodeId ? "Connection details" : "Pair this PC");
  set("pairing-title", data.nodeId ? "Workspace connection" : "Connect this PC");

  if (data.nodeId) {
    byId("pair-form").hidden = true;
    byId("manual-setup").hidden = true;
    byId("pair-code").value = "";
    byId("pair-status").className =
      data.connection === "connected" ? "setup-check-status passed" : "setup-check-status";
    set(
      "pair-status",
      data.connection === "connected"
        ? "Online. This PC is connected to the owner dashboard."
        : "Paired. Waiting for a secure connection to the owner dashboard.",
    );
  }
  const connection = data.connection.replaceAll("_", " ");
  set(
    "connection-label",
    connection === "not configured"
      ? "Not paired"
      : connection.charAt(0).toUpperCase() + connection.slice(1),
  );
  byId("connection-badge").className =
    `status-badge ${data.connection === "disconnected" ? "disconnected" : data.connection === "not_configured" ? "not-configured" : data.connection === "connected" ? "connected" : ""}`;
  set("agent-id", data.agentId);
  set("agent-version", `Version ${data.version}`);
  set("node-id", data.nodeId || "Not enrolled");
  const hosted = data.controlPlane?.startsWith("https://");
  set("connection-transport", hosted ? "HTTPS / signed heartbeat" : "Outbound gRPC / mTLS");
  set("control-plane", data.controlPlane || "Not configured");
  set(
    "readiness",
    data.connection === "not_configured"
      ? "Local service only"
      : data.ready && data.connection === "connected"
        ? "Connected"
        : "Not ready",
  );
  set("last-connected", date(data.lastConnected));
  set("heartbeat-detail", date(data.lastHeartbeat));
  set(
    "last-heartbeat",
    data.lastHeartbeat ? new Date(data.lastHeartbeat).toLocaleTimeString() : "Never",
  );
  set(
    "certificate-expiry",
    hosted ? "Local device key" : data.certificateExpiresAt ? date(data.certificateExpiresAt) : "Not installed",
  );
  const certificateWarning = byId("certificate-warning");
  const expiry = data.certificateExpiresAt ? new Date(data.certificateExpiresAt).getTime() : NaN;
  const hoursRemaining = (expiry - Date.now()) / 3_600_000;
  certificateWarning.hidden = !Number.isFinite(hoursRemaining) || hoursRemaining > 24;
  if (!certificateWarning.hidden) {
    set(
      "certificate-warning-message",
      hoursRemaining <= 0
        ? "This device certificate has expired. The operator must stage a replacement before this PC can authenticate again. Do not delete the device identity."
        : "This device certificate expires within 24 hours. Arrange a trusted operator rotation before it expires; connection alone will not renew it.",
    );
  }

  const list = byId("gpu-list");
  list.replaceChildren();
  const gpus = Array.isArray(data.gpus) ? data.gpus : [];
  set("gpu-total", String(gpus.length));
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
  latestEvents = Array.isArray(data.events) ? [...data.events].reverse() : [];
  renderEvents();
  set(
    "next-message",
    data.connection === "not_configured"
      ? "To register your own PC, open Compatibility and pass the GPU check. Use Pairing only for a trusted workspace invitation."
      : data.connection === "connected"
        ? "Secure reporting is active. Connection alone does not approve a GPU or enable jobs; check your owner dashboard for review and availability."
        : "The agent is retrying its outbound secure connection. Check the diagnostic, certificate trust and LAN access. GPU qualification is a separate step.",
  );
}

function experimentalText(data) {
  return Array.isArray(data.experimentalGpus) && data.experimentalGpus.length
    ? "Local DirectML adapters are listed below. Check Machines in the dashboard for registered GPUs."
    : "No supported GPU reported. You can still pair this PC and verify the connection.";
}

let refreshing = false;
let stopping = false;
async function loadSetupProgress() {
  try {
    const response = await fetch("/api/setup/progress", { cache: "no-store" });
    if (!response.ok) throw new Error("Setup progress unavailable");
    const progress = await response.json();
    if (stopping || !byId("offline").hidden) return;
    const steps = progress.steps || [];
    const labels = {
      complete: "Passed",
      pending: "Not run",
      attention: "Needs review",
      observed: "Detected",
      running: "Running",
    };
    const compute = steps.find((step) => step.id === "compute");
    set("compute-label", labels[compute?.state] || "Unknown");
    set(
      "progress-count",
      steps.filter((step) => step.state === "complete").length + " of " + steps.length + " complete",
    );
    for (const step of steps) {
      const row = byId(`progress-${step.id}`);
      if (!row) continue;
      row.dataset.state = step.state;
      row.querySelector("strong").textContent = step.title;
      row.querySelector("a").title = step.detail;
      row.querySelector(".progress-state").textContent =
        step.state === "attention" ? "Check" : step.state;
    }
  } catch {
    if (stopping || !byId("offline").hidden) return;
    set("compute-label", "Unknown");
    set("progress-count", "Last known state");
  }
}
async function refresh() {
  if (refreshing || stopping) return;
  refreshing = true;
  byId("refresh-button").disabled = true;
  try {
    const response = await fetch("/api/status", { cache: "no-store" });
    if (!response.ok) throw new Error(`Status request failed (${response.status})`);
    const snapshot = await response.json();
    if (stopping) return;
    render(snapshot);
    await loadSetupProgress();
    if (stopping) return;
    set("last-updated", `Updated ${new Date().toLocaleTimeString()}`);
  } catch {
    if (!stopping)
      showOffline(
        "The local agent is unreachable. Details shown below may be stale. Restart Hyperlooms Provider to reconnect.",
      );
  } finally {
    refreshing = false;
    byId("refresh-button").disabled = stopping;
  }
}

byId("refresh-button").addEventListener("click", refresh);
byId("stop-button").addEventListener("click", async () => {
  if (
    stopping ||
    !(await ask(
      "Stop agent?",
      "Any running job on this PC will be canceled. Use the Hyperlooms Provider shortcut to restart the agent.",
      "Stop agent",
    ))
  )
    return;
  const button = byId("stop-button");
  button.disabled = true;
  try {
    const response = await fetch("/api/agent/stop", {
      method: "POST",
      headers: { "X-Hyperlooms-Action": "stop-agent" },
      cache: "no-store",
    });
    if (!response.ok)
      throw new Error(`Agent stop was rejected (${response.status}). Check the local log.`);
    stopping = true;
    byId("refresh-button").disabled = true;
    showOffline(
      "Agent stopping. Open Hyperlooms Provider again to restart it. The owner dashboard may take up to 90 seconds to show this PC offline.",
    );
  } catch (error) {
    button.disabled = false;
    set("last-updated", error instanceof Error ? error.message : "Could not stop the agent.");
  }
});
let trialAgent;
let checkedAdapter;
let registration;
let registering = false;
function renderRegistration() {
  const allowed = !trialAgent.nodeId || trialAgent.controlPlane?.startsWith("https://");
  byId("registration-panel").hidden = !allowed;
  const valid = Boolean(checkedAdapter && !trialAgent.trialUntil);
  const current = registration?.phase || "start";
  byId("registration-memory").hidden = !valid || checkedAdapter.sharedMemory || current !== "start";
  for (const action of ["start", "check", "finish", "cancel"]) {
    const button = byId("registration-" + action);
    button.hidden = action === "cancel" ? current === "start" : action !== current;
    button.disabled = registering || (!valid && action !== "cancel");
  }
  byId("registration-login").hidden = current !== "check";
  set("registration-start", trialAgent.nodeId ? "Submit GPU for review" : "Start registration");
  set("registration-info", valid
    ? checkedAdapter.adapterName + " · Confirm your own account to submit the GPU check for review. Sharing stays off."
    : trialAgent.trialUntil ? "Wait for sharing to end before registering." : "Pass the GPU check in Compatibility to register this PC.");
}
for (const action of ["start","check","finish","cancel"]) {
  byId("registration-" + action).addEventListener("click", async () => {
    if (registering || stopping) return;
    const gib = checkedAdapter?.sharedMemory ? 0 : byId("registration-gib").valueAsNumber;
    if (action === "start" && (!Number.isInteger(gib) || gib < (checkedAdapter?.sharedMemory ? 0 : 1) || gib > 64)) {
      set("registration-status","Enter the dedicated memory in GiB.");
      return;
    }
    registering = true;
    renderRegistration();
    set("registration-status","Working…");
    try {
      const response = await fetch("/api/setup/register", {
        method:"POST", headers:{"Content-Type":"application/json","X-Hyperlooms-Action":"register-pc"},
        body:JSON.stringify({action, challenge:registration?.challenge, gpu:checkedAdapter?.gpuUuid,
          node:trialAgent.nodeId || "", gib:action === "start" ? gib : 0}),
      });
      if (!response.ok) {
        set("registration-status",await response.text());
        return;
      }
      if (action === "start") {
        const {challenge} = await response.json();
        registration = {phase:"check",challenge};
        byId("registration-login").href = "https://hyperlooms.adrsk.com/register#" + challenge;
        set("registration-status","Match " + challenge.slice(0,10).toUpperCase() + " in the browser, confirm there, then return here and check your account.");
      } else if (action === "check") {
        const {account} = await response.json();
        registration.phase = "finish";
        set("registration-status","Register this PC to " + account + "? Cancel if this is not your account.");
      } else {
        registration = undefined;
        set("registration-status",action === "finish" ? "Report submitted. Check Machines in your dashboard for the review decision." : "Registration cancelled.");
        await refresh();
      }
    } catch {
      set("registration-status","Could not reach this agent. Refresh and try again.");
    } finally {
      registering = false;
      renderRegistration();
    }
  });
}
function renderTrial() {
  const data = trialAgent;
  if (!data?.trialSupported) return;
  renderRegistration();
  const active = Boolean(data.trialUntil);
  const paused = Boolean(data.trialPauseId);
  const pause = byId("pause-sharing");
  pause.hidden = paused ? active : !active || !data.trialId || !data.controlPlane?.startsWith("https://");
  pause.disabled = Boolean(data.trialStopping);
  pause.textContent = paused ? "Resume" : data.trialAccepted ? "Pause after this job" : "Pause sharing";
  for (const id of ["stop-sharing", "stop-sharing-nav"]) {
    const button = byId(id);
    button.hidden = !active || !data.trialId;
    button.disabled = Boolean(data.trialStopping);
  }
  const hosted = data.controlPlane?.startsWith("https://");
  const lastJob = data.events?.findLast((event) => event.kind === "job");
  document.body.dataset.sharing = active ? "on" : "off";
  byId("trial-panel").hidden = !data.nodeId;
  const shared = Boolean(checkedAdapter?.sharedMemory);
  byId("trial-vram").hidden = shared;
  byId("trial-vram").disabled = shared;
  document.querySelector('label[for="trial-vram"]').hidden = shared;
  const eligible = data.connection === "connected" && data.ready && checkedAdapter && !active && !paused && (!shared || hosted);
  byId("trial-form").hidden = !eligible;
  byId("circle-start").hidden = !hosted || checkedAdapter?.runtimeTarget === "digits";
  byId("trial-start").title = "Only your own workspace";
  byId("trial-evidence").hidden = !checkedAdapter;
  set(
    "trial-identifiers",
    "Node: " + data.nodeId + "\nGPU: " + checkedAdapter?.gpuUuid + "\nRecipe: " + (checkedAdapter?.recipeDigest || data.recipeDigest) +
      (hosted && checkedAdapter ? "\nDriver: " + checkedAdapter.driverVersion : ""),
  );
  set(
    "trial-label",
    data.trialStopping ? "Stopping…" : paused ? (active ? "Finishing one job" : "Paused") :
      active ? "Allowed until " + new Date(data.trialUntil * 1000).toLocaleTimeString() : "Sharing off",
  );
  if (hosted && lastJob && byId("trial-message").dataset.event !== lastJob.at) {
    byId("trial-message").dataset.event = lastJob.at;
    set("trial-message", active ? "" : lastJob.message);
  }
  set(
    "trial-info",
    paused && !data.trialStopping
      ? active
        ? "Only the accepted job can finish. Stop sharing cancels it now."
        : "Sharing is off. Resume unlocks the controls. You still choose whether to allow a job."
      : active
      ? hosted
        ? (data.trialStopping ? "Stopping local work and withdrawing the offer…" : lastJob?.message || "Requesting permission for this PC.")
        : "One DirectML job allowed. Stop sharing cancels this session and keeps the PC paired."
      : eligible
        ? checkedAdapter.adapterName +
          (checkedAdapter.runtimeTarget === "digits" ? " · Private digit recognition. Allow up to 64 public 5 × 7 images within 15 minutes." : shared
            ? " · Shared memory. Allow one fixed sample within 15 minutes (4 rows, 20 training rounds)."
            : " · Allow one linear regression job within 15 minutes. Enter only dedicated VRAM.")
        : shared && !hosted
          ? "Register this PC with your Hyperlooms account first."
          : "Connect to the workspace and pass a GPU check below.",
  );
}
byId("pause-sharing").addEventListener("click", async () => {
  const id = trialAgent?.trialPauseId || trialAgent?.trialId;
  if (!id || trialAgent.trialStopping) return;
  const action = trialAgent.trialPauseId ? "resume" : "pause";
  byId("pause-sharing").disabled = true;
  try {
    const response = await fetch("/api/setup/trial/" + action, {
      method: "POST",
      headers: { "X-Hyperlooms-Action": action + "-sharing", "X-Hyperlooms-Trial": id },
      signal: AbortSignal.timeout(5000),
    });
    if (!response.ok) set("trial-message", await response.text());
    await refresh();
  } catch {
    set("trial-message", "Change unconfirmed. Refresh status or use Stop sharing.");
    byId("pause-sharing").disabled = false;
  }
});
async function stopSharing() {
  const id = trialAgent?.trialId;
  if (!id || trialAgent.trialStopping) return;
  byId("stop-sharing").disabled = byId("stop-sharing-nav").disabled = true;
  set("trial-label", "Stopping…");
  try {
    const response = await fetch("/api/setup/trial/stop", {
      method: "POST",
      headers: { "X-Hyperlooms-Action": "stop-sharing", "X-Hyperlooms-Trial": id },
      signal: AbortSignal.timeout(5000),
    });
    if (!response.ok) set("trial-message", await response.text());
    await refresh();
  } catch {
    set("trial-message", "Stop unconfirmed. Use Stop agent if sharing is still active.");
    byId("stop-sharing").disabled = byId("stop-sharing-nav").disabled = false;
  }
}
byId("stop-sharing").addEventListener("click", stopSharing);
byId("stop-sharing-nav").addEventListener("click", stopSharing);
byId("trial-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  if (!checkedAdapter || !trialAgent || stopping) return;
  const circle = event.submitter?.id === "circle-start";
  const selected = checkedAdapter;
  if (circle && selected.runtimeTarget === "digits") return;
  const grant = {
    ...(circle ? { circle: "preview" } : {}),
    nodeId: trialAgent.nodeId,
    gpuUuid: checkedAdapter.gpuUuid,
    vramGiB: checkedAdapter.sharedMemory ? 0 : byId("trial-vram").valueAsNumber,
  };
  if (
    !(await ask(
      circle ? "Share with Preview Circle?" : "Allow one GPU job?",
      circle
        ? "Allow one built-in 4-row calculation, alone or as one part of a batch. The requester receives the result. A verified batch part earns one internal test credit with no cash value. Members see your GPU model and memory. Windows AppContainer needs the managed runtime and 2 GiB free. Sharing ends after one calculation or 15 minutes. Use only with trusted members."
        : checkedAdapter.runtimeTarget === "digits"
          ? "One private job of up to 64 small binary images. The built-in classifier runs under your account without a sandbox. Your workspace receives the GPU report and predictions. Consent expires in 15 minutes."
          : "Only allow a job from a workspace you trust. The built-in training script runs as your Windows user, without a sandbox. The workspace receives your GPU report and the result. Sharing ends after one job, disconnect or 15 minutes.",
      circle ? "Share one sample" : "Allow one job",
    ))
  )
    return;
  if (selected !== checkedAdapter && (selected.gpuUuid !== checkedAdapter?.gpuUuid || selected.recipeDigest !== checkedAdapter?.recipeDigest)) {
    set("trial-message","The selected GPU changed. Review its details and confirm again.");
    return;
  }
  byId("circle-start").disabled = true;
  byId("trial-start").disabled = true;
  try {
    const response = await fetch("/api/setup/trial", {
      method: "POST",
      headers: { "Content-Type": "application/json", ...(checkedAdapter.runtimeTarget === "digits" ? {"X-Hyperlooms-Recipe":"digits-v1"} : {}), "X-Hyperlooms-Action": circle ? "allow-one-circle-job" : "allow-one-job" },
      body: JSON.stringify(grant),
    });
    set("trial-message", response.ok ? "" : await response.text());
    await refresh();
  } catch {
    set("trial-message", "Could not confirm consent. Refresh agent status before retrying.");
  } finally {
    byId("circle-start").disabled = false;
    byId("trial-start").disabled = false;
  }
});
function renderSetupReport(report) {
  runtimeNeeded = Boolean(report.runtimeRequired);
  runtimeTarget = report.runtimeTarget || "";
  unsupportedGPU = report.checks?.some((check) => check.name === "gpu_discovery" && !check.passed);
  updateSetupButtons();
  checkedAdapter = report.localGpuSmokePass && report.gpuUuid ? report : undefined;
  renderTrial();
  const status = byId("setup-check-status");
  const details = byId("setup-check-details");
  status.className = `setup-check-status ${report.localGpuSmokePass ? "passed" : "failed"}`;
  status.textContent = report.localGpuSmokePass
    ? `Local GPU check passed on ${report.adapterName}. Register above or check your existing approval in Machines.`
    : "Local GPU check did not pass. Review the checks below. You can still pair this PC.";
  if (runtimeNeeded || unsupportedGPU) {
    status.className = "setup-check-status";
    status.textContent = runtimeNeeded
      ? `${runtimeTarget} detected. Set up DirectML to finish the local GPU check.`
      : "No supported GPU detected. You can still pair this PC. No runtime was downloaded.";
  }
  details.replaceChildren();
  const labels = {
    host_platform: "Host platform",
    gpu_discovery: "Windows GPU",
    gpu_compute: "Image recognition",
    directml_smoke: "GPU compute",
    adapter_match: "Adapter match",
  };
  (Array.isArray(report.checks) ? report.checks : []).forEach((check) => {
    const item = document.createElement("div");
    item.className = "setup-check-item";
    item.dataset.passed = String(check.passed);
    const heading = document.createElement("strong");
    heading.textContent = `${check.passed ? "PASS" : "CHECK"} / ${labels[check.name] || check.name}`;
    const detail = document.createElement("span");
    detail.textContent = check.detail;
    item.append(heading, detail);
    details.append(item);
  });
}
let setupState = "not_run";
let runtimeNeeded = false;
let runtimeTarget = "";
let unsupportedGPU = false;
function updateSetupButtons() {
  const installing = runtimeInstallState === "running";
  const busy = installing || setupState === "running";
  const managed = ["selected", "complete"].includes(runtimeInstallState);
  const button = byId("runtime-install-button");
  button.disabled = busy || unsupportedGPU || runtimeInstallState === "unavailable";
  button.textContent = installing ? "Setting up…" : managed ? "Verify runtime" : "Set up automatically";
  set("runtime-target", runtimeTarget && runtimeTarget !== "digits" ? `DirectML · ${runtimeTarget}` : "Automatic DirectML setup");
  byId("python-save-button").disabled = busy;
  byId("quick-check").disabled = busy;
  byId("setup-check-button").disabled = busy;
  byId("digits-check").disabled = busy;
  const checkText = runtimeNeeded ? "Set up DirectML" : "Check DirectML";
  byId("quick-check").querySelector("span").textContent = checkText;
  set("setup-check-button", checkText);
}
async function loadSetupCheck() {
  try {
    const response = await fetch("/api/setup/check", { cache: "no-store" });
    if (!response.ok) throw new Error(`Compatibility status unavailable (${response.status})`);
    const result = await response.json();
    setupState = result.state;
    updateSetupButtons();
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
async function performSetupCheck(digits = false) {
  checkedAdapter = undefined;
  renderTrial();
  const status = byId("setup-check-status");
  const details = byId("setup-check-details");
  setupState = "running";
  updateSetupButtons();
  set("compute-label", "Running");
  status.className = "setup-check-status";
  status.textContent = digits ? "Selecting a GPU and verifying 64 images…" : "Checking Windows graphics and the local runtime…";
  details.replaceChildren();
  try {
    const response = await fetch(digits ? "/api/setup/check?workload=digits" : "/api/setup/check", {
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
    updateSetupButtons();
    await loadSetupProgress();
  }
}
let setupCheckTask = Promise.resolve();
function runSetupCheck(digits = false) {
  setupCheckTask = setupCheckTask.catch(() => {}).then(() => performSetupCheck(digits === true));
  return setupCheckTask;
}
function checkOrSetUp() {
  if (runtimeNeeded) byId("runtime-install-button").click();
  else void runSetupCheck();
}
byId("setup-check-button").addEventListener("click", checkOrSetUp);
byId("digits-check").addEventListener("click", () => runSetupCheck(true));
async function loadPythonSelection() {
  try {
    const response = await fetch("/api/setup/runtime", { cache: "no-store" });
    if (response.status === 404) {
      byId("runtime-panel").hidden = true;
      byId("quick-check").hidden = true;
      byId("setup-check-button").hidden = true;
      byId("pair-form").hidden = true;
      if (!byId("manual-setup").hidden) {
        set(
          "pair-status",
          "One-code pairing requires Windows. Open Pairing for manual certificate setup.",
        );
      }
      set(
        "setup-intro",
        "Use the built-in image check to qualify for private digit recognition. No Python or SDK needed.",
      );
      byId("python-form").hidden = true;
      byId("python-status").hidden = true;
      byId("managed-runtime").hidden = true;
      byId("runtime-install-status").hidden = true;
      return false;
    }
    if (response.status === 409) {
      set("python-status", "The saved Python is unavailable. Set up automatically or select a working interpreter.");
      return true;
    }
    if (!response.ok) throw new Error("Runtime selection unavailable");
    const selection = await response.json();
    byId("python-path").value = selection.pythonPath || "";
    set(
      "python-status",
      selection.pythonPath
        ? "Python runtime selected. Run the GPU check to verify it."
        : "No manual selection needed for automatic setup.",
    );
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
    updateSetupButtons();
    if (result.state === "running") {
      checkedAdapter = undefined;
      renderTrial();
      byId("setup-check-status").className = "setup-check-status";
      set("setup-check-status", "Automatic setup in progress. Sharing stays off.");
      byId("setup-check-details").replaceChildren();
    } else if (previous === "running") {
      if (result.state === "complete") await loadPythonSelection();
      await loadSetupCheck();
      await loadSetupProgress();
    }
  } catch {
    set("runtime-install-status", "Could not read managed runtime status. Check the local agent log.");
  }
}
byId("runtime-install-button").addEventListener("click", async () => {
  const alreadySelected = runtimeInstallState === "selected" || runtimeInstallState === "complete";
  const confirmation = alreadySelected
    ? "Verify the selected managed DirectML runtime? This does not enroll this PC or enable jobs."
    : "Download and verify private Python 3.11, PyTorch and DirectML (about 255 MiB), then run a local GPU check? Only Hyperlooms will use this runtime. Sharing stays off.";
  if (
    !(await ask(
      alreadySelected ? "Verify runtime?" : "Set up " + (runtimeTarget || "DirectML") + "?",
      confirmation,
      alreadySelected ? "Verify runtime" : "Set up automatically",
    ))
  )
    return;
  const button = byId("runtime-install-button");
  button.disabled = true;
  set("runtime-install-status", "Starting managed runtime setup.");
  try {
    const response = await fetch("/api/setup/runtime/install", {
      method: "POST",
      headers: { "X-Hyperlooms-Setup": "runtime-install" },
      cache: "no-store",
    });
    if (!response.ok)
      throw new Error(
        `Runtime setup could not start (${response.status}). Check whether another setup action is running.`,
      );
    runtimeInstallState = "running";
    updateSetupButtons();
    await loadRuntimeInstallStatus();
  } catch (error) {
    byId("runtime-install-status").className = "setup-check-status failed";
    set(
      "runtime-install-status",
      error instanceof Error ? error.message : "Runtime setup could not start.",
    );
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
    if (!response.ok)
      throw new Error(
        `Python selection rejected (${response.status}). Use an existing absolute path to python.exe.`,
      );
    set("python-status", "Python path saved locally. Running a GPU check now.");
    await loadRuntimeInstallStatus();
    await runSetupCheck();
  } catch (error) {
    set("python-status", error instanceof Error ? error.message : "Python selection failed.");
  } finally {
    button.disabled = false;
  }
});
const workspaceDialog = byId("workspace-dialog");
const newCode = byId("workspace-code");
const applyWorkspace = byId("workspace-submit");
function openWorkspace(action) {
  const switching = action === "switch";
  workspaceDialog.dataset.action = action;
  workspaceDialog.dataset.node = trialAgent.nodeId;
  const title = switching ? "Switch workspace" : "Unpair this PC";
  set("workspace-title", title);
  set("workspace-submit", title);
  set("workspace-info", switching
    ? "This PC will appear in the new owner’s dashboard. Your current connection stays active until the new code is accepted."
    : "Stop sending updates to this workspace. The PC may appear online for up to 90 seconds. You’ll need a new code to reconnect.");
  set("workspace-result", "");
  byId("workspace-field").hidden = !switching;
  newCode.required = switching;
  workspaceDialog.showModal();
  (switching ? newCode : byId("workspace-cancel")).focus();
}
byId("switch-workspace").onclick = () => openWorkspace("switch");
byId("unpair").onclick = () => openWorkspace("unpair");
byId("workspace-cancel").onclick = () => workspaceDialog.close();
workspaceDialog.onclose = () => { newCode.value = ""; };
workspaceDialog.oncancel = (event) => { if (applyWorkspace.disabled) event.preventDefault(); };
byId("workspace-form").onsubmit = async (event) => {
  event.preventDefault();
  if (applyWorkspace.disabled) return;
  const { action, node } = workspaceDialog.dataset;
  const code = action === "switch" ? newCode.value.trim() : "";
  applyWorkspace.disabled = byId("workspace-cancel").disabled = newCode.disabled = true;
  set("workspace-result", code ? "Checking the new code…" : "Disconnecting…");
  try {
    const response = await fetch("/api/setup/workspace", {
      method: "POST",
      headers: { "Content-Type": "application/json", "X-Hyperlooms-Action": "change-workspace" },
      body: JSON.stringify({ action, nodeId: node, code }),
    });
    if (!response.ok) {
      set("workspace-result", await response.text());
      return;
    }
    newCode.value = "";
    window.location.reload();
  } catch {
    set("workspace-result", "Connection interrupted. Refresh to check your workspace.");
  } finally {
    applyWorkspace.disabled = byId("workspace-cancel").disabled = newCode.disabled = false;
  }
};

byId("pair-form").addEventListener("submit", async (event) => {
  event.preventDefault();
  const input = byId("pair-code");
  const button = byId("pair-button");
  if (button.disabled) return;
  byId("pair-status").className = "setup-check-status";
  if (/^[A-Za-z0-9_-]{43}$/.test(input.value.trim())) {
    set(
      "pair-status",
      "This is a manual invitation token. Ask the owner for an HL2- or HL1- pairing code. Do not enter this token as a node ID.",
    );
    byId("pair-status").classList.add("failed");
    return;
  }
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
      byId("pair-status").classList.add("failed");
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
    if (!response.ok)
      throw new Error(
        `Device request failed (${response.status}). Check the pending node ID and local agent log.`,
      );
    const result = await response.json();
    byId("identity-csr").value = result.csrPem;
    byId("download-csr-button").dataset.nodeId = result.nodeId;
    output.hidden = false;
    status.classList.add("passed");
    status.textContent =
      "Device request ready. Only the public request is shown; the private key remains on this PC. The operator must sign and bind it before connection.";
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
  if (
    !/^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(nodeId || "") ||
    !csr.startsWith("-----BEGIN CERTIFICATE REQUEST-----")
  ) {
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
    setTimeout(() => {
      byId("copy-csr-button").textContent = "Copy request";
    }, 2000);
  } catch {
    byId("identity-status").textContent =
      "Clipboard unavailable. Select and copy the public request manually.";
  }
});
byId("activation-file").addEventListener("change", async (event) => {
  const file = event.target.files?.[0];
  if (!file) return;
  const status = byId("activation-file-status");
  status.className = "setup-check-status";
  try {
    if (file.size < 1 || file.size > 48 * 1024)
      throw new Error("Activation file must be a nonempty JSON file under 48 KiB.");
    const bundle = JSON.parse(await file.text());
    const keys = Object.keys(bundle).sort().join(",");
    if (
      keys !==
        ["schemaVersion", "nodeId", "grpcAddress", "clientCertPem", "serverCaPem"].sort().join(",") ||
      bundle.schemaVersion !== 1 ||
      !/^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$/.test(bundle.nodeId) ||
      typeof bundle.grpcAddress !== "string" ||
      bundle.grpcAddress.length > 255 ||
      typeof bundle.clientCertPem !== "string" ||
      !bundle.clientCertPem.startsWith("-----BEGIN CERTIFICATE-----") ||
      typeof bundle.serverCaPem !== "string" ||
      !bundle.serverCaPem.startsWith("-----BEGIN CERTIFICATE-----")
    ) {
      throw new Error(
        "Activation file format is invalid. Ask the trusted operator for a new provider-activation.json.",
      );
    }
    byId("activation-node-id").value = bundle.nodeId;
    byId("activation-address").value = bundle.grpcAddress;
    byId("activation-cert").value = bundle.clientCertPem;
    byId("activation-ca").value = bundle.serverCaPem;
    status.classList.add("passed");
    status.textContent =
      "Public activation details loaded. Review the node ID and control-plane address, then select Activate connection. This PC verifies the certificate against its device key.";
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
    if (!response.ok)
      throw new Error(
        `Connection setup rejected (${response.status}). Check the signed certificate, server CA, and node ID.`,
      );
    status.classList.add("passed");
    status.textContent =
      "Connection configured. Waiting for an authenticated mTLS session; watch Session details. Jobs remain off.";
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
// Keep one instance of each form when changing views, including on mobile.
const drawer = byId("drawer");
const sidebar = byId("sidebar");
const mobile = window.matchMedia("(max-width: 1080px)");
function placeSidebar() {
  if (mobile.matches) drawer.append(sidebar);
  else {
    drawer.close();
    document.querySelector(".app-shell").prepend(sidebar);
  }
}
placeSidebar();
mobile.addEventListener("change", placeSidebar);
byId("open-nav").addEventListener("click", () => drawer.showModal());
byId("close-nav").addEventListener("click", () => drawer.close());
drawer.addEventListener("click", (event) => {
  if (event.target === drawer || event.target.closest("a")) drawer.close();
});
byId("collapse").addEventListener("click", (event) => {
  const collapsed = document.body.classList.toggle("collapsed");
  event.currentTarget.setAttribute("aria-expanded", String(!collapsed));
  event.currentTarget.setAttribute("aria-label", collapsed ? "Expand sidebar" : "Collapse sidebar");
});
function updateActiveLink() {
  const links = [...sidebar.querySelectorAll("a:not(.brand)")];
  const selected = links.find((link) => link.hash === window.location.hash) || links[0];
  const view = selected.hash.slice(1);
  const title = selected.getAttribute("aria-label");
  document.body.dataset.view = view;
  links.forEach((link) => {
    if (link === selected) link.setAttribute("aria-current", "page");
    else link.removeAttribute("aria-current");
  });
  document.querySelectorAll("[data-views]").forEach((element) => {
    element.hidden = !element.dataset.views.split(" ").includes(view);
  });
  byId("view-title").hidden = view === "overview";
  set("view-title", title);
  set("page-name", title);
  document.title = "Hyperlooms - Provider · " + title;
  renderEvents();
  window.scrollTo(0, 0);
}
byId("filter-events").addEventListener("input", renderEvents);
byId("quick-check").addEventListener("click", () => {
  window.location.hash = "setup";
  if (!byId("setup-check-button").disabled && setupState !== "running") checkOrSetUp();
});
window.addEventListener("hashchange", updateActiveLink);
updateActiveLink();

// Match the dashboard's copper ribbon using only local SVG primitives.
for (let i = 0; i < 68; i++) {
  const t = i / 67;
  const thread = document.createElementNS("http://www.w3.org/2000/svg", "path");
  thread.setAttribute(
    "d",
    `M-10 ${146 + t * 102} C116 ${20 + t * 194} 174 ${75 + t * 202} 291 ${143 + t * 9} S440 ${258 - t * 282} 560 ${128 - t * 80} S705 ${-35 + t * 226} 790 ${49 + t * 102}`,
  );
  thread.setAttribute("opacity", String(0.52 + 0.36 * t));
  byId("threads").append(thread);
  if (i % 7 === 0) byId("tracers").append(thread.cloneNode());
}
refresh();
void (async () => {
  const windowsSetup = await loadPythonSelection();
  if (windowsSetup) await loadRuntimeInstallStatus();
  if (runtimeInstallState === "running") return;
  const state = await loadSetupCheck();
  if (state === "not_run") {
    await runSetupCheck(!windowsSetup);
    if (windowsSetup && unsupportedGPU) await runSetupCheck(true);
  }
})();
setInterval(refresh, 3000);
setInterval(() => {
  if (setupState === "running") void loadSetupCheck();
}, 3000);
setInterval(() => {
  if (runtimeInstallState === "running") void loadRuntimeInstallStatus();
}, 3000);
