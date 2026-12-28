"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import s from "./console.module.css";
import c from "./preview-circle.module.css";

type Board = {
  membership: "NONE" | "PENDING" | "ACTIVE" | "REVOKED";
  operator: boolean;
  reviews: { revision: string; label: string; status: string }[];
  offers: { id: string; model: string; vram: number }[];
};

const path = "/api/console/circle";

export function PreviewCircle() {
  const [board, setBoard] = useState<Board>();
  const [offline, setOffline] = useState(false);
  const [busy, setBusy] = useState(false);
  const [pin, setPin] = useState("");
  const [message, setMessage] = useState("");
  const [job, setJob] = useState("");
  const [retry, setRetry] = useState<{
    requestId: string;
    pin: string | null;
  } | null>(null);
  const sequence = useRef(0);

  const refresh = useCallback(async () => {
    const request = ++sequence.current;
    try {
      const response = await fetch(path, {
        cache: "no-store",
        signal: AbortSignal.timeout(12000),
      });
      if (!response.ok) throw new Error();
      const data: Board = await response.json();
      if (!Array.isArray(data.offers) || !Array.isArray(data.reviews))
        throw new Error();
      if (request !== sequence.current) return;
      setBoard(data);
      setOffline(false);
    } catch {
      if (request === sequence.current) setOffline(true);
    }
  }, []);
  useEffect(() => {
    const initial = setTimeout(() => void refresh(), 0);
    function invalidateReads() {
      ++sequence.current;
    }
    function visibilityChanged() {
      // Discard offers and in-flight reads from before the tab went idle.
      invalidateReads();
      setBoard(undefined);
      if (!document.hidden) void refresh();
    }
    document.addEventListener("visibilitychange", visibilityChanged);
    const timer = setInterval(() => {
      if (!document.hidden) void refresh();
    }, 15000);
    return () => {
      invalidateReads();
      document.removeEventListener("visibilitychange", visibilityChanged);
      clearTimeout(initial);
      clearInterval(timer);
    };
  }, [refresh]);

  const active = board?.membership === "ACTIVE";
  const waiting = board?.membership === "PENDING";
  const offers = board?.offers ?? [];
  const stale = Boolean(pin && !offers.some((o) => o.id === pin));

  async function act(action: string, revision?: string) {
    if (busy) return;
    if (
      (action === "LEAVE" || action === "REVOKE") &&
      !window.confirm(
        "Remove Circle access? This also ends sharing and invalidates unfinished Circle jobs for this member.",
      )
    )
      return;
    setBusy(true);
    setMessage("");
    setJob("");
    try {
      const run = action === "RUN";
      const submission = run
        ? (retry ?? { requestId: crypto.randomUUID(), pin: pin || null })
        : null;
      if (submission) setRetry(submission);
      const response = await fetch(path, {
        method: "POST",
        signal: AbortSignal.timeout(25000),
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(
          run ? { action, ...submission } : { action, revision },
        ),
      });
      if (!response.ok) {
        if (response.status === 409 || response.status === 403) {
          setRetry(null);
          setMessage(
            "Access or availability changed. Review the updated list.",
          );
          return;
        }
        throw new Error();
      }
      const receipt = await response.json();
      if (run) {
        setRetry(null);
        if (receipt.status === "MATCHED") {
          setJob(receipt.jobId);
          setMessage(
            pin
              ? "Reserved the selected GPU."
              : "Reserved the oldest available offer.",
          );
          setPin("");
        } else
          setMessage(
            "That capacity is no longer available. No job was queued.",
          );
      } else {
        setMessage("Membership updated.");
      }
    } catch {
      setMessage(
        action === "RUN"
          ? "Submission unconfirmed. Check Job activity or retry the same request."
          : "Could not confirm the change. Refresh and try again.",
      );
    } finally {
      await refresh();
      setBusy(false);
    }
  }

  return (
    <section className={s.panel} aria-label="Preview Circle">
      <div className={s.heading + " " + c.header}>
        <h2>Preview Circle</h2>
        <a className={s.textButton} href="#network">
          GPU lobby →
        </a>
        <button
          type="button"
          className={s.textButton}
          onClick={() => void refresh()}
          disabled={busy}
        >
          Refresh Circle
        </button>
      </div>
      <div className={c.body}>
        {offline ? (
          <p role="status">
            Could not refresh Circle access. Refresh to reconnect.
          </p>
        ) : !board ? (
          <p>Checking Circle access…</p>
        ) : (
          <>
            {active ? (
              <>
                <div className={c.line}>
                  <strong>
                    {offers.length} {offers.length === 1 ? "GPU" : "GPUs"}{" "}
                    available from other members
                  </strong>
                  <button
                    className={s.textButton}
                    disabled={busy}
                    onClick={() => act("LEAVE")}
                  >
                    Leave Circle
                  </button>
                </div>
                <p>
                  Run a fixed linear regression sample with 4 rows and 20
                  training rounds. No file upload. Only you can download the
                  result from Job activity.
                </p>
                {offers.length === 0 && !retry && (
                  <p>
                    No fresh offers. A member must allow one Circle sample in
                    their agent. Nothing is queued automatically.
                  </p>
                )}
                {(offers.length > 0 || retry || stale) && (
                  <div className={c.line}>
                    <select
                      aria-label="Circle GPU"
                      value={pin}
                      disabled={busy || Boolean(retry)}
                      onChange={(e) => setPin(e.target.value)}
                    >
                      <option value="">Auto · oldest available offer</option>
                      {stale && (
                        <option value={pin}>Selected offer expired</option>
                      )}
                      {offers.map((o) => (
                        <option key={o.id} value={o.id}>
                          {o.model} ·{" "}
                          {o.vram ? o.vram / 2 ** 30 + " GiB" : "Shared"} ·{" "}
                          {o.id.slice(0, 6)}
                        </option>
                      ))}
                    </select>
                    <button
                      className={s.primary}
                      disabled={busy || (!retry && (stale || !offers.length))}
                      onClick={() => act("RUN")}
                    >
                      {retry ? "Retry same request" : "Run Circle sample"}
                    </button>
                  </div>
                )}
                <p>
                  To offer your GPU, open Compatibility in the Windows agent
                  after device approval and choose{" "}
                  <strong>Allow one Circle sample</strong>.
                </p>
              </>
            ) : (
              <>
                <p>
                  {waiting
                    ? "Your request is waiting for operator review."
                    : "Join a group of approved testers to run one fixed sample on another member’s GPU. Joining keeps sharing off."}
                </p>
                <div>
                  <button
                    disabled={busy}
                    className={s.secondary}
                    onClick={() => act(waiting ? "LEAVE" : "JOIN")}
                  >
                    {waiting ? "Withdraw request" : "Request Circle access"}
                  </button>
                </div>
              </>
            )}
            {board.operator && board.reviews.length > 0 && (
              <details>
                <summary>Review memberships ({board.reviews.length})</summary>
                {board.reviews.map((m) => (
                  <div className={c.member} key={m.revision}>
                    <span>
                      {m.label} · {m.status.toLowerCase()}
                    </span>
                    {m.status === "PENDING" && (
                      <button
                        className={s.secondary}
                        disabled={busy}
                        onClick={() => act("APPROVE", m.revision)}
                      >
                        Approve member
                      </button>
                    )}
                    <button
                      className={s.textButton}
                      disabled={busy}
                      onClick={() => act("REVOKE", m.revision)}
                    >
                      {m.status === "PENDING" ? "Decline" : "Remove access"}
                    </button>
                  </div>
                ))}
              </details>
            )}
          </>
        )}
        {message && (
          <div role="status">
            {message}{" "}
            {job && (
              <a className={s.textButton} href="#jobs">
                View job {job.slice(0, 8)} →
              </a>
            )}
          </div>
        )}
      </div>
    </section>
  );
}
