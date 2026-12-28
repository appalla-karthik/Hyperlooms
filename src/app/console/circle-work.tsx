"use client";

import { useState, useEffect, useRef, useCallback } from "react";
import c from "./circle-work.module.css";

type Part = {
  number: number;
  attempt: number;
  jobId: string;
  state: string;
  model: string;
};
type Batch = { id: string; state: string; parts: Part[]; retryable: boolean };
type Work = {
  capacity: number;
  batches: Batch[];
  wallet: {
    allowance: number;
    earned: number;
    spent: number;
    reserved: number;
    available: number;
  };
  statement: { direction: string; units: number; minutesAgo: number }[];
  passports: {
    nodeId: string;
    accepted: number;
    failed: number;
    canceled: number;
    interrupted: number;
    history: string;
    lastSuccessMinutesAgo: number | null;
  }[];
};
type Action = {
  action: "START" | "STOP" | "RETRY";
  requestId: string;
  parts?: number;
  batchId?: string;
};
const path = "/api/console/circle/work";
const label: Record<string, string> = {
  IN_PROGRESS: "In progress",
  SUCCEEDED: "Verified",
  INCOMPLETE: "Incomplete",
  STOPPING: "Stopping",
  STOPPED: "Stopped",
  RETRY_WAIT: "Interrupted",
  CANCELED: "Canceled",
  FAILED: "Failed",
  QUEUED: "Waiting for PC",
  LEASED: "Reserved",
  STARTING: "Starting",
  RUNNING: "Training",
  UPLOADING_RESULTS: "Checking result",
  EXPIRED: "Expired",
};
function ago(minutes: number) {
  return minutes < 1
    ? "Just now"
    : minutes < 60
      ? minutes + "m ago"
      : minutes < 1440
        ? Math.floor(minutes / 60) + "h ago"
        : Math.floor(minutes / 1440) + "d ago";
}
function missing(part: Part) {
  return ["FAILED", "EXPIRED", "RETRY_WAIT", "CANCELED"].includes(part.state);
}

