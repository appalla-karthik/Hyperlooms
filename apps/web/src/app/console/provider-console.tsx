"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { summarizeProviders, type ProviderOverview } from "./workspace-summary";
import { Icon, MachineArt, Modal } from "./ui";
import type { View, PairingMode, JobTarget } from "./workspace-client";
import styles from "./console.module.css";

type Provider = {
  nodeId: string;
  displayName: string | null;
  connectionState: "ONLINE" | "OFFLINE";
  enrollmentState: string;
  availabilityState: string;
  lastSeenAt: string | null;
  gpuModel: string | null;
  gpuBackend?: string;
  gpuVerificationState: string | null;
  directMlRecipeId?: string | null;
  history?: {
    completed: number;
    succeeded: number;
    canceled: number;
    interrupted: number;
    failed: number;
    lastSuccess: string | null;
  };
};

type Invite = { inviteId: string; token: string; expiresAt: string };
type InviteStatus = {
  inviteId: string;
  createdAt: string;
  expiresAt: string;
  state: "AWAITING_OPERATOR" | "OPERATOR_REDEEMED" | "EXPIRED" | "REVOKED";
  nodeId: string | null;
};

export function ProviderConsole({
  onSend,
  onOverview,
  view,
  mode,
  pairing,
  onPair,
  onClose,
}: {
  view: View;
  mode: PairingMode;
  onSend: (target: JobTarget) => void;
  pairing: boolean;
  onPair: () => void;
  onClose: () => void;
  onOverview?: (overview: ProviderOverview | null, expired?: boolean) => void;
}) {
  const [providers, setProviders] = useState<Provider[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [invite, setInvite] = useState<Invite | null>(null);
  const [copyLabel, setCopyLabel] = useState("Copy code");
  const [inviteHistory, setInviteHistory] = useState<InviteStatus[]>([]);
  const [hostedId, setHostedId] = useState<string | null>(null);
  const oneCode = invite && /^HL[12]-/.test(invite.token);
  const linked = providers.find(
    (p) =>
      p.nodeId === hostedId &&
      p.connectionState === "ONLINE" &&
      p.enrollmentState === "VERIFIED",
  );
  const confirming =
    !linked &&
    inviteHistory.some(
      (row) => row.inviteId === hostedId && row.state === "OPERATOR_REDEEMED",
    );
  const [inviteError, setInviteError] = useState("");
  const [inviteHistoryError, setInviteHistoryError] = useState("");
  const [revokingId, setRevokingId] = useState<string | null>(null);
  const [issuing, setIssuing] = useState(false);
  const [renameTarget, setRenameTarget] = useState<string | null>(null);
  const [draftName, setDraftName] = useState("");
  const [renameBusy, setRenameBusy] = useState(false);
  const [renameError, setRenameError] = useState("");

  const loadInvitations = useCallback(async () => {
    try {
      const response = await fetch("/api/console/providers/invites", {
        cache: "no-store",
      });
      if (response.status === 404) {
        setInviteHistory([]);
        setInviteHistoryError("");
        return;
      }
      if (!response.ok) throw new Error("Invitation status unavailable");
      const entries = (await response.json()) as InviteStatus[];
      setInviteHistory(entries);
      setInvite((current) => {
        const match = entries.find((row) => row.inviteId === current?.inviteId);
        return match && match.state !== "AWAITING_OPERATOR" ? null : current;
      });
      setInviteHistoryError("");
    } catch {
      setInviteHistoryError("Could not refresh pairing requests.");
    }
  }, []);

  async function revokeInvitation(inviteId: string) {
    setRevokingId(inviteId);
    setInviteHistoryError("");
    try {
      const response = await fetch(
        `/api/console/providers/invites/${inviteId}`,
        {
          method: "DELETE",
          cache: "no-store",
        },
      );
      if (!response.ok) throw new Error("Revocation failed");
      if (invite?.inviteId === inviteId) setInvite(null);
      await loadInvitations();
    } catch {
      await loadInvitations();
      setInviteHistoryError(
        "Could not revoke this request. It may have expired or been redeemed.",
      );
    } finally {
      setRevokingId(null);
    }
  }

  async function renameMachine(nodeId: string) {
    const displayName = draftName.trim();
    if (!displayName || displayName.length > 48) {
      setRenameError("Use a machine name between 1 and 48 characters.");
      return;
    }
    setRenameBusy(true);
    setRenameError("");
    try {
      const response = await fetch(`/api/console/providers/${nodeId}/name`, {
        method: "PATCH",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ displayName }),
        cache: "no-store",
      });
      if (!response.ok) throw new Error("Name change failed");
      const updated = (await response.json()) as {
        nodeId: string;
        displayName: string;
      };
      setProviders((current) =>
        current.map((provider) =>
          provider.nodeId === updated.nodeId
            ? { ...provider, displayName: updated.displayName }
            : provider,
        ),
      );
      setRenameTarget(null);
    } catch {
      setRenameError("Could not save this name. Check your session and retry.");
    } finally {
      setRenameBusy(false);
    }
  }

  async function issueInvite() {
    setCopyLabel("Copy code");
    setInvite(null);
    setInviteError("");
    setIssuing(true);
    try {
      const response = await fetch("/api/console/providers/invites", {
        method: "POST",
        cache: "no-store",
      });
      if (response.status === 401) {
        setInviteError(
          "Your session has ended. Close this dialog and sign in again.",
        );
        onOverview?.(null, true);
        return;
      }
      if (response.status === 404) {
        setInviteError("Private pairing is not enabled on this control plane.");
        return;
      }
      if (response.status === 429) {
        setInviteError(
          "Two invitations are active. Revoke an unused invitation or wait for one to expire.",
        );
        return;
      }
      if (!response.ok) throw new Error("Invite unavailable");
      const created = (await response.json()) as Invite;
      setHostedId(created.token.startsWith("HL2-") ? created.inviteId : null);
      setInvite(created);
      await loadInvitations();
    } catch {
      setInviteError("Could not create an invitation. Try again later.");
    } finally {
      setIssuing(false);
    }
  }

  const refreshing = useRef(false);
  const refresh = useCallback(async () => {
    if (refreshing.current) return;
    refreshing.current = true;
    let expired = false;
    try {
      const response = await fetch("/api/console/providers", {
        cache: "no-store",
        signal: AbortSignal.timeout(12000),
      });
      expired = response.status === 401;
      if (!response.ok) throw new Error("Provider status unavailable");
      const next = (await response.json()) as Provider[];
      setProviders(next);
      onOverview?.(summarizeProviders(next));
      setError("");
    } catch {
      setProviders([]);
      onOverview?.(null, expired);
      setError(
        expired
          ? "Sign in to see your machines."
          : "Reconnecting to your machines…",
      );
    } finally {
      refreshing.current = false;
      setLoading(false);
    }
  }, [onOverview]);

  const waiting =
    Boolean(oneCode) ||
    (pairing && confirming) ||
    providers.some((p) => p.enrollmentState === "PENDING");

  useEffect(() => {
    if (!invite) return;
    const timeout = window.setTimeout(
      () => setInvite(null),
      Math.max(0, Date.parse(invite.expiresAt) - Date.now()),
    );
    return () => window.clearTimeout(timeout);
  }, [invite]);

  useEffect(() => {
    const update = () => {
      if (document.hidden) return;
      void refresh();
      void loadInvitations();
    };
    document.addEventListener("visibilitychange", update);
    const initial = window.setTimeout(update, 0);
    const timer = window.setInterval(update, waiting ? 2500 : 10000);
    return () => {
      document.removeEventListener("visibilitychange", update);
      window.clearTimeout(initial);
      window.clearInterval(timer);
    };
  }, [refresh, loadInvitations, waiting]);

  const overview = view === "overview";
  const recent = overview ? providers.slice(0, 3) : providers;

  const pending = inviteHistory.filter(
    (entry) => entry.state === "AWAITING_OPERATOR",
  ).length;
  return (
    <>
      {pairing && (
        <Modal
          title="Link a machine"
          onClose={() => {
            setInvite(null);
            setHostedId(null);
            setInviteError("");
            onClose();
          }}
        >
          {linked || confirming ? (
            <div
              className={styles.linkState}
              data-online={!!linked}
              role="status"
            >
              <Icon name="machines" size={24} />
              <div>
                <strong>{linked ? "PC online" : "Code accepted"}</strong>
                <p>
                  {linked
                    ? "The first heartbeat is verified. GPU sharing is still off."
                    : "Waiting for the first signed heartbeat. Keep the provider app running."}
                </p>
              </div>
              <button
                className={styles.secondary}
                onClick={() => {
                  setHostedId(null);
                  setInvite(null);
                  onClose();
                }}
              >
                Done
              </button>
            </div>
          ) : (
            <>
              <p className={styles.muted}>
                Open <strong>Pairing</strong> in Hyperlooms Provider on Windows.
                Paste the entire code and select{" "}
                <strong>Connect this PC</strong>.
                {mode === "lan" &&
                  " Both PCs must be on the same private network."}
              </p>
              <p className={styles.note}>
                <Icon name="clock" size={16} /> Single use. Expires in 15
                minutes. Share privately.
              </p>
              {inviteError && (
                <p className={styles.warning} role="status">
                  {inviteError}
                </p>
              )}
              {!invite ? (
                <button
                  className={styles.primary}
                  disabled={issuing}
                  onClick={() => void issueInvite()}
                >
                  <Icon name="add" />
                  {issuing ? "Creating…" : "Create pairing code"}
                </button>
              ) : (
                <div className={styles.inviteResult} role="status">
                  <strong>
                    {oneCode
                      ? "Windows pairing code"
                      : "Manual invitation token"}
                  </strong>
                  <p>
                    {oneCode
                      ? hostedId
                        ? "Waiting for your PC. Use Windows preview 0.5 or later."
                        : "Paste into Pairing code in the provider app."
                      : "Only the operator can redeem this token. Do not paste it into Pending node ID or Pairing code."}
                  </p>
                  <code>{invite.token}</code>
                  <small>
                    Expires {new Date(invite.expiresAt).toLocaleTimeString()}.
                    Hidden when you close this window.
                  </small>
                  <div className={styles.actions}>
                    <button
                      className={styles.primary}
                      onClick={async () => {
                        try {
                          await navigator.clipboard.writeText(invite.token);
                          setCopyLabel("Copied");
                        } catch {
                          setCopyLabel("Select and copy above");
                        }
                      }}
                    >
                      <Icon name="copy" size={16} />
                      {oneCode || copyLabel !== "Copy code"
                        ? copyLabel
                        : "Copy token"}
                    </button>
                    <button
                      className={styles.secondary}
                      onClick={() => setInvite(null)}
                    >
                      Hide
                    </button>
                  </div>
                </div>
              )}
            </>
          )}
          {inviteHistoryError && (
            <p className={styles.message} role="status">
              {inviteHistoryError}
            </p>
          )}
          {inviteHistory.length > 0 && (
            <div
              className={styles.inviteHistory}
              aria-label="Recent pairing requests"
            >
              <div className={styles.inviteHistoryHead}>
                <strong>Recent pairing requests</strong>
                <span>Unused invitations can be revoked.</span>
              </div>
              <ul>
                {inviteHistory.map((entry) => (
                  <li key={entry.inviteId}>
                    <div>
                      <strong>
                        {entry.state === "AWAITING_OPERATOR"
                          ? "Pending"
                          : entry.state === "OPERATOR_REDEEMED"
                            ? "Redeemed"
                            : entry.state === "EXPIRED"
                              ? "Expired"
                              : "Revoked"}
                      </strong>
                      <small>
                        {entry.nodeId
                          ? `Node ${entry.nodeId}`
                          : `Expires ${new Date(entry.expiresAt).toLocaleString()}`}
                      </small>
                    </div>
                    {entry.state === "AWAITING_OPERATOR" && (
                      <button
                        type="button"
                        disabled={revokingId === entry.inviteId}
                        onClick={() => void revokeInvitation(entry.inviteId)}
                      >
                        {revokingId === entry.inviteId
                          ? "Revoking..."
                          : "Revoke"}
                      </button>
                    )}
                  </li>
                ))}
              </ul>
            </div>
          )}
        </Modal>
      )}
      {(overview || view === "machines") && (
        <section className={styles.panel} aria-label="Provider machines">
          <div className={styles.heading}>
            <h2>{overview ? "Machines" : "Provider machines"}</h2>
            <div className={styles.actions}>
              <button
                className={styles.iconButton}
                title="Refresh machines"
                aria-label="Refresh"
                onClick={() => void refresh()}
              >
                <Icon name="refresh" size={16} />
              </button>
              {overview && (
                <a href="#machines" className={styles.textButton}>
                  View all <Icon name="arrow" size={16} />
                </a>
              )}
            </div>
          </div>
          {!overview && (
            <p className={styles.panelHint}>
              Online means the agent authenticated within the last 90 seconds.
              Only available machines can take jobs.
            </p>
          )}
          {loading || error ? (
            <p className={styles.empty}>{error || "Loading machines…"}</p>
          ) : !recent.length ? (
            <div className={styles.empty}>
              <MachineArt />
              <strong>No machines linked</strong>
              <p>Connect a provider to see its status here.</p>
              <button className={styles.secondary} onClick={onPair}>
                <Icon name="link" size={16} />
                Link a machine
              </button>
            </div>
          ) : (
            <ul className={styles.providers}>
              {recent.map((provider) => (
                <li key={provider.nodeId}>
                  <div className={styles.jobTop}>
                    <span className={styles.providerName}>
                      <Icon name="machines" />
                      {provider.displayName ||
                        `Provider ${provider.nodeId.slice(0, 8)}`}
                    </span>
                    <span
                      className={styles.badge}
                      data-state={provider.connectionState}
                    >
                      <i />
                      {provider.connectionState.toLowerCase()}
                    </span>
                  </div>
                  <div className={styles.providerIdentity}>
                    Node <code>{provider.nodeId}</code>
                    {provider.gpuModel && ` · ${provider.gpuModel}`}
                  </div>
                  <p>
                    {provider.enrollmentState === "VERIFIED"
                      ? "Enrolled"
                      : provider.enrollmentState}
                    {" · GPU "}
                    {provider.gpuVerificationState?.toLowerCase() ||
                      "not reported"}
                    {" · "}
                    {provider.availabilityState === "AVAILABLE" &&
                    provider.gpuVerificationState === "VERIFIED" &&
                    provider.connectionState === "ONLINE" &&
                    provider.enrollmentState === "VERIFIED"
                      ? "Available for jobs"
                      : "Unavailable for jobs"}
                  </p>
                  <small>
                    {provider.lastSeenAt
                      ? `Last contact: ${new Date(provider.lastSeenAt).toLocaleString()}`
                      : "No contact received"}
                  </small>
                  {provider.directMlRecipeId ? (
                    <button
                      className={styles.sendJob}
                      type="button"
                      onClick={() =>
                        onSend({
                          nodeId: provider.nodeId,
                          name:
                            provider.displayName ||
                            "Provider " + provider.nodeId.slice(0, 8),
                          recipeId: provider.directMlRecipeId!,
                        })
                      }
                    >
                      <Icon name="box" size={16} /> Send job{" "}
                      <Icon name="arrow" size={15} />
                    </button>
                  ) : (
                    !overview &&
                    provider.connectionState === "ONLINE" && (
                      <p className={styles.jobHint}>
                        {provider.availabilityState === "BUSY"
                          ? "This machine is busy."
                          : !provider.gpuModel
                            ? "Pass the GPU check and submit a report in the agent’s Compatibility tab."
                            : provider.gpuVerificationState !== "VERIFIED"
                              ? "GPU review is required before sending a job."
                              : provider.availabilityState === "AVAILABLE"
                                ? "No private job slot. Circle offers are reserved for other members."
                                : "No active offer. Check approval and allow one job in the agent."}
                      </p>
                    )
                  )}
                  {!overview && provider.history && (
                    <details>
                      <summary>Compute Passport · Last 30 days</summary>
                      <p>
                        {provider.gpuBackend === "native_digits"
                          ? "Digit recognition · up to 64 binary images · private only"
                          : provider.gpuBackend === "windows_directml"
                            ? "DirectML · linear regression"
                            : provider.gpuBackend === "cuda"
                              ? "CUDA · requires a qualified recipe"
                              : "No verified workload profile"}
                      </p>
                      <small>
                        {provider.directMlRecipeId
                          ? "A private job slot is open."
                          : "No active private job slot."}
                      </small>
                      {provider.history.completed === 0 ? (
                        <small>No finished attempts during this period.</small>
                      ) : (
                        <>
                          <p>
                            {provider.history.succeeded} succeeded out of{" "}
                            {provider.history.completed} finished attempts
                            {" · "}
                            {provider.history.canceled} canceled
                            {" · "}
                            {provider.history.interrupted} interrupted
                            {" · "}
                            {provider.history.failed} failed
                          </p>
                          {provider.history.lastSuccess && (
                            <small>
                              Last success ·{" "}
                              {new Date(
                                provider.history.lastSuccess,
                              ).toLocaleString()}
                            </small>
                          )}
                          <p>
                            Interruptions include expired leases and lost
                            connections. Pausing before pickup does not count.
                          </p>
                        </>
                      )}
                    </details>
                  )}
                  {renameTarget === provider.nodeId ? (
                    <form
                      className={styles.renameForm}
                      onSubmit={(event) => {
                        event.preventDefault();
                        void renameMachine(provider.nodeId);
                      }}
                    >
                      <label htmlFor={`machine-name-${provider.nodeId}`}>
                        Machine name
                      </label>
                      <input
                        id={`machine-name-${provider.nodeId}`}
                        value={draftName}
                        maxLength={48}
                        onChange={(event) => setDraftName(event.target.value)}
                        autoComplete="off"
                      />
                      <button type="submit" disabled={renameBusy}>
                        {renameBusy ? "Saving..." : "Save name"}
                      </button>
                      <button
                        type="button"
                        disabled={renameBusy}
                        onClick={() => setRenameTarget(null)}
                      >
                        Cancel
                      </button>
                      {renameError && <span role="alert">{renameError}</span>}
                    </form>
                  ) : (
                    <button
                      type="button"
                      className={styles.renameTrigger}
                      onClick={() => {
                        setDraftName(provider.displayName || "");
                        setRenameError("");
                        setRenameTarget(provider.nodeId);
                      }}
                    >
                      {provider.displayName ? "Rename" : "Name this machine"}
                    </button>
                  )}
                </li>
              ))}
            </ul>
          )}
          {(pending > 0 || !overview) && (
            <button className={styles.historyButton} onClick={onPair}>
              {pending > 0
                ? pending + " pending invitation" + (pending === 1 ? "" : "s")
                : "Pairing history"}{" "}
              <Icon name="right" size={15} />
            </button>
          )}
        </section>
      )}
    </>
  );
}
