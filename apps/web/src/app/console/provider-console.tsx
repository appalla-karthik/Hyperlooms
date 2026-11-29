"use client";

import { useCallback, useEffect, useState } from "react";
import styles from "./console.module.css";

type Provider = {
  nodeId: string;
  connectionState: "ONLINE" | "OFFLINE";
  enrollmentState: string;
  availabilityState: string;
  lastSeenAt: string | null;
  gpuModel: string | null;
  gpuVerificationState: string | null;
};

export function ProviderConsole() {
  const [providers, setProviders] = useState<Provider[]>([]);
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");

  const refresh = useCallback(async () => {
    try {
      const response = await fetch("/api/console/providers", {
        cache: "no-store",
      });
      if (!response.ok) throw new Error("Provider status unavailable");
      setProviders((await response.json()) as Provider[]);
      setError("");
    } catch {
      setError("Could not refresh provider status. Try again shortly.");
    } finally {
      setLoading(false);
    }
  }, []);

  useEffect(() => {
    const initial = window.setTimeout(() => void refresh(), 0);
    const timer = window.setInterval(() => void refresh(), 10000);
    return () => {
      window.clearTimeout(initial);
      window.clearInterval(timer);
    };
  }, [refresh]);

  return (
    <section className={styles.providerPanel} aria-labelledby="my-providers">
      <div className={styles.panelHead}>
        <span className={styles.technical}>03 / YOUR MACHINES</span>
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
      {error && (
        <p className={styles.message} role="status">
          {error}
        </p>
      )}
      {loading ? (
        <p className={styles.empty}>Loading provider status...</p>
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
                <span className={styles.jobId}>
                  {provider.gpuModel || "Provider machine"}
                </span>
                <span
                  className={styles.state}
                  data-online={provider.connectionState === "ONLINE"}
                >
                  {provider.connectionState}
                </span>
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
            </li>
          ))}
        </ul>
      )}
    </section>
  );
}
