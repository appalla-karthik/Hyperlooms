import { useCallback, useEffect, useRef, useState } from "react";

export type PoolEntry = {
  id: string;
  model: string;
  vram: number;
  backend: "windows_directml";
  state: "AVAILABLE" | "RESERVED" | "BUSY";
  phase?: "OPEN" | "RESERVED" | "TRAINING" | "STARTING" | "RETURNING";
  phaseAgeMs?: number;
  freshMs: number;
  remainingMs: number;
};

export function shortName(o: PoolEntry) {
  return o.model.replace(/\(R\)|\(TM\)/gi, "").replace(/^AMD /, "");
}

type Snapshot = {
  hourlyCompletions?: number[] | null;
  mostUsedModel?: string | null;
  activity?: { minutesAgo: number; completed: number }[];
  sharingActivity?: boolean;
  membership: "NONE" | "REVOKED" | "PENDING" | "ACTIVE";
  enabled: boolean;
  truncated: boolean;
  offers: PoolEntry[];
  requested: number;
};

const path = "/api/console/circle";
const interval = 10_000;

export function useCirclePool() {
  const [pool, setPool] = useState<Snapshot>();
  const [now, setNow] = useState(0);
  const [error, setError] = useState<"offline" | "expired">();
  const [reading, setReading] = useState(false);
  const [sending, setSending] = useState(false);
  const [changing, setChanging] = useState(false);
  const [preferenceError, setPreferenceError] = useState(false);
  const [notice, setNotice] = useState("");
  const [job, setJob] = useState("");
  const [pin, setPin] = useState("");
  const [retry, setRetry] = useState<{
    requestId: string;
    pin: string | null;
  }>();
  const reader = useRef<AbortController | null>(null);
  const posting = useRef(false);

  const refresh = useCallback(async () => {
    if (document.hidden) return;
    reader.current?.abort();
    const controller = new AbortController();
    reader.current = controller;
    setReading(true);
    const requested = Date.now();
    try {
      const response = await fetch(path + "?view=pool", {
        cache: "no-store",
        signal: AbortSignal.any([
          controller.signal,
          AbortSignal.timeout(12000),
        ]),
      });
      if (controller.signal.aborted) return;
      if (response.status === 401 || response.status === 403) {
        setPool(undefined);
        setPin("");
        setRetry(undefined);
        setJob("");
        setNotice("");
        setError("expired");
        return;
      }
      if (!response.ok) throw new Error();
      const data: Snapshot = await response.json();
      if (controller.signal.aborted) return;
      if (
        !Array.isArray(data.offers) ||
        typeof data.enabled !== "boolean" ||
        !["NONE", "PENDING", "ACTIVE", "REVOKED"].includes(data.membership)
      )
        throw new Error();
      if (data.membership !== "ACTIVE") {
        setPin("");
        setRetry(undefined);
        setJob("");
      }
      setPool({ ...data, requested });
      setNow(Date.now());
      setError(undefined);
    } catch {
      if (!controller.signal.aborted) setError("offline");
    } finally {
      if (reader.current === controller) {
        reader.current = null;
        setReading(false);
      }
    }
  }, []);

  useEffect(() => {
    function visibility() {
      reader.current?.abort();
      reader.current = null;
      setPool(undefined);
      if (!document.hidden) void refresh();
    }
    const initial = setTimeout(visibility, 0);
    const tick = setInterval(() => {
      if (!document.hidden) setNow(Date.now());
    }, 1000);
    const poll = setInterval(() => {
      if (!reader.current && !posting.current) void refresh();
    }, interval);
    document.addEventListener("visibilitychange", visibility);
    window.addEventListener("online", visibility);
    return () => {
      reader.current?.abort();
      clearTimeout(initial);
      clearInterval(tick);
      clearInterval(poll);
      document.removeEventListener("visibilitychange", visibility);
      window.removeEventListener("online", visibility);
    };
  }, [refresh]);

  // Start the lifetime at request dispatch so network latency never extends a grant.
  const age = pool ? now - pool.requested : 0;
  const stale = Boolean(error) || age < 0 || age > 2 * interval;
  const offers =
    pool?.membership === "ACTIVE" && pool.enabled
      ? pool.offers.filter(
          (o) =>
            o.backend === "windows_directml" &&
            (stale || Math.min(o.freshMs, o.remainingMs) > age),
        )
      : [];
  async function changeSharing() {
    if (
      !pool ||
      posting.current ||
      stale ||
      reader.current ||
      pool.membership !== "ACTIVE"
    )
      return;
    posting.current = true;
    setChanging(true);
    setPreferenceError(false);
    try {
      const action = pool.sharingActivity ? "HIDE_ACTIVITY" : "SHARE_ACTIVITY";
      const response = await fetch(path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ action }),
        signal: AbortSignal.timeout(18000),
      });
      if (!response.ok || (await response.json()).status !== action)
        throw new Error();
    } catch {
      setPreferenceError(true);
    } finally {
      await refresh();
      posting.current = false;
      setChanging(false);
    }
  }
  async function submit(
    action: "JOIN" | "RUN",
    pin: string | null = null,
    minutes = 0,
  ) {
    if (posting.current || stale || !pool || document.hidden) return;
    const elapsed = Date.now() - pool.requested;
    if (
      elapsed < 0 ||
      elapsed > 2 * interval ||
      (action === "RUN" &&
        !retry &&
        !offers.some(
          (o) =>
            o.state === "AVAILABLE" &&
            (!pin || o.id === pin) &&
            o.remainingMs > elapsed &&
            o.remainingMs - elapsed >= minutes * 60000 &&
            o.freshMs > elapsed,
        ))
    ) {
      setNotice("Availability changed. Check the refreshed pool.");
      await refresh();
      return;
    }
    posting.current = true;
    setSending(true);
    setNotice("");
    setJob("");
    const run =
      action === "RUN"
        ? (retry ?? { requestId: crypto.randomUUID(), pin })
        : undefined;
    if (run) setRetry(run);
    try {
      const res = await fetch(path, {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        signal: AbortSignal.timeout(25000),
        body: JSON.stringify({ action, ...run }),
      });
      if (res.status === 403 || res.status === 409) {
        setRetry(undefined);
        setNotice("Access or availability changed. Review the updated pool.");
        return;
      }
      if (!res.ok) throw new Error();
      const receipt = await res.json();
      if (run) {
        if (receipt.status === "MATCHED" && receipt.jobId) {
          setJob(receipt.jobId);
          setPin("");
          setNotice("GPU reserved. Your sample is queued.");
        } else if (["OFFER_EXPIRED", "NO_AVAILABLE"].includes(receipt.status)) {
          setNotice("That offer closed. No job was queued.");
        } else throw new Error();
        setRetry(undefined);
      }
    } catch {
      setNotice(
        run
          ? "Submission unconfirmed. Check Job activity or retry the same request."
          : "Could not confirm membership. Refresh to check your request.",
      );
    } finally {
      await refresh();
      posting.current = false;
      setSending(false);
    }
  }
  return {
    changeSharing,
    changing,
    preferenceError,
    pool,
    offers,
    age,
    stale,
    error,
    reading,
    sending,
    retry,
    notice,
    job,
    refresh,
    submit,
    pin,
    setPin,
  };
}
