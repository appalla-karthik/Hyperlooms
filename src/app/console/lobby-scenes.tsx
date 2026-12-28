import { useEffect, useState } from "react";
import { shortName, type PoolEntry } from "./use-circle-pool";
import { CompletionChart } from "./explore-network";
import type { Job } from "./job-console";
import { PoolArt } from "./pool-art";
import { Icon } from "./ui";
import c from "./gpu-lobby.module.css";

export function alias(o: PoolEntry) {
  return o.id.slice(0, 6).toUpperCase();
}
export function memory(o: PoolEntry) {
  return o.vram ? Number((o.vram / 2 ** 30).toFixed(1)) + " GiB" : "Shared";
}
export function clock(ms: number) {
  const n = Math.max(0, Math.ceil(ms / 1000));
  return Math.floor(n / 60) + ":" + String(n % 60).padStart(2, "0");
}
const signals = {
  OPEN: ["Opened a slot", "Available"],
  RESERVED: ["Reserved for a sample", "Reserved"],
  STARTING: ["Starting DirectML", "Starting"],
  TRAINING: ["Training a model", "Training"],
  RETURNING: ["Returning a result", "Returning"],
  BUSY: ["Processing a sample", "Computing"],
} as const;
function stage(o: PoolEntry) {
  return o.phase ?? (o.state === "AVAILABLE" ? "OPEN" : o.state);
}

export function Spotlight({
  leader,
  paused,
  onPause,
  offers,
  watch,
  onWatch,
  onSelect,
  age,
  stale,
}: {
  leader?: string | null;
  paused: boolean;
  onPause: (paused: boolean) => void;
  offers: PoolEntry[];
  watch: string;
  onWatch: (id: string) => void;
  onSelect?: (id: string) => void;
  age: number;
  stale: boolean;
}) {
  const [hovered, setHovered] = useState(false);
  // Walk through each distinct model before repeating a model. This order
  // never affects the oldest-first reservation queue or the user's pin.
  const busy = offers.find((o) => o.state === "BUSY");
  const popular = offers.find((o) => o.model === leader);
  const ordered = new Set<PoolEntry>();
  if (busy) ordered.add(busy);
  if (popular && popular.model !== busy?.model) ordered.add(popular);
  const models = new Set(Array.from(ordered, (o) => o.model));
  for (const offer of offers) {
    if (!models.has(offer.model)) ordered.add(offer);
    models.add(offer.model);
  }
  for (const offer of offers) ordered.add(offer);
  const rotation = Array.from(ordered);
  const idx = Math.max(
    0,
    rotation.findIndex((o) => o.id === watch),
  );
  const current = rotation[idx];
  const nextId = rotation[(idx + 1) % rotation.length]?.id;
  const free = current?.state === "AVAILABLE";
  const controls = offers.length > 1;
  const running = controls && !paused && !stale && !hovered;
  useEffect(() => {
    if (!running || !nextId) return;
    const timer = setTimeout(() => onWatch(nextId), 6000);
    return () => clearTimeout(timer);
  }, [current?.id, nextId, running, onWatch]);
  function step(delta: number) {
    onPause(true);
    onWatch(rotation[(idx + delta + rotation.length) % rotation.length]!.id);
  }
  return (
    <section
      className={c.spot}
      aria-label="GPU spotlight"
      onPointerEnter={(e) => {
        if (e.pointerType === "mouse") setHovered(true);
      }}
      onPointerLeave={() => setHovered(false)}
      onFocus={(e) => {
        if (e.target.matches(":focus-visible")) onPause(true);
      }}
    >
      <h2>
        <Icon name="machines" size={16} /> GPU spotlight
        {controls && (
          <span>
            <button aria-label="Previous GPU" onClick={() => step(-1)}>
              ‹
            </button>
            <button aria-label="Next GPU" onClick={() => step(1)}>
              ›
            </button>
          </span>
        )}
      </h2>
      <div className={c.stage} key={current?.id}>
        <PoolArt
          running={!stale && current?.state === "BUSY"}
          integrated={current?.vram === 0}
        />
        {current && current.model === leader && !stale && (
          <span
            className={c.popular}
            title="Most completed opt-in Circle samples over the past seven days"
          >
            Most used · 7d
          </span>
        )}
      </div>
      {current ? (
        <div className={c.broadcast}>
          <div className={c.subtitle}>
            <span data-state={stale ? "STALE" : current.state}>
              {stale ? "Last seen" : signals[stage(current)][1]}
            </span>
            <code>{alias(current)}</code>
          </div>
          <strong>{shortName(current)}</strong>
          <p>{memory(current)} · Windows DirectML</p>
          {free ? (
            <>
              <div className={c.window}>
                Offer closes in{" "}
                <b>{stale ? "—" : clock(current.remainingMs - age)}</b>
              </div>
              <button
                className={c.pick}
                disabled={stale || !onSelect}
                onClick={() => onSelect?.(current.id)}
              >
                Select this GPU →
              </button>
            </>
          ) : (
            <div className={c.steps}>
              {["Reserve", "Train", "Return"].map((label, i) => (
                <span
                  key={label}
                  data-filled={
                    !stale &&
                    i <=
                      (stage(current) === "RETURNING"
                        ? 2
                        : current.state === "BUSY" &&
                            stage(current) !== "STARTING"
                          ? 1
                          : 0)
                  }
                >
                  {label}
                </span>
              ))}
            </div>
          )}
        </div>
      ) : (
        <div className={c.broadcast}>
          <strong>{stale ? "Awaiting an update" : "Waiting for a GPU"}</strong>
          <p>
            See reservations, training and result transfers when the next offer
            opens.
          </p>
        </div>
      )}
      {controls && (
        <div className={c.rotation}>
          <span>
            {idx + 1} / {rotation.length}
          </span>
          <button
            disabled={stale}
            onClick={() => {
              setHovered(false);
              onPause(!paused);
            }}
          >
            {paused ? "▶ Resume" : "Ⅱ Pause"}
          </button>
        </div>
      )}
    </section>
  );
}

