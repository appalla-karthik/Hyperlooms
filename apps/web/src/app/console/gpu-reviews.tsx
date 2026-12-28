"use client";

import { useEffect, useState } from "react";
import { Icon, Modal } from "./ui";
import s from "./console.module.css";
import card from "./gpu-reviews.module.css";

type Review = {
  node: string;
  revision: string;
  decision: string;
  reason: string;
  own: boolean;
  model: string;
  gpu: string;
  vram: number;
  driver: string;
  runtime: string;
  digest: string;
  checked: string;
  alias: string | null;
  ownerRef: string;
  verified: boolean;
};
type Queue = { account: string; operator: boolean; machines: Review[] };
const endpoint = "/api/console/reviews";
const labels = {
  APPROVED: "Approve",
  REJECTED: "Reject",
  SUSPENDED: "Suspend",
  REVOKED: "Revoke device",
};
type Action = keyof typeof labels;

export function GpuReviews() {
  const [queue, setQueue] = useState<Queue>();
  const [iteration, setIteration] = useState(0);
  const [error, setError] = useState("");
  const [saving, setSaving] = useState(false);
  const [choice, setChoice] = useState<{ machine: Review; action: Action }>();
  const [reason, setReason] = useState("");
  useEffect(() => {
    let active = true;
    async function load() {
      try {
        const response = await fetch(endpoint, { cache: "no-store" });
        if (!response.ok) throw Error();
        const next = await response.json();
        if (!Array.isArray(next?.machines)) throw Error();
        if (active) {
          setQueue(next);
          setError("");
        }
      } catch {
        if (active)
          setError("Couldn’t load GPU reviews. Refresh to try again.");
      }
    }
    void load();
    return () => {
      active = false;
    };
  }, [iteration]);
  function choose(machine: Review, action: Action) {
    setChoice({ machine, action });
    setReason("");
    setError("");
  }
  async function submit() {
    if (!choice || saving) return;
    setSaving(true);
    try {
      const response = await fetch(endpoint, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          node: choice.machine.node,
          revision: choice.machine.revision,
          decision: choice.action,
          reason,
        }),
      });
      if (!response.ok) {
        setError(
          response.status === 409
            ? "The report changed or the PC has not connected yet. Refresh before reviewing."
            : "Could not save. Check your permission and refresh.",
        );
      } else {
        setQueue(await response.json());
        setError("");
      }
    } catch {
      setError(
        "Could not confirm the decision. Refresh to check the latest status.",
      );
    } finally {
      setSaving(false);
      setChoice(undefined);
    }
  }
  return (
    <section className={s.panel} aria-label="GPU reviews">
      <div className={s.heading}>
        <h2>{queue?.operator ? "GPU approvals" : "My GPU reviews"}</h2>
        <button
          className={s.iconButton}
          aria-label="Refresh GPU reviews"
          onClick={() => setIteration((i) => i + 1)}
        >
          <Icon name="refresh" />
        </button>
      </div>
      <p className={s.panelHint}>
        {queue?.operator
          ? "Private preview · Review signed reports for the exact GPU and recipe. Approval leaves sharing off."
          : "In your provider app, open Compatibility, pass the GPU check and register this PC. After approval, allow one job from that PC."}
      </p>
      {error && (
        <p className={s.warning} role="alert">
          {error}
        </p>
      )}
      {!error && !queue && <p className={s.panelHint}>Loading reports…</p>}
      {queue?.machines.length === 0 && (
        <p className={s.panelHint}>No reports yet.</p>
      )}
      <ul className={s.providers}>
        {queue?.machines.map((m) => (
          <li key={m.node}>
            <div className={s.jobTop}>
              <span className={s.providerName}>
                <Icon name="gpu" />
                {m.alias || m.model}
              </span>
              <span className={card.state} data-state={m.decision}>
                {m.decision.toLowerCase()}
              </span>
            </div>
            <p>
              {m.own ? "Your PC" : "Provider " + m.ownerRef} ·{" "}
              {m.node.slice(0, 8)} ·{" "}
              {m.runtime.endsWith("/digits-v1")
                ? "Private images only"
                : m.vram
                  ? m.vram / 1073741824 + " GiB dedicated"
                  : "Shared memory"}
            </p>
            <details className={card.report}>
              <summary>
                GPU check · {new Date(m.checked).toLocaleString()}
              </summary>
              <p>
                {m.model} · Driver {m.driver}
              </p>
              {m.runtime.endsWith("/digits-v1") ? (
                <p>Digit recognition · {m.runtime} · 640 distances checked</p>
              ) : (
                <p>PyTorch / DirectML · {m.runtime} · 256 values passed</p>
              )}
              <p>Node · {m.node}</p>
              <p>Adapter · {m.gpu}</p>
              <p>Recipe · {m.digest}</p>
            </details>
            {m.reason && <p>Review note · {m.reason}</p>}
            {m.decision === "PENDING" && !m.verified && (
              <p>Waiting for the first signed heartbeat from this PC.</p>
            )}
            <div className={s.actions}>
              {queue.operator &&
                m.verified &&
                ["PENDING", "SUSPENDED", "REJECTED"].includes(m.decision) && (
                  <button
                    className={s.primary}
                    onClick={() => choose(m, "APPROVED")}
                  >
                    Approve
                  </button>
                )}
              {queue.operator && m.verified && m.decision === "PENDING" && (
                <button
                  className={s.secondary}
                  onClick={() => choose(m, "REJECTED")}
                >
                  Reject
                </button>
              )}
              {queue.operator && m.decision === "APPROVED" && (
                <button
                  className={s.secondary}
                  onClick={() => choose(m, "SUSPENDED")}
                >
                  Suspend
                </button>
              )}
              {m.own && m.decision !== "REVOKED" && (
                <button
                  className={s.textButton}
                  onClick={() => choose(m, "REVOKED")}
                >
                  Revoke device
                </button>
              )}
            </div>
          </li>
        ))}
      </ul>
      {choice && (
        <Modal
          title={labels[choice.action] + "?"}
          onClose={() => {
            if (!saving) setChoice(undefined);
          }}
        >
          <div className={card.confirm}>
            <strong>{choice.machine.model}</strong>
            <p>Node · {choice.machine.node}</p>
            <p>GPU · {choice.machine.gpu}</p>
            <p>Recipe · {choice.machine.digest}</p>
            <p>
              {choice.action === "APPROVED"
                ? "This permits one private recipe when the provider opts in. The report is signed by the agent and should be checked against the provider’s PC."
                : choice.action === "REVOKED"
                  ? "This key will permanently lose access. Unpair on the PC before registering again."
                  : "This blocks new jobs and stops further lease renewals."}
            </p>
            <form
              onSubmit={(event) => {
                event.preventDefault();
                void submit();
              }}
            >
              <label>
                Note to provider{" "}
                {["APPROVED", "REVOKED"].includes(choice.action)
                  ? "(optional)"
                  : "(required)"}
                <input
                  maxLength={200}
                  value={reason}
                  onChange={(e) => setReason(e.target.value)}
                />
              </label>
              <button
                className={s.primary}
                disabled={
                  saving ||
                  (["SUSPENDED", "REJECTED"].includes(choice.action) &&
                    !reason.trim())
                }
              >
                {saving ? "Saving…" : labels[choice.action]}
              </button>
            </form>
          </div>
        </Modal>
      )}
    </section>
  );
}