export function CircleWork({
  stale,
  showJob,
}: {
  stale: boolean;
  showJob: (id: string) => void;
}) {
  const [data, setData] = useState<Work>();
  const [parts, setParts] = useState(2);
  const [notice, setNotice] = useState("");
  const [offline, setOffline] = useState(false);
  const [pending, setPending] = useState<Action>();
  const [busy, setBusy] = useState(false);
  const [confirmStop, setConfirmStop] = useState("");
  const lock = useRef(false);
  const controller = useRef<AbortController | null>(null);
  const read = useCallback(async () => {
    controller.current?.abort();
    const next = new AbortController();
    controller.current = next;
    try {
      const res = await fetch(path, {
        cache: "no-store",
        signal: AbortSignal.any([next.signal, AbortSignal.timeout(14000)]),
      });
      if (!res.ok) {
        if (!next.signal.aborted && [401, 403].includes(res.status))
          setData(undefined);
        throw new Error();
      }
      const value: Work = await res.json();
      if (
        !value?.wallet ||
        !Array.isArray(value.batches) ||
        !Array.isArray(value.passports) ||
        !Array.isArray(value.statement)
      )
        throw new Error();
      if (!next.signal.aborted) {
        setData(value);
        setOffline(false);
      }
    } catch {
      if (!next.signal.aborted) setOffline(true);
    }
  }, []);
  useEffect(() => {
    const refresh = () => {
      if (!document.hidden && !lock.current && !stale) void read();
    };
    const first = setTimeout(refresh, 0);
    const timer = setInterval(refresh, 15000);
    document.addEventListener("visibilitychange", refresh);
    return () => {
      clearTimeout(first);
      clearInterval(timer);
      controller.current?.abort();
      document.removeEventListener("visibilitychange", refresh);
    };
  }, [read, stale]);
  async function send(command: Action) {
    if (lock.current || stale) return;
    lock.current = true;
    setBusy(true);
    setNotice("");
    setConfirmStop("");
    try {
      const response = await fetch(path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify(command),
        signal: AbortSignal.timeout(25000),
      });
      if ([400, 401, 403, 404, 409, 422].includes(response.status)) {
        setPending(undefined);
        setNotice(
          response.status === 422
            ? "Not enough available test credits."
            : response.status === 409
              ? "Matching changed. Check the latest batch and GPU availability."
              : "Access changed. Refresh your workspace.",
        );
      } else {
        if (!response.ok || !(await response.json())?.batchId)
          throw new Error();
        setPending(undefined);
        setNotice(
          command.action === "STOP"
            ? "Stop requested. Finished parts stay credited."
            : command.action === "START"
              ? "Batch reserved. Each PC will pick up one part."
              : "Reserved only the missing parts.",
        );
      }
    } catch {
      setPending(command);
      setNotice(
        "No confirmation yet. Check the list or retry the same request.",
      );
    } finally {
      await read();
      lock.current = false;
      setBusy(false);
    }
  }
  const blocked = busy || stale || offline || !!pending;
  if (!data)
    return (
      <div className={c.message} role="status">
        {offline
          ? "Batch service unavailable. Check that your account has Circle access."
          : "Checking available GPUs and credits…"}
      </div>
    );
  const { wallet, capacity } = data;
  return (
    <div className={c.grid}>
      <div className={c.stack}>
        <section className={c.panel}>
          <div className={c.top}>
            <h2>Multi-GPU batch</h2>
            <span>Public sample</span>
          </div>
          <p>
            Fit a different line on each PC. Compare the errors in one report
            after every part passes verification.
          </p>
          <div className={c.parts}>
            {[2, 3, 4].map((n) => (
              <button
                type="button"
                key={n}
                aria-pressed={parts === n}
                disabled={!!pending || busy}
                onClick={() => setParts(n)}
              >
                <svg
                  aria-hidden="true"
                  viewBox="0 0 96 40"
                  width="96"
                  height="40"
                >
                  {Array.from({ length: n }, (_, i) => (
                    <g key={i}>
                      <path
                        d={`M 6 36 L 90 ${36 - (i + 1) * 8}`}
                        stroke="currentColor"
                        strokeWidth="1.5"
                        opacity={0.55 + i * 0.14}
                      />
                      <circle
                        cx="90"
                        cy={36 - (i + 1) * 8}
                        r="2.2"
                        fill="currentColor"
                      />
                    </g>
                  ))}
                </svg>
                {n} GPUs
              </button>
            ))}
          </div>
          <p>
            {stale || offline
              ? "Connection interrupted. Start and retry are paused."
              : capacity >= parts
                ? `${capacity} compatible offers. Each PC trains on 4 public rows for 20 rounds.`
                : "Waiting for compatible offers. Each PC needs 3 minutes left and a batch-capable agent. Only one part can use an Intel UHD 620."}
          </p>
          <div className={c.bar}>
            <button
              className={c.start}
              disabled={blocked || capacity < parts || wallet.available < parts}
              onClick={() =>
                void send({
                  action: "START",
                  parts,
                  requestId: crypto.randomUUID(),
                })
              }
            >
              Start batch · {parts} credits
            </button>
            <small>
              {wallet.available < parts
                ? "Not enough credits."
                : "1 per verified part. Unused holds return automatically."}
            </small>
          </div>
        </section>
        {notice && (
          <div role="status" className={c.message}>
            {notice}{" "}
            {pending && (
              <button
                disabled={busy || stale}
                onClick={() => void send(pending)}
              >
                Retry same request
              </button>
            )}
          </div>
        )}
        <section className={c.panel}>
          <div className={c.top}>
            <h2>Recent batches</h2>
            <button disabled={busy || stale} onClick={() => void read()}>
              Refresh
            </button>
          </div>
          {data.batches.length === 0 && (
            <p>Your batches and combined results will appear here.</p>
          )}
          {data.batches.map((b) => {
            const count = b.parts.filter(missing).length;
            return (
              <article key={b.id} className={c.entry}>
                <div className={c.top}>
                  <strong>
                    {b.id.slice(0, 8)} · {b.parts.length} GPUs
                  </strong>
                  <span>{label[b.state] ?? b.state}</span>
                </div>
                {b.parts.map((p) => (
                  <button
                    className={c.part}
                    key={p.jobId}
                    onClick={() => showJob(p.jobId)}
                  >
                    <span>
                      Part {p.number} · {p.model}
                      {p.attempt > 1 ? ` · Try ${p.attempt}` : ""}
                    </span>
                    <span data-done={p.state === "SUCCEEDED"}>
                      {label[p.state] ?? p.state} ↗
                    </span>
                  </button>
                ))}
                {b.state === "SUCCEEDED" && (
                  <a href={path + "?batchId=" + b.id + "&result=true"} download>
                    Download combined report ↓
                  </a>
                )}
                {b.state === "IN_PROGRESS" &&
                  (confirmStop === b.id ? (
                    <div className={c.bar}>
                      <button
                        disabled={busy}
                        onClick={() =>
                          void send({
                            action: "STOP",
                            batchId: b.id,
                            requestId: crypto.randomUUID(),
                          })
                        }
                      >
                        Stop unfinished parts
                      </button>
                      <button onClick={() => setConfirmStop("")}>
                        Keep running
                      </button>
                    </div>
                  ) : (
                    <button
                      disabled={busy}
                      onClick={() => setConfirmStop(b.id)}
                    >
                      Stop batch
                    </button>
                  ))}
                {b.retryable && (
                  <button
                    disabled={blocked || wallet.available < count}
                    onClick={() =>
                      void send({
                        action: "RETRY",
                        batchId: b.id,
                        requestId: crypto.randomUUID(),
                      })
                    }
                  >
                    Retry missing parts · {count}{" "}
                    {count === 1 ? "credit" : "credits"}
                  </button>
                )}
                {b.state === "INCOMPLETE" && !b.retryable && (
                  <p>Three attempts used. Verified parts remain available.</p>
                )}
              </article>
            );
          })}
        </section>
      </div>
      <div className={c.stack}>
        <section className={c.panel}>
          <h2>Test credits</h2>
          <div className={c.balance}>
            {wallet.available} <small>available</small>
          </div>
          {Object.entries({
            Allowance: wallet.allowance,
            Earned: wallet.earned,
            Spent: wallet.spent,
            Reserved: wallet.reserved,
          }).map(([name, n]) => (
            <div key={name} className={c.line}>
              {name}
              <strong>{n}</strong>
            </div>
          ))}
          <p>
            Earn one by completing a batch part for another member. No cash
            value. Single samples stay free.
          </p>
          {data.statement.length > 0 && (
            <details>
              <summary>Recent transfers</summary>
              {data.statement.map((e, i) => (
                <div className={c.line} key={i}>
                  {ago(e.minutesAgo)}
                  <span>
                    {e.direction === "EARNED" ? "+" : "−"}
                    {e.units}
                  </span>
                </div>
              ))}
            </details>
          )}
        </section>
        <section className={c.panel}>
          <h2>Compute Passport</h2>
          <p>Your PCs · Circle attempts in the last 30 days</p>
          {data.passports.length === 0 && (
            <p>Register a PC to see its history here.</p>
          )}
          {data.passports.map((p) => (
            <div className={c.entry} key={p.nodeId}>
              <div className={c.top}>
                <strong>PC {p.nodeId.slice(0, 8)}</strong>
                <span>{p.history === "NEW" ? "New" : "Established"}</span>
              </div>
              <div className={c.line}>
                Verified
                <strong>
                  {p.accepted} of {p.accepted + p.failed}
                </strong>
              </div>
              <div className={c.line}>
                Failed<strong>{p.failed}</strong>
              </div>
              <div className={c.line}>
                Interrupted<strong>{p.interrupted}</strong>
              </div>
              <div className={c.line}>
                Canceled<strong>{p.canceled}</strong>
              </div>
              {p.lastSuccessMinutesAgo != null && (
                <small>Last verified · {ago(p.lastSuccessMinutesAgo)}</small>
              )}
            </div>
          ))}
        </section>
      </div>
    </div>
  );
}
