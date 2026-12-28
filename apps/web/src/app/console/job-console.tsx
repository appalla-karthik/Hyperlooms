"use client";

import { useCallback, useEffect, useRef, useState } from "react";
import { summarizeJobs, type JobOverview } from "./workspace-summary";
import { Icon, Modal } from "./ui";
import type { View, JobTarget } from "./workspace-client";
import { GpuLobby } from "./gpu-lobby";
import type { ProviderOverview } from "./workspace-summary";
import { DigitInput, EligiblePCs } from "./digit-input";
import { JobResult } from "./job-result";
import styles from "./console.module.css";

type Recipe = {
  recipeId: string;
  name: string;
  maxRuntimeSeconds: number;
  minVramBytes: number;
  executionBackend?: string;
};
export type Job = {
  jobId: string;
  recipeId: string;
  state: string;
  createdAt: string;
  updatedAt: string;
  stopRequested: boolean;
  targetNodeId?: string | null;
};
type Snapshot = { recipes: Recipe[]; jobs: Job[] };

const cancellable = new Set([
  "CREATED",
  "QUEUED",
  "RETRY_WAIT",
  "LEASED",
  "STARTING",
  "RUNNING",
  "UPLOADING_RESULTS",
]);

const example = JSON.stringify(
  {
    schemaVersion: 1,
    features: [[1], [2], [3], [4]],
    targets: [2, 4, 6, 8],
    epochs: 20,
    learningRate: 0.01,
  },
  null,
  2,
);

