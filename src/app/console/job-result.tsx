import { useEffect, useState } from "react";
import styles from "./console.module.css";

type Regression = {
  device: "directml" | "cuda";
  epochs: number;
  weights: number[];
  bias: number;
  meanSquaredError: number;
};

type DigitResult = { model: "digits-v1"; predictions: number[] };
function readResult(
  value: (Regression & { schemaVersion: number }) | DigitResult,
) {
  if ("model" in value) {
    if (
      value.model !== "digits-v1" ||
      !Array.isArray(value.predictions) ||
      !value.predictions.length ||
      value.predictions.length > 64 ||
      !value.predictions.every((n) => Number.isInteger(n) && n >= 0 && n < 10)
    )
      throw Error("Invalid predictions");
    return value;
  }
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
  const [result, setResult] = useState<Regression | DigitResult | null>();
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
  if ("predictions" in result) {
    const csv = [
      "image,digit",
      ...result.predictions.map((n, i) => i + 1 + "," + n),
    ].join("\n");
    return (
      <section className={styles.output} aria-label="Digit predictions">
        <div className={styles.heading}>
          <strong>Verified predictions</strong>
          <small>Digits v1 · {result.predictions.length} images</small>
        </div>
        <p>{result.predictions.join("  ·  ")}</p>
        <a
          className={styles.textButton}
          href={"data:text/csv;charset=utf-8," + encodeURIComponent(csv)}
          download={"digits-" + jobId + ".csv"}
        >
          Download CSV ↓
        </a>
      </section>
    );
  }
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