export function CircleWire({
  hours,
  activity,
  offers,
  watch,
  onWatch,
  age,
  stale,
}: {
  hours?: number[] | null;
  activity?: { minutesAgo: number; completed: number }[];
  offers: PoolEntry[];
  watch: string;
  onWatch: (id: string) => void;
  age: number;
  stale: boolean;
}) {
  const [expanded, setExpanded] = useState(false);
  const [history, setHistory] = useState(false);
  const events = [...offers].sort(
    (a, b) => (a.phaseAgeMs ?? Infinity) - (b.phaseAgeMs ?? Infinity),
  );
  return (
    <section className={c.wire} aria-label="Circle activity">
      <h2>
        <Icon name="jobs" size={17} /> Circle activity
        {offers.length > 4 && !history ? (
          <button onClick={() => setExpanded(!expanded)}>
            {expanded ? "Show less" : "Show all " + offers.length}
          </button>
        ) : (
          <small>
            {stale
              ? "Last snapshot"
              : history
                ? "Delayed · 1 min"
                : "Current offers"}
          </small>
        )}
      </h2>
      {activity && (
        <div className={c.switcher}>
          <button aria-pressed={!history} onClick={() => setHistory(false)}>
            Now
          </button>
          <button aria-pressed={history} onClick={() => setHistory(true)}>
            Completed · 24h
          </button>
        </div>
      )}
      {history ? (
        <div>
          {stale ? (
            <p>Reconnect to refresh shared completions.</p>
          ) : activity?.length ? (
            <>
              {hours && <CompletionChart hours={hours} />}
              {activity.map((a) => (
                <div
                  className={c.event}
                  key={a.minutesAgo}
                  data-state="AVAILABLE"
                >
                  <Icon name="check" size={16} />
                  <span>
                    {a.completed} Circle{" "}
                    {a.completed === 1 ? "sample" : "samples"} completed
                  </span>
                  <small>
                    {a.minutesAgo < 60
                      ? a.minutesAgo + "m"
                      : Math.floor(a.minutesAgo / 60) +
                        "h " +
                        (a.minutesAgo % 60) +
                        "m"}{" "}
                    ago
                  </small>
                </div>
              ))}
              <p>
                Latest 12 active minutes. Only runs shared by both members
                appear here.
              </p>
            </>
          ) : (
            <p>
              No shared completions in the last 24 hours. Both members must opt
              in before a job starts.
            </p>
          )}
        </div>
      ) : !events.length ? (
        <p>
          {stale
            ? "Activity will resume on reconnect."
            : "New offers, reservations and training updates appear here."}
        </p>
      ) : (
        <div>
          {events.slice(0, expanded ? undefined : 4).map((o) => {
            const seconds = Math.floor(((o.phaseAgeMs ?? 0) + age) / 1000);
            return (
              <button
                key={o.id}
                className={c.event}
                data-state={stale ? "STALE" : o.state}
                aria-pressed={o.id === watch}
                onClick={() => onWatch(o.id)}
                title="Show in GPU spotlight"
              >
                <Icon
                  name={
                    o.state === "BUSY"
                      ? "jobs"
                      : o.state === "AVAILABLE"
                        ? "add"
                        : "clock"
                  }
                  size={16}
                />
                <span>
                  <b>{shortName(o)}</b> {signals[stage(o)][0].toLowerCase()}
                </span>
                <small>
                  {stale || o.phaseAgeMs == null
                    ? "—"
                    : seconds < 60
                      ? seconds + "s ago"
                      : Math.floor(seconds / 60) + "m ago"}
                </small>
                <Icon name="right" size={14} />
              </button>
            );
          })}
        </div>
      )}
    </section>
  );
}

export function MyRuns({
  jobs,
  showJob,
}: {
  jobs?: Job[] | null;
  showJob: (id: string) => void;
}) {
  return (
    <section className={c.runs}>
      <h2>
        My jobs <a href="#jobs">View all ↗</a>
      </h2>
      {!jobs?.length ? (
        <p>
          {jobs === null
            ? "Job history unavailable."
            : jobs
              ? "Your runs and results appear here."
              : "Checking your jobs…"}
        </p>
      ) : (
        [...jobs]
          .sort((a, b) => Date.parse(b.updatedAt) - Date.parse(a.updatedAt))
          .slice(0, 3)
          .map((j) => (
            <a href="#jobs" key={j.jobId} onClick={() => showJob(j.jobId)}>
              <Icon
                name={j.state === "SUCCEEDED" ? "check" : "box"}
                size={15}
              />
              <code>{j.jobId.slice(0, 8)}</code>
              <span>
                {j.stopRequested
                  ? "stopping"
                  : j.state.toLowerCase().replaceAll("_", " ")}
              </span>
            </a>
          ))
      )}
    </section>
  );
}