export function JobConsole({
  target,
  onOverview,
  lobby,
  view,
  composing,
  noCapacity,
  onCompose,
  onClose,
}: {
  view: View;
  target: JobTarget | null;
  composing: boolean;
  noCapacity: boolean;
  onCompose: () => void;
  onClose: () => void;
  onOverview?: (overview: JobOverview | null, expired?: boolean) => void;
  lobby?: { machines: ProviderOverview | null | undefined };
}) {
  const [snapshot, setSnapshot] = useState<Snapshot>({ recipes: [], jobs: [] });
  const [recipeId, setRecipeId] = useState("");
  const [machine, setMachine] = useState("");
  const [input, setInput] = useState(example);
  const [loading, setLoading] = useState(true);
  const [loadError, setLoadError] = useState(false);
  const [busy, setBusy] = useState(false);
  const [query, setQuery] = useState("");
  const [expanded, setExpanded] = useState<string | null>(null);
  const [filter, setFilter] = useState("");
  const [message, setMessage] = useState("");
  const [loadMessage, setLoadMessage] = useState("");

  const refreshing = useRef<AbortController | null>(null);
  const refresh = useCallback(
    async (replace = false) => {
      if (refreshing.current && !replace) return;
      refreshing.current?.abort();
      const request = new AbortController();
      refreshing.current = request;
      let expired = false;
      try {
        const response = await fetch("/api/console", {
          cache: "no-store",
          signal: AbortSignal.any([request.signal, AbortSignal.timeout(15000)]),
        });
        expired = response.status === 401;
        if (!response.ok)
          throw new Error(
            expired
              ? "Session expired. Sign in again."
              : "Reconnecting to job activity…",
          );
        const next = (await response.json()) as Snapshot;
        if (request.signal.aborted) return;
        setSnapshot(next);
        setLoadError(false);
        setLoadMessage("");
        onOverview?.(summarizeJobs(next));
        setRecipeId((current) =>
          next.recipes.some((r) => r.recipeId === current)
            ? current
            : next.recipes[0]?.recipeId || "",
        );
      } catch (error) {
        if (request.signal.aborted) return;
        setSnapshot({ recipes: [], jobs: [] });
        setRecipeId("");
        setLoadError(true);
        onOverview?.(null, expired);
        setLoadMessage(
          error instanceof Error ? error.message : "Could not load jobs",
        );
      } finally {
        if (refreshing.current === request) {
          refreshing.current = null;
          setLoading(false);
        }
      }
    },
    [onOverview],
  );

  useEffect(() => {
    const update = () => {
      if (!document.hidden) void refresh();
    };
    document.addEventListener("visibilitychange", update);
    const initial = window.setTimeout(update, 0);
    const timer = window.setInterval(update, 10000);
    return () => {
      document.removeEventListener("visibilitychange", update);
      refreshing.current?.abort();
      refreshing.current = null;
      window.clearTimeout(initial);
      window.clearInterval(timer);
    };
  }, [refresh]);

  async function submit(event: React.FormEvent<HTMLFormElement>) {
    event.preventDefault();
    setMessage("");
    const fields = new FormData(event.currentTarget);
    const chosen =
      target?.nodeId ??
      (needsMachine ? String(fields.get("machine") || "") : undefined);
    if (!recipe || (needsMachine && !chosen)) {
      setMessage("Select an eligible machine first.");
      return;
    }
    if (digits && !fields.get("digits")) {
      setMessage("Check the image file or reset to the examples.");
      return;
    }
    let parsed: unknown;
    try {
      parsed = JSON.parse(
        digits
          ? String(fields.get("digits"))
          : target || needsMachine
            ? example
            : input,
      );
    } catch {
      setMessage("Input must be valid JSON.");
      return;
    }
    setBusy(true);
    try {
      const response = await fetch("/api/console", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({
          recipeId: target?.recipeId ?? recipeId,
          targetNodeId: chosen,
          input: parsed,
        }),
      });
      const result = (await response.json()) as {
        jobId?: string;
        error?: string;
      };
      if (!response.ok)
        throw new Error(
          result.jobId
            ? `${result.error} Job ID: ${result.jobId}`
            : result.error || "Submission failed",
        );
      if (chosen && result.jobId) {
        setExpanded(result.jobId);
        setFilter("");
        setQuery("");
        onClose();
        window.location.hash = "jobs";
      }
      setMessage(
        chosen
          ? ""
          : `Job ${result.jobId} queued. Waiting for an eligible provider.`,
      );
      await refresh();
    } catch (error) {
      setMessage(error instanceof Error ? error.message : "Submission failed");
    } finally {
      setBusy(false);
    }
  }

  async function cancel(jobId: string) {
    setBusy(true);
    try {
      const response = await fetch(`/api/console/jobs/${jobId}/cancel`, {
        method: "POST",
        signal: AbortSignal.timeout(15000),
      });
      const result = (await response.json()) as { state?: string };
      setMessage(
        response.ok
          ? result.state === "CANCELED"
            ? `Job ${jobId} canceled.`
            : `Stop requested for job ${jobId}. Waiting for final status.`
          : response.status === 409
            ? "Job state changed. Check its latest status."
            : "Stop unconfirmed. Check the job and retry if still active.",
      );
    } catch {
      setMessage("Stop unconfirmed. Check the job and retry if still active.");
    } finally {
      await refresh(true);
      setBusy(false);
    }
  }

  const overview = view === "overview";
  const recipe = snapshot.recipes.find(
    (r) => r.recipeId === (target?.recipeId ?? recipeId),
  );
  const digits = recipe?.executionBackend === "native_digits";
  const needsMachine =
    !target && (digits || recipe?.executionBackend === "windows_directml");
  function recipeName(job: Job) {
    return (
      snapshot.recipes.find((r) => r.recipeId === job.recipeId)?.name ||
      job.recipeId
    );
  }
  function specs(r: Recipe) {
    if (r.executionBackend === "native_digits")
      return "Private · 1–64 binary images · 180s limit";
    if (r.name === "windows-directml-uhd620-linear-v1-test") {
      return `Intel UHD 620 · Shared memory · Fixed sample · ${r.maxRuntimeSeconds}s time limit`;
    }
    return (
      (r.minVramBytes / 1073741824).toLocaleString(undefined, {
        maximumFractionDigits: 2,
      }) +
      " GiB min. VRAM · " +
      r.maxRuntimeSeconds +
      "s time limit"
    );
  }
  const rows = overview
    ? snapshot.jobs.slice(0, 5)
    : snapshot.jobs.filter(
        (job) =>
          (!filter || job.state === filter) &&
          (job.jobId + " " + recipeName(job))
            .toLowerCase()
            .includes(query.trim().toLowerCase()),
      );

  return (
    <>
      {view === "network" && lobby && (
        <GpuLobby
          jobs={loadError ? null : loading ? undefined : snapshot.jobs}
          machines={lobby.machines}
          showJob={(id) => {
            setExpanded(id);
            setFilter("");
            setQuery(id);
            void refresh(true);
          }}
        />
      )}
      {composing && (
        <Modal
          title={target ? "Send job" : "Prepare a job"}
          onClose={() => {
            setMessage("");
            onClose();
          }}
        >
          <p className={styles.muted}>
            {digits ? (
              "Predict digits from binary pixels using the approved GPU classifier."
            ) : target ? (
              <>
                Train a small linear regression model on{" "}
                <strong>{target.name}</strong> using Windows DirectML. This job
                can only run on that PC.
              </>
            ) : (
              "Choose an approved recipe and review its input before queuing."
            )}
          </p>
          <form onSubmit={submit} className={styles.form}>
            {target ? (
              <div className={styles.destination}>
                <small>Target machine</small>
                <strong>{target.name}</strong>
                <code>{target.nodeId}</code>
                <small>Approved recipe</small>
                <strong>
                  {digits
                    ? "Digit recognition · GPU"
                    : "Linear regression · DirectML"}
                </strong>
              </div>
            ) : (
              <>
                <label htmlFor="recipe">Approved recipe</label>
                <select
                  id="recipe"
                  value={recipeId}
                  onChange={(event) => setRecipeId(event.target.value)}
                  disabled={!snapshot.recipes.length || busy}
                >
                  {!snapshot.recipes.length && (
                    <option value="">No approved recipe available</option>
                  )}
                  {snapshot.recipes.map((r) => (
                    <option key={r.recipeId} value={r.recipeId}>
                      {r.executionBackend === "native_digits"
                        ? "Digit recognition · GPU"
                        : r.name}
                    </option>
                  ))}
                </select>
                {needsMachine && (
                  <a
                    href="#machines"
                    className={styles.textButton}
                    onClick={onClose}
                  >
                    Choose a reviewed PC in Machines <Icon name="arrow" />
                  </a>
                )}
              </>
            )}
            {recipe && <small>{specs(recipe)}</small>}
            {needsMachine && recipe && (
              <EligiblePCs
                key={recipe.recipeId}
                recipeId={recipe.recipeId}
                selected={machine}
                onSelection={setMachine}
              />
            )}
            {digits ? (
              <DigitInput />
            ) : target || needsMachine ? (
              <details className={styles.sample}>
                <summary>Sample input · 4 rows · 20 epochs</summary>
                {recipe?.name === "windows-directml-uhd620-linear-v1-test" && (
                  <p>
                    Learn to double a number using four examples. Expect a
                    weight near 1.758, bias near 0.558 and mean squared error
                    near 0.075.
                  </p>
                )}
                <pre>{example}</pre>
              </details>
            ) : (
              <>
                <div className={styles.heading}>
                  <label htmlFor="input">Input · request.json</label>
                  <button
                    type="button"
                    className={styles.textButton}
                    onClick={() => {
                      try {
                        const formatted = JSON.stringify(
                          JSON.parse(input),
                          null,
                          2,
                        );
                        if (formatted.length > 32768) {
                          setMessage(
                            "Formatted input exceeds the length limit.",
                          );
                          return;
                        }
                        setInput(formatted);
                        setMessage("");
                      } catch {
                        setMessage("Input must be valid JSON.");
                      }
                    }}
                  >
                    Format JSON
                  </button>
                </div>
                <textarea
                  id="input"
                  value={input}
                  onChange={(event) => setInput(event.target.value)}
                  spellCheck={false}
                  rows={10}
                  maxLength={32768}
                />
              </>
            )}
            <button
              className={styles.primary}
              disabled={
                !recipe ||
                busy ||
                loading ||
                loadError ||
                (needsMachine && !machine)
              }
            >
              {busy ? "Submitting…" : target ? "Send job" : "Queue workload"}
              <Icon name="arrow" />
            </button>
          </form>
          {loadMessage && (
            <p className={styles.warning} role="alert">
              {loadMessage}
            </p>
          )}
          {message && (
            <p className={styles.message} role="status">
              {message}
            </p>
          )}
        </Modal>
      )}

      {view === "recipes" && (
        <section className={styles.panel} aria-label="Approved recipes">
          <div className={styles.heading}>
            <h2>Approved recipes</h2>
            <button
              className={styles.iconButton}
              aria-label="Refresh"
              onClick={() => void refresh()}
            >
              <Icon name="refresh" />
            </button>
          </div>
          {snapshot.recipes.map((r) => (
            <div className={styles.recipe} key={r.recipeId}>
              <Icon name="recipes" size={22} />
              <div>
                <strong>{r.name}</strong>
                <small>{specs(r)}</small>
              </div>
              <button
                className={styles.secondary}
                onClick={() => {
                  setRecipeId(r.recipeId);
                  setMessage("");
                  onCompose();
                }}
              >
                Use recipe
                <Icon name="arrow" size={15} />
              </button>
            </div>
          ))}
          {!snapshot.recipes.length && (
            <div className={styles.empty}>
              {loading
                ? "Loading recipes…"
                : loadError
                  ? "Recipes unavailable."
                  : "No approved recipes yet."}
            </div>
          )}
        </section>
      )}

      {(overview || view === "jobs") && (
        <section className={styles.panel} aria-label="Activity">
          <div className={styles.heading}>
            <h2>Job activity</h2>
            <div className={styles.actions}>
              <button
                className={styles.iconButton}
                title="Refresh jobs"
                aria-label="Refresh"
                onClick={() => void refresh()}
              >
                <Icon name="refresh" size={16} />
              </button>
              {overview && (
                <a href="#jobs" className={styles.textButton}>
                  View all <Icon name="arrow" size={16} />
                </a>
              )}
            </div>
          </div>
          {!overview && (
            <div className={styles.searchRow}>
              <label className={styles.search}>
                <Icon name="search" size={16} />
                <input
                  type="search"
                  aria-label="Search jobs"
                  value={query}
                  onChange={(event) => setQuery(event.target.value)}
                  placeholder="Search recipe or job ID"
                />
              </label>
              <select
                aria-label="Filter by status"
                value={filter}
                onChange={(event) => setFilter(event.target.value)}
              >
                <option value="">All statuses</option>
                {Array.from(
                  new Set([...snapshot.jobs.map((j) => j.state), filter]),
                )
                  .filter(Boolean)
                  .map((state) => (
                    <option key={state}>{state}</option>
                  ))}
              </select>
            </div>
          )}
          {loading || loadError || !rows.length ? (
            <div className={styles.empty}>
              <Icon name="box" size={30} />
              <strong>
                {loading
                  ? "Loading jobs…"
                  : loadError
                    ? loadMessage
                    : snapshot.jobs.length
                      ? "No matching jobs"
                      : "No jobs yet."}
              </strong>
              {!loading && !loadError && !snapshot.jobs.length && (
                <button className={styles.secondary} onClick={onCompose}>
                  <Icon name="add" size={16} />
                  New workload
                </button>
              )}
            </div>
          ) : (
            <>
              <div className={styles.tableHead}>
                <span>Workload</span>
                <span>Status</span>
                <span>Submitted</span>
              </div>
              {rows.map((job) => {
                const open = expanded === job.jobId;
                const state = job.state.toLowerCase().replaceAll("_", " ");
                const stopping =
                  job.stopRequested && cancellable.has(job.state);
                return (
                  <div key={job.jobId} className={styles.job}>
                    <button
                      className={styles.jobRow}
                      aria-expanded={open}
                      onClick={() => setExpanded(open ? null : job.jobId)}
                    >
                      <span className={styles.jobName}>
                        <span className={styles.cube}>
                          <Icon name="box" />
                        </span>
                        <span>
                          <strong title={recipeName(job)}>
                            {recipeName(job)}
                          </strong>
                          <code>{job.jobId.slice(0, 8)}</code>
                        </span>
                      </span>
                      <span className={styles.badge} data-state={job.state}>
                        <i />
                        {stopping ? "Stopping" : state}
                      </span>
                      <time dateTime={job.createdAt}>
                        {new Date(job.createdAt).toLocaleDateString(undefined, {
                          month: "short",
                          day: "numeric",
                        })}
                        <small>
                          {new Date(job.createdAt).toLocaleTimeString(
                            undefined,
                            { hour: "2-digit", minute: "2-digit" },
                          )}
                        </small>
                      </time>
                      <Icon name={open ? "down" : "right"} size={15} />
                    </button>
                    {open && (
                      <div className={styles.details}>
                        <strong>{recipeName(job)}</strong>
                        <code>Job ID · {job.jobId}</code>
                        {job.targetNodeId && (
                          <code>Target PC · {job.targetNodeId}</code>
                        )}
                        {stopping && (
                          <small>
                            Stop requested. The server will reject late results.
                          </small>
                        )}
                        {job.state === "RETRY_WAIT" && !stopping && (
                          <small>
                            The lease expired. Check the provider before
                            starting a new job.
                          </small>
                        )}
                        {job.targetNodeId &&
                          job.state === "QUEUED" &&
                          !stopping && (
                            <small>
                              Waiting for this PC. No other machine can take
                              this job.
                            </small>
                          )}
                        <small>
                          Updated {new Date(job.updatedAt).toLocaleString()}
                        </small>
                        {job.state === "SUCCEEDED" && (
                          <JobResult jobId={job.jobId} />
                        )}
                        {job.state === "SUCCEEDED" && (
                          <a
                            className={styles.secondary}
                            href={"/api/console/jobs/" + job.jobId + "/result"}
                          >
                            Download verified artifact <Icon name="arrow" />
                          </a>
                        )}
                        {!job.stopRequested && cancellable.has(job.state) && (
                          <button
                            className={styles.danger}
                            disabled={busy}
                            onClick={() => {
                              if (
                                window.confirm("Cancel job " + job.jobId + "?")
                              )
                                void cancel(job.jobId);
                            }}
                          >
                            Cancel job
                          </button>
                        )}
                      </div>
                    )}
                  </div>
                );
              })}
              {overview &&
                noCapacity &&
                rows.some(
                  (job) => job.state === "QUEUED" && !job.stopRequested,
                ) && (
                  <div className={styles.queueNote}>
                    <Icon name="clock" size={17} />
                    <div>
                      <strong>No available machines</strong>
                      <p>
                        Queued jobs need an eligible GPU and an active
                        scheduler.
                      </p>
                    </div>
                  </div>
                )}
            </>
          )}
          {message && !composing && (
            <p className={styles.message} role="status">
              {message}
            </p>
          )}
        </section>
      )}
    </>
  );
}
