"use client";

import Link from "next/link";
import { useEffect, useState } from "react";
import { SpaceCat } from "../../service-wake/space-cat";
import styles from "../../service-wake/wake.module.css";

export function LoginWait({
  signup,
  compute,
}: {
  signup: boolean;
  compute: boolean;
}) {
  const [waiting, setWaiting] = useState(false);
  const [computeReady, setComputeReady] = useState(false);
  const [failed, setFailed] = useState(false);
  const start = "/auth/login/start" + (signup ? "?mode=signup" : "");

  useEffect(() => {
    const controller = new AbortController();
    const { signal } = controller;
    const timers = new Set<number>();
    function later(callback: () => void, ms: number) {
      const id = window.setTimeout(() => {
        timers.delete(id);
        callback();
      }, ms);
      timers.add(id);
    }
    function stop() {
      controller.abort();
      timers.forEach((id) => window.clearTimeout(id));
    }

    // Only initial discovery and the read-only health check can be retried.
    // Authorization callbacks, email actions and token exchanges are never replayed.
    async function attempt(service: "auth" | "compute", tries = 0) {
      const identity = service === "auth";
      try {
        const response = await fetch(identity ? start : "/auth/login/compute", {
          method: "POST",
          cache: "no-store",
          redirect: "error",
          signal,
        });
        if (signal.aborted) return;
        if (identity && response.ok) {
          const { authorization } = await response.json();
          if (signal.aborted) return;
          const target = new URL(authorization);
          if (
            target.protocol !== "https:" &&
            !(
              target.protocol === "http:" &&
              ["localhost", "127.0.0.1"].includes(target.hostname)
            )
          )
            throw new Error();
          stop();
          window.location.replace(target.href);
          return;
        }
        if (!identity && response.status === 204) {
          setComputeReady(true);
          return;
        }
        if (
          response.status >= 400 &&
          response.status < 500 &&
          ![408, 429].includes(response.status)
        ) {
          if (identity) {
            const detail = await response.json().catch(() => null);
            if (signal.aborted) return;
            stop();
            const reason =
              detail?.reason === "private"
                ? "private"
                : response.status === 403 || detail?.reason === "origin"
                  ? "origin"
                  : "unavailable";
            window.location.replace("/console?auth=" + reason);
          }
          return;
        }
      } catch {
        // Temporary network errors follow the same bounded retry schedule.
      }
      if (!signal.aborted)
        later(
          () => void attempt(service, tries + 1),
          Math.min(2000 * (tries + 1), 10000),
        );
    }

    later(() => {
      void attempt("auth");
      if (compute) void attempt("compute");
    }, 0);
    later(() => setWaiting(true), 1200);
    later(() => {
      stop();
      setFailed(true);
    }, 120000);
    return stop;
  }, [start, compute]);

  const action = signup ? "account creation" : "sign-in";
  return (
    <main className={styles.page}>
      <header className={styles.header}>
        <Link className={styles.brand} href="/" prefetch={false}>
          hyperlooms<span>.</span>
        </Link>
        <Link href="/" prefetch={false}>
          ← Back to site
        </Link>
      </header>
      <section className={styles.center}>
        <div className={styles.scene}>
          <SpaceCat />
        </div>
        <div role="status" aria-live="polite">
          <h1>
            {failed
              ? "Still offline"
              : waiting
                ? "Someone hit snooze"
                : "Connecting"}
            <span>.</span>
          </h1>
          <p>
            {failed
              ? "We couldn’t reach the sign-in service. Check your connection or try again in a moment."
              : waiting
                ? `Our sign-in service may be waking up. We’ll open the ${signup ? "sign-up" : "sign-in"} page automatically.`
                : signup
                  ? "Getting your sign-up page ready."
                  : "Getting your sign-in page ready."}
          </p>
        </div>
        {!failed ? (
          <ul className={styles.services} aria-label="Service status">
            <li>
              <i />
              Sign-in <strong>{waiting ? "Waiting" : "Connecting"}</strong>
            </li>
            {compute && (
              <li data-ready={computeReady}>
                <i />
                Compute{" "}
                <strong>
                  {computeReady ? "Ready" : waiting ? "Waiting" : "Connecting"}
                </strong>
              </li>
            )}
          </ul>
        ) : (
          <button
            className={styles.retry}
            onClick={() => window.location.reload()}
          >
            Try again ↗
          </button>
        )}
        <noscript>
          <a className={styles.retry} href={start}>
            Continue to {action} →
          </a>
        </noscript>
      </section>
    </main>
  );
}
