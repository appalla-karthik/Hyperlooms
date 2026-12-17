"use client";

import { useCallback, useEffect, useState } from "react";
import { summarizeProviders, type ProviderOverview } from "./workspace-summary";
import styles from "./console.module.css";

type Provider = {
  nodeId: string;
  displayName: string | null;
  connectionState: "ONLINE" | "OFFLINE";
  enrollmentState: string;
  availabilityState: string;
  lastSeenAt: string | null;
  gpuModel: string | null;
  gpuVerificationState: string | null;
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
  onOverview,
}: {
  onOverview?: (overview: ProviderOverview | null) => void;
}) {
  const [providers, setProviders] = useState<Provider[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [invite, setInvite] = useState<Invite | null>(null);
  const [copyLabel, setCopyLabel] = useState("Copy code");
  const oneCode = invite?.token.startsWith("HL1-");
  const [inviteError, setInviteError] = useState("");
  const [inviteHistory, setInviteHistory] = useState<InviteStatus[]>([]);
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
      if (response.status === 404) {
        setInviteError("Private pairing is not enabled on this control plane.");
        return;
      }
      if (response.status === 429) {
        setInviteError(
          "Two invitations are already active. Wait for one to expire.",
        );
        return;
      }
      if (!response.ok) throw new Error("Invite unavailable");
      setInvite((await response.json()) as Invite);
      await loadInvitations();
    } catch {
      setInviteError("Could not create an invitation. Try again later.");
    } finally {
      setIssuing(false);
    }
  }

  const refresh = useCallback(async () => {
    try {
      const response = await fetch("/api/console/providers", {
        cache: "no-store",
      });
      if (!response.ok) throw new Error("Provider status unavailable");
      const next = (await response.json()) as Provider[];
      setProviders(next);
      onOverview?.(summarizeProviders(next));
      setError("");
    } catch {
      setProviders([]);
      onOverview?.(null);
      setError("Could not refresh provider status. Try again shortly.");
    } finally {
      setLoading(false);
    }
  }, [onOverview]);

  const waiting =
    Boolean(oneCode) || providers.some((p) => p.enrollmentState === "PENDING");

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
      void refresh();
      void loadInvitations();
    };
    const initial = window.setTimeout(update, 0);
    const timer = window.setInterval(update, waiting ? 2500 : 10000);
    return () => {
      window.clearTimeout(initial);
      window.clearInterval(timer);
    };
  }, [refresh, loadInvitations, waiting]);

  return (
    <section className={styles.providerPanel} aria-labelledby="my-providers">
      <div className={styles.panelHead}>
        <span className={styles.technical}>YOUR MACHINES</span>
        <span className={styles.rule} />
      </div>
      <div className={styles.listHeading}>
        <h2 id="my-providers">Provider machines</h2>
        <button
          type="button"
          className={styles.refresh}
          onClick={() => void refresh()}
        >
          Refresh
        </button>
      </div>
      <p className={styles.hint}>
        Online means a certificate-authenticated agent connected or sent a
        heartbeat within the last 90 seconds. It does not mean the GPU is
        approved or accepting jobs.
      </p>
      <div className={styles.pairingCallout}>
        <div>
          <strong>Link a machine</strong>
          <p>
            On a private LAN, share a single-use code with the Windows provider.
            Codes expire in 15 minutes. Other setups use manual enrollment.
          </p>
        </div>
        <button
          type="button"
          className={styles.pairingButton}
          disabled={issuing}
          onClick={() => void issueInvite()}
        >
          {issuing ? "Creating..." : "Create pairing code"}
        </button>
      </div>
      {inviteError && (
        <p className={styles.message} role="status">
          {inviteError}
        </p>
      )}
      {invite && (
        <div className={styles.inviteResult} role="status">
          <strong>
            {oneCode
              ? "Paste this code in the provider app under Pairing"
              : "Manual invitation only"}
          </strong>
          <p>
            {oneCode
              ? "Select Connect this PC. The machine will appear here automatically. Keep the code private."
              : "One-code pairing requires the managed LAN workspace. Give this token only to your trusted operator."}{" "}
            Expires {new Date(invite.expiresAt).toLocaleString()}.
          </p>
          <code>{invite.token}</code>
          {oneCode && (
            <button
              type="button"
              className={styles.pairingButton}
              onClick={async () => {
                try {
                  await navigator.clipboard.writeText(invite.token);
                  setCopyLabel("Copied");
                } catch {
                  setCopyLabel("Select and copy the code above");
                }
              }}
            >
              {copyLabel}
            </button>
          )}
          <button
            type="button"
            className={styles.refresh}
            onClick={() => setInvite(null)}
          >
            Hide
          </button>
        </div>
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
            <span>
              Requests are not provider PCs until redeemed and enrolled.
            </span>
          </div>
          <ul>
            {inviteHistory.map((entry) => (
              <li key={entry.inviteId}>
                <div>
                  <strong>
                    {entry.state === "AWAITING_OPERATOR"
                      ? "Awaiting pairing"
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
                    {revokingId === entry.inviteId ? "Revoking..." : "Revoke"}
                  </button>
                )}
              </li>
            ))}
          </ul>
        </div>
      )}
      {error && (
        <p className={styles.message} role="status">
          {error}
        </p>
      )}
      {loading ? (
        <p className={styles.empty}>Loading provider status...</p>
      ) : error ? (
        <p className={styles.empty}>
          Machine status is unavailable. Refresh after the connection returns.
        </p>
      ) : providers.length === 0 ? (
        <p className={styles.empty}>
          No provider machine is linked to this account yet. Installation alone
          does not register or connect a machine.
        </p>
      ) : (
        <ul className={styles.providers}>
          {providers.map((provider) => (
            <li key={provider.nodeId}>
              <div className={styles.jobTop}>
                <span className={styles.providerName}>
                  {provider.displayName ||
                    `Provider ${provider.nodeId.slice(0, 8)}`}
                </span>
                <span
                  className={styles.state}
                  data-online={provider.connectionState === "ONLINE"}
                >
                  {provider.connectionState}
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
                {provider.gpuVerificationState?.toLowerCase() || "not reported"}
                {" · "}
                {provider.availabilityState.toLowerCase()}
              </p>
              <small>
                {provider.lastSeenAt
                  ? `Last contact: ${new Date(provider.lastSeenAt).toLocaleString()}`
                  : "No contact received"}
              </small>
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
                  Name this machine
                </button>
              )}
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
