import { useEffect, useState } from "react";
import { SpaceCat } from "./space-cat";
import styles from "./wake.module.css";

// The ordinary authenticated dashboard requests are the readiness signal.
// Mount only while data is pending and give fast responses time to finish.
export function ComputeWait() {
  const [phase, setPhase] = useState<"quiet" | "waiting" | "offline">("quiet");
  useEffect(() => {
    const show = window.setTimeout(() => setPhase("waiting"), 1200);
    const timeout = window.setTimeout(() => setPhase("offline"), 90000);
    return () => {
      window.clearTimeout(show);
      window.clearTimeout(timeout);
    };
  }, []);
  if (phase === "quiet") return null;
  return (
    <div className={styles.compact} role="status">
      <SpaceCat />
      <div>
        <strong>
          <i />
          {phase === "offline"
            ? "Compute is taking longer than usual"
            : "Waking up your workspace"}
        </strong>
        <p>
          {phase === "offline"
            ? "Check your connection. We’ll keep trying while this tab is open."
            : "The compute service may be napping. Jobs and machines will appear automatically."}
        </p>
      </div>
    </div>
  );
}
