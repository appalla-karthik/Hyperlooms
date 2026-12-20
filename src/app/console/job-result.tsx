import { useEffect, useState } from "react";
import styles from "./console.module.css";

type Regression = {
  device: "directml" | "cuda";
  epochs: number;
  weights: number[];
  bias: number;
  meanSquaredError: number;
};

function readResult(value: Regression & { schemaVersion: number }) {
  if (
    value.schemaVersion !== 1 ||
    !["directml", "cuda"].includes(value.device) ||
    !Number.isInteger(value.epochs) ||
    value.epochs < 1 ||
    value.epochs > 100 ||
    !Array.isArray(value.weights) ||
    !value.weights.length ||
    value.weights.length > 64 ||
    !value.weights.every(Number.isFinite) ||
    !Number.isFinite(value.bias) ||
    !Number.isFinite(value.meanSquaredError) ||
    value.meanSquaredError < 0
  )
    throw new Error("Unsupported result");
  return value;
}

const metric = (n: number) => Number(n.toPrecision(6)).toString();

export function JobResult({ jobId }: { jobId: string }) {
  const [result, setResult] = useState<Regression | null>();
  const [attempt, setAttempt] = useState(0);
  useEffect(() => {
    const controller = new AbortController();
    fetch("/api/console/jobs/" + jobId + "/result", {
      cache: "no-store",
      signal: controller.signal,
    })
      .then((response) => {
        if (!response.ok) throw new Error("Result unavailable");
        return response.json();
      })
      .then(readResult)
      .then((data) => {
        if (!controller.signal.aborted) setResult(data);
      })
      .catch(() => {
        if (!controller.signal.aborted) setResult(null);
      });
    return () => controller.abort();
  }, [jobId, attempt]);

  if (result === undefined)
    return <small role="status">Loading verified result…</small>;
  if (!result)
    return (
      <div role="alert">
        Result preview unavailable.{" "}
        <button
          className={styles.textButton}
          onClick={() => {
            setResult(undefined);
            setAttempt((n) => n + 1);
          }}
        >
          Retry
        </button>
      </div>
    );
  return (
    <section className={styles.output} aria-label="Training result">
      <div className={styles.heading}>
        <strong>Training result</strong>
        <small>
          {result.device === "directml" ? "DirectML" : "CUDA"} · {result.epochs}{" "}
          epochs
        </small>
      </div>
      <dl>
        <div>
          <dt>Mean squared error</dt>
          <dd>{metric(result.meanSquaredError)}</dd>
        </div>
        <div>
          <dt>Bias</dt>
          <dd>{metric(result.bias)}</dd>
        </div>
        <div>
          <dt>Weights</dt>
          <dd>{result.weights.map(metric).join(", ")}</dd>
        </div>
      </dl>
    </section>
  );
}
