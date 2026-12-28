"use client";

import { useEffect, useRef, useState } from "react";
import { Icon } from "./ui";
import {
  Spotlight,
  CircleWire,
  MyRuns,
  alias,
  clock,
  memory,
} from "./lobby-scenes";
import { SampleLab } from "./sample-lab";
import { CircleWork } from "./circle-work";
import { ExploreNetwork, type Availability } from "./explore-network";
import type { Job } from "./job-console";
import type { ProviderOverview } from "./workspace-summary";
import { useCirclePool, type PoolEntry } from "./use-circle-pool";
import s from "./console.module.css";
import c from "./gpu-lobby.module.css";

const states = {
  AVAILABLE: "Available",
  BUSY: "Computing",
  RESERVED: "Reserved",
};

function name(entry: PoolEntry) {
  return entry.model.replace(/\(R\)|\(TM\)/gi, "");
}

export function GpuLobby({
  jobs,
  machines,
  showJob,
}: {
  jobs?: Job[] | null;
  machines?: ProviderOverview | null;
  showJob: (id: string) => void;
}) {
  const [watch, setWatch] = useState("");
  const [paused, setPaused] = useState<boolean>();
  const [reduce, setReduce] = useState(false);
  useEffect(() => {
    const preference = window.matchMedia("(prefers-reduced-motion: reduce)");
    const update = () => setReduce(preference.matches);
    update();
    preference.addEventListener("change", update);
    return () => preference.removeEventListener("change", update);
  }, []);
  const monitor = useRef<HTMLDivElement>(null);
  const ticket = useRef<HTMLDivElement>(null);
  function observe(id: string) {
    setWatch(id);
    setPaused(true);
    if (monitor.current) {
      const box = monitor.current.getBoundingClientRect();
      if (box.top < 0 || box.bottom > window.innerHeight)
        monitor.current.scrollIntoView({ block: "center" });
    }
  }
  const {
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
  } = useCirclePool();
  const [exploring, setExploring] = useState(false);
  const [work, setWork] = useState(false);
  const [tab, setTab] = useState<Availability>("All GPUs");
  const [query, setQuery] = useState("");
  const [ram, setRam] = useState("all");
  const [minutes, setMinutes] = useState(0);
  const [order, setOrder] = useState("oldest");
  const [model, setModel] = useState("");
  const active = pool?.membership === "ACTIVE";
  const pending = pool?.membership === "PENDING";
  const ready = active && pool.enabled;
  const locked = sending || Boolean(retry);
  const filtered =
    ram !== "all" || Boolean(query.trim()) || minutes > 0 || !!model;
  const matches = offers.filter(
    (o) =>
      (!model || model === o.model) &&
      (!minutes || o.remainingMs - age >= minutes * 60000) &&
      (ram === "all" ||
        (ram === "shared"
          ? !o.vram
          : ram === "dedicated"
            ? o.vram > 0
            : o.vram >= Number(ram) * 2 ** 30)) &&
      (name(o) + " " + alias(o))
        .toLowerCase()
        .includes(query.trim().toLowerCase()),
  );
  const available = matches.filter((o) => o.state === "AVAILABLE");
  const inUse = matches.filter((o) => o.state !== "AVAILABLE");
  const tabs: [Availability, number][] = [
    ["All GPUs", matches.length],
    ["Available", available.length],
    ["In use", inUse.length],
  ];
  // Display order must not change the oldest eligible auto-match or a pin.
  const visible = [
    ...(tab === "Available" ? available : tab === "In use" ? inUse : matches),
  ];
  if (order === "memory") visible.sort((a, b) => b.vram - a.vram);
  if (order === "time") visible.sort((a, b) => b.remainingMs - a.remainingMs);
  if (order === "closing")
    visible.sort((a, b) => a.remainingMs - b.remainingMs);
  const selected = available.find((o) => o.id === pin);
  const lost = pin && !selected && !retry;
  // A filtered match must never fall through to an unrelated card on the server.
  const target = pin || (filtered ? available[0]?.id : null);
  const canRun =
    ready &&
    !changing &&
    !stale &&
    !sending &&
    (retry || (!lost && available.length > 0 && tab !== "In use"));
  const updated =
    pool &&
    new Date(pool.requested).toLocaleTimeString([], {
      hour: "2-digit",
      minute: "2-digit",
      second: "2-digit",
    });
  function selectionHint() {
    if (stale) return "Reconnect before starting a job.";
    if (!ready) return "The operator has paused matching.";
    if (retry) return "Retrying keeps the same request and GPU choice.";
    if (lost)
      return "Your selection is no longer eligible. Pick again or use auto.";
    if (tab === "In use") return "Switch to Available to pick a GPU.";
    if (!available.length)
      return inUse.length
        ? "All matches are busy or reserved. Watch a GPU or adjust filters."
        : "A fresh matching offer is required to start.";
    if (selected) return "Only this offer will be used.";
    return filtered
      ? "Uses the oldest available match in this list."
      : "Prefers time to finish and checks recent runs before choosing.";
  }
  function clearFilters() {
    setQuery("");
    setRam("all");
    setMinutes(0);
    setModel("");
    setOrder("oldest");
  }

  return (
    <section aria-labelledby="workspace-title" className={c.lobby}>
      <div className={c.head}>
        <div>
          <h1 id="workspace-title">
            GPU lobby<span>.</span>
          </h1>
          {ready && !stale && (
            <div className={c.counts}>
              <span>
                <b>{offers.filter((o) => o.state === "AVAILABLE").length}</b>{" "}
                available
              </span>
              <span>
                <b>{offers.filter((o) => o.state === "BUSY").length}</b>{" "}
                computing
              </span>
              <span>
                <b>{offers.filter((o) => o.state === "RESERVED").length}</b>{" "}
                reserved
              </span>
            </div>
          )}
        </div>
        <div className={c.sync}>
          {ready && !exploring && (
            <button
              className={c.explore}
              aria-pressed={work}
              disabled={locked || (stale && !work)}
              onClick={() => setWork(!work)}
            >
              {work ? "Back to offers" : "Multi-GPU batches"}
            </button>
          )}
          {ready && !work && (
            <button
              className={c.explore}
              aria-pressed={exploring}
              disabled={locked || (stale && !exploring)}
              onClick={() => setExploring(!exploring)}
            >
              <Icon name="network" size={15} />
              {exploring ? "Back to offers" : "Explore network"}
            </button>
          )}
          <span data-live={ready && !stale}>
            <i />
            {stale
              ? "Disconnected"
              : !pool
                ? "Connecting"
                : ready
                  ? "Live"
                  : pending
                    ? "In review"
                    : active
                      ? "Paused"
                      : "Members only"}
          </span>
          {updated && <small>Updated {updated}</small>}
          <button
            className={c.refresh}
            disabled={reading || sending}
            onClick={() => void refresh()}
            aria-label="Refresh GPU pool"
            title="Refresh GPU pool"
          >
            <Icon name="refresh" size={16} />
          </button>
        </div>
      </div>
      {stale && (
        <div className={c.warning} role="status">
          {error === "expired" ? (
            <>
              Session ended. <a href="/auth/login">Sign in again</a>
            </>
          ) : pool ? (
            "Showing the last snapshot. Matching is paused while we reconnect."
          ) : (
            "The pool is temporarily unavailable. Reconnecting automatically."
          )}
        </div>
      )}

      {ready && work ? (
        <CircleWork stale={stale} showJob={showJob} />
      ) : ready && exploring ? (
        stale ? (
          <div className={c.empty}>
            Network totals will return after reconnecting.
          </div>
        ) : (
          <ExploreNetwork
            offers={offers}
            hours={pool.hourlyCompletions}
            truncated={pool.truncated}
            onInspect={(gpu, view) => {
              clearFilters();
              setModel(gpu);
              setTab(view);
              setExploring(false);
              document
                .getElementById("workspace-title")
                ?.scrollIntoView({ block: "center" });
            }}
          />
        )
      ) : (
        <div className={c.layout}>
          <div className={c.left}>
            {ready && (
              <div ref={monitor}>
                <Spotlight
                  leader={pool.mostUsedModel}
                  paused={paused ?? reduce}
                  onPause={setPaused}
                  offers={offers}
                  watch={watch}
                  age={age}
                  stale={stale}
                  onWatch={setWatch}
                  onSelect={
                    locked
                      ? undefined
                      : (id) => {
                          clearFilters();
                          setTab("All GPUs");
                          setPin(id);
                          ticket.current?.scrollIntoView({ block: "nearest" });
                        }
                  }
                />
              </div>
            )}
            <MyRuns jobs={jobs} showJob={showJob} />
          </div>
          <div className={c.center}>
            <div className={c.board}>
              {ready && (
                <>
                  <div className={c.tabs} role="group" aria-label="GPU status">
                    {tabs.map(([t, count]) => (
                      <button
                        key={t}
                        aria-pressed={t === tab}
                        disabled={locked}
                        onClick={() => {
                          setTab(t);
                        }}
                      >
                        {t}
                        <span>{count}</span>
                      </button>
                    ))}
                  </div>
                  <div className={c.tools}>
                    <label>
                      <Icon name="search" size={17} />
                      <input
                        type="search"
                        placeholder="Find a GPU or offer"
                        aria-label="Find a GPU or offer"
                        disabled={locked}
                        value={query}
                        maxLength={100}
                        onChange={(e) => {
                          setQuery(e.target.value);
                        }}
                      />
                    </label>
                    <select
                      value={ram}
                      disabled={locked}
                      aria-label="GPU memory"
                      onChange={(e) => {
                        setRam(e.target.value);
                      }}
                    >
                      <option value="all">All memory</option>
                      <option value="shared">Shared</option>
                      <option value="dedicated">Dedicated</option>
                      <option value="4">4+ GiB</option>
                      <option value="8">8+ GiB</option>
                      <option value="12">12+ GiB</option>
                    </select>
                  </div>
                  <div className={c.refine}>
                    <select
                      aria-label="Minimum sharing time left"
                      value={minutes}
                      disabled={locked}
                      onChange={(e) => setMinutes(Number(e.target.value))}
                    >
                      <option value={0}>Any time left</option>
                      {[2, 5, 10].map((n) => (
                        <option key={n} value={n}>
                          {n}+ min left
                        </option>
                      ))}
                    </select>
                    <select
                      aria-label="Sort GPU offers"
                      value={order}
                      disabled={locked}
                      onChange={(e) => setOrder(e.target.value)}
                    >
                      <option value="oldest">Pool order</option>
                      <option value="memory">Most VRAM</option>
                      <option value="time">Most time left</option>
                      <option value="closing">Closing first</option>
                    </select>
                    {(filtered || order !== "oldest") && (
                      <button disabled={locked} onClick={clearFilters}>
                        Reset
                      </button>
                    )}
                  </div>
                  {model && (
                    <button
                      className={c.model}
                      disabled={locked}
                      onClick={() => setModel("")}
                    >
                      {model} ×
                    </button>
                  )}
                </>
              )}

              {!pool ? (
                <div className={c.empty}>
                  <Icon name="network" size={32} />
                  <h2>
                    {stale ? "Pool unavailable" : "Checking Circle access…"}
                  </h2>
                </div>
              ) : !active ? (
                <div className={c.empty}>
                  <Icon name="network" size={36} />
                  <h2>
                    {pending ? "Request in review" : "Join Preview Circle"}
                  </h2>
                  <p>
                    {pending
                      ? "The pool will appear here once an operator approves your account."
                      : "Request access to run a sample on another member’s GPU. Your own PC stays private until you choose to share it."}
                  </p>
                  {!pending && (
                    <button
                      className={s.primary}
                      disabled={sending || stale}
                      onClick={() => void submit("JOIN")}
                    >
                      {sending ? "Requesting…" : "Request Circle access"}{" "}
                      <Icon name="arrow" size={16} />
                    </button>
                  )}
                  <a className={s.textButton} href="#machines">
                    Manage membership
                  </a>
                  {notice && <p role="status">{notice}</p>}
                </div>
              ) : !pool.enabled ? (
                <div className={c.empty}>
                  <Icon name="clock" size={30} />
                  <h2>Matching paused</h2>
                  <p>Circle jobs are currently disabled by the operator.</p>
                </div>
              ) : !visible.length ? (
                <div className={c.empty}>
                  <Icon name="gpu" size={34} />
                  <h2>
                    {!offers.length
                      ? stale
                        ? "Waiting for an update"
                        : "No open offers yet"
                      : !matches.length
                        ? "No matching GPUs"
                        : tab === "Available"
                          ? "All matching GPUs are in use"
                          : "No GPUs in use"}
                  </h2>
                  <p>
                    {!offers.length
                      ? "Other members’ GPUs appear here when they allow a Circle sample. This list refreshes automatically."
                      : "Change your filters to see other offers."}
                  </p>
                  {(filtered || tab !== "All GPUs") && (
                    <button
                      className={s.secondary}
                      disabled={locked}
                      onClick={() => {
                        setTab("All GPUs");
                        clearFilters();
                      }}
                    >
                      Clear filters
                    </button>
                  )}
                </div>
              ) : (
                <div
                  className={c.tiles}
                  role="group"
                  aria-label="Circle GPU offers"
                >
                  {available.length > 0 && tab !== "In use" && !stale && (
                    <button
                      className={c.tile + " " + c.auto}
                      disabled={locked}
                      aria-pressed={!pin}
                      onClick={() => setPin("")}
                    >
                      <span className={c.tag}>
                        <Icon name="network" size={14} /> {available.length}{" "}
                        eligible
                      </span>
                      <strong>
                        {filtered ? "Match filters" : "Auto-match"}
                      </strong>
                      <span className={c.meta}>
                        {filtered
                          ? "Oldest match first"
                          : "Based on time and recent runs"}{" "}
                        <Icon name="arrow" size={14} />
                      </span>
                    </button>
                  )}
                  {visible.map((o) => {
                    const free = o.state === "AVAILABLE";
                    const picked = free ? pin === o.id : watch === o.id;
                    return (
                      <button
                        key={o.id}
                        className={c.tile}
                        aria-pressed={picked}
                        data-state={stale ? "STALE" : o.state}
                        data-watch={!free}
                        disabled={stale || (free && locked)}
                        title={free ? "Select this GPU" : "Watch in spotlight"}
                        onClick={() => {
                          if (free) setPin(picked ? "" : o.id);
                          else observe(o.id);
                        }}
                      >
                        <span className={c.tag}>
                          <i />
                          {stale ? "Unconfirmed" : states[o.state]}{" "}
                          <code>{alias(o)}</code>
                        </span>
                        <strong>{name(o)}</strong>
                        <span className={c.meta}>
                          {memory(o)}{" "}
                          <span>
                            {stale ? (
                              "—"
                            ) : free ? (
                              <>
                                <Icon name="clock" size={12} />
                                {clock(o.remainingMs - age)}
                              </>
                            ) : (
                              <>
                                <Icon name="machines" size={13} />
                                Watch
                              </>
                            )}
                          </span>
                        </span>
                        {free && !stale && (
                          <span
                            className={c.lifetime}
                            style={{
                              width:
                                Math.min(
                                  100,
                                  Math.max(0, (o.remainingMs - age) / 9000),
                                ) + "%",
                            }}
                          />
                        )}
                      </button>
                    );
                  })}
                </div>
              )}
              {ready && (
                <div ref={ticket} className={c.ticket}>
                  <div className={c.match}>
                    <div>
                      <span>Linear regression · 20 rounds</span>
                      <strong>
                        {selected
                          ? name(selected) + " · " + alias(selected)
                          : lost
                            ? offers.some((o) => o.id === pin)
                              ? "Selection outside match"
                              : "Offer closed"
                            : retry?.pin
                              ? "Offer " + retry.pin.slice(0, 6).toUpperCase()
                              : filtered
                                ? "Match filters"
                                : "Auto-match"}
                      </strong>
                    </div>
                    <button
                      className={s.primary}
                      disabled={!canRun}
                      onClick={() =>
                        void submit("RUN", target ?? null, minutes)
                      }
                    >
                      {sending
                        ? "Reserving…"
                        : retry
                          ? "Retry same request"
                          : "Run Circle sample"}{" "}
                      <Icon name="arrow" size={16} />
                    </button>
                  </div>
                  <div className={c.hint}>
                    <small>{selectionHint()}</small>
                    {pin && !locked && (
                      <button onClick={() => setPin("")}>Use auto</button>
                    )}
                  </div>
                  {notice && (
                    <div role="status" className={c.receipt}>
                      {notice}{" "}
                      {job ? (
                        <a href="#jobs" onClick={() => showJob(job)}>
                          View Job activity →
                        </a>
                      ) : retry ? (
                        <a href="#jobs">View Job activity →</a>
                      ) : null}
                    </div>
                  )}
                  {pool.truncated && (
                    <small>
                      Filters and counts cover the first 100 offers.
                    </small>
                  )}
                </div>
              )}
            </div>
            {ready && (
              <CircleWire
                hours={pool.hourlyCompletions}
                activity={pool.activity}
                offers={offers}
                watch={watch}
                onWatch={observe}
                age={age}
                stale={stale}
              />
            )}
          </div>
          <div className={c.right}>
            <SampleLab />
            {active && typeof pool.sharingActivity === "boolean" && (
              <details className={c.settings}>
                <summary>
                  Activity sharing <b>{pool.sharingActivity ? "On" : "Off"}</b>
                </summary>
                <p>
                  Include future successful samples in the Circle’s delayed
                  completion counts and seven-day GPU model ranking. Both
                  members must opt in. Turning this off removes your runs from
                  future updates.
                </p>
                <button
                  disabled={reading || changing || sending || stale}
                  onClick={() => void changeSharing()}
                >
                  {changing
                    ? "Saving…"
                    : pool.sharingActivity
                      ? "Stop sharing activity"
                      : "Share future completions"}
                </button>
                {preferenceError && (
                  <p role="status">
                    Could not confirm the change. Refresh to check the setting.
                  </p>
                )}
              </details>
            )}
            <section className={c.supply}>
              <h2>
                <Icon name="gpu" size={17} /> My machines
              </h2>
              <p>
                {machines
                  ? machines.online +
                    " online · " +
                    machines.available +
                    " available"
                  : machines === null
                    ? "Machine status unavailable"
                    : "Checking your machines…"}
              </p>
              <a href="#machines">
                {machines?.online ? "Manage machines" : "Link a machine"}{" "}
                <Icon name="arrow" size={16} />
              </a>
              <details>
                <summary>How do I offer a GPU?</summary>
                <p>
                  Join Preview Circle and get device approval. In the Windows
                  agent, open Compatibility and choose{" "}
                  <strong>Allow one Circle sample</strong>. Sharing ends after
                  one match or 15 minutes.
                </p>
              </details>
            </section>
          </div>
        </div>
      )}
    </section>
  );
}
