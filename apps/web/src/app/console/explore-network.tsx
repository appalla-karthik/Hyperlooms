import { useState } from "react";
import { shortName, type PoolEntry } from "./use-circle-pool";
import { Icon } from "./ui";
import c from "./explore-network.module.css";

export type Availability = "All GPUs" | "Available" | "In use";

function windowLabel(index: number) {
  return index === 23 ? "Last hour" : `${23 - index}–${24 - index}h ago`;
}

export function CompletionChart({ hours }: { hours?: number[] | null }) {
  const [selected, setSelected] = useState<number>();
  if (
    !Array.isArray(hours) ||
    hours.length !== 24 ||
    !hours.every((n) => Number.isSafeInteger(n) && n >= 0)
  )
    return <p>Hourly history unavailable.</p>;
  const total = hours.reduce((a, b) => a + b, 0);
  const max = Math.max(...hours);
  if (!total) return <p>No shared completions in the last 24 hours.</p>;
  const index = selected ?? hours.lastIndexOf(max);
  return (
    <section className={c.chart} aria-label="Hourly shared completions">
      <div className={c.legend}>
        <span>
          <strong>{total.toLocaleString()}</strong> shared in 24h
        </span>
        <span>
          {selected === undefined ? "Peak · " : ""}
          {windowLabel(index)} <b>{hours[index]}</b>
        </span>
      </div>
      <div className={c.plot} onPointerLeave={() => setSelected(undefined)}>
        {hours.map((n, i) => (
          <button
            key={i}
            type="button"
            aria-label={windowLabel(i) + ", " + n + " completed"}
            data-active={index === i}
            onPointerEnter={() => setSelected(i)}
            onFocus={() => setSelected(i)}
            onBlur={() => setSelected(undefined)}
            onClick={() => setSelected(i)}
          >
            <span style={{ height: (100 * n) / max + "%" }} data-empty={!n} />
          </button>
        ))}
      </div>
      <div className={c.axis}>
        <span>24h ago</span>
        <span>12h ago</span>
        <span>Now</span>
      </div>
    </section>
  );
}

const segments = [
  { state: "AVAILABLE", name: "Available", color: "var(--green)" },
  { state: "BUSY", name: "Computing", color: "var(--orange)" },
  { state: "RESERVED", name: "Reserved", color: "var(--violet)" },
] as const;

function counts(offers: PoolEntry[]) {
  return segments.map((s) => ({
    ...s,
    count: offers.filter((o) => o.state === s.state).length,
  }));
}

export function ExploreNetwork({
  offers,
  hours,
  truncated,
  onInspect,
}: {
  offers: PoolEntry[];
  hours?: number[] | null;
  truncated: boolean;
  onInspect: (model: string, tab: Availability) => void;
}) {
  const totals = counts(offers);
  const models = new Map<string, PoolEntry[]>();
  for (const offer of offers) {
    const group = models.get(offer.model);
    if (group) group.push(offer);
    else models.set(offer.model, [offer]);
  }
  const groups = [...models.values()].sort(
    (a, b) => b.length - a.length || a[0]!.model.localeCompare(b[0]!.model),
  );
  const largest = groups[0]?.length ?? 1;
  const available = totals[0]!.count;
  const open = (100 * available) / (offers.length || 1);
  const busy = (100 * totals[1]!.count) / (offers.length || 1);
  return (
    <section className={c.explore} aria-label="Explore network">
      <section className={c.capacity}>
        <h2>
          <Icon name="network" size={17} />
          Preview Circle
        </h2>
        <div
          className={c.ring}
          style={{
            background: offers.length
              ? `conic-gradient(var(--green) ${open}%,var(--orange) ${open}% ${open + busy}%,var(--violet) ${open + busy}%)`
              : undefined,
          }}
        >
          <div>
            <strong>{available}</strong>of {offers.length} available
          </div>
        </div>
        {totals.map((t) => (
          <div className={c.metric} key={t.name}>
            <i style={{ background: t.color }} />
            {t.name}
            <b>{t.count}</b>
          </div>
        ))}
        <p>
          {truncated
            ? "First 100 visible offers only."
            : "Current offers from other Circle members."}
        </p>
      </section>
      <section className={c.inventory}>
        <h2>
          GPU models <small>{models.size} visible</small>
        </h2>
        {groups.length ? (
          <>
            <p>
              Choose a model to see its offers. Bar length shows offer count.
            </p>
            <div className={c.list}>
              {groups.map((group) => {
                const gpu = group[0]!;
                const split = counts(group);
                const free = split[0]!.count;
                return (
                  <button
                    key={gpu.model}
                    onClick={() => onInspect(gpu.model, "All GPUs")}
                  >
                    <span>{shortName(gpu)}</span>
                    <small>
                      {free} / {group.length} available
                    </small>
                    <div className={c.bar} aria-hidden="true">
                      {split.map((t) => (
                        <i
                          key={t.name}
                          style={{
                            width: (100 * t.count) / largest + "%",
                            background: t.color,
                          }}
                        />
                      ))}
                    </div>
                    <span className={c.breakdown}>
                      {split[1]!.count} computing · {split[2]!.count} reserved
                    </span>
                    <Icon name="arrow" size={14} />
                  </button>
                );
              })}
            </div>
            <button
              className={c.link}
              onClick={() => onInspect("", available ? "Available" : "In use")}
            >
              {available ? "Browse available GPUs" : "Watch GPUs in use"} →
            </button>
          </>
        ) : (
          <div className={c.idle}>
            <Icon name="gpu" size={40} />
            <strong>No active offers</strong>
            <p>
              Open Compatibility in your Windows agent and allow one Circle
              sample to offer a GPU.
            </p>
            <a href="#machines">My machines →</a>
          </div>
        )}
      </section>
      <section className={c.history}>
        <h2>
          Completed samples <small>24 hours · delayed 1 min</small>
        </h2>
        <CompletionChart hours={hours} />
        <p>
          Includes successful Circle samples shared by both members. Private
          jobs stay out of these totals.
        </p>
      </section>
    </section>
  );
}
