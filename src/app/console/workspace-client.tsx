"use client";

import { useCallback, useEffect, useState } from "react";
import { ComputeWait } from "../service-wake/compute-wait";
import { JobConsole } from "./job-console";
import { ProviderConsole } from "./provider-console";
import { PreviewCircle } from "./preview-circle";
import { GpuReviews } from "./gpu-reviews";
import { Brand, Icon, Loom, Modal, type IconName } from "./ui";
import type { JobOverview, ProviderOverview } from "./workspace-summary";
import styles from "./console.module.css";

type Observed<T> = T | null | undefined;
const sections = {
  overview: { name: "Overview", icon: "home" },
  network: { name: "GPU lobby", icon: "network" },
  jobs: { name: "Job activity", icon: "jobs" },
  machines: { name: "Machines", icon: "machines" },
  recipes: { name: "Recipes", icon: "recipes" },
} as const;
export type View = keyof typeof sections;
export type PairingMode = "lan" | "manual" | "unknown";
export type JobTarget = { nodeId: string; name: string; recipeId: string };
type Tool = "pair" | "submit" | "help" | null;
const views = Object.keys(sections) as View[];

export function WorkspaceClient({ pairingMode }: { pairingMode: PairingMode }) {
  const [jobs, setJobs] = useState<Observed<JobOverview>>(undefined);
  const [providers, setProviders] =
    useState<Observed<ProviderOverview>>(undefined);
  const [view, setView] = useState<View>("overview");
  const [tool, setTool] = useState<Tool>(null);
  const [target, setTarget] = useState<JobTarget | null>(null);
  const [collapsed, setCollapsed] = useState(false);
  const [mobileNav, setMobileNav] = useState(false);
  const [jobsExpired, setJobsExpired] = useState(false);
  const [providersExpired, setProvidersExpired] = useState(false);
  const onJobs = useCallback((value: JobOverview | null, expired = false) => {
    setJobs(value);
    setJobsExpired(expired);
  }, []);
  const onProviders = useCallback(
    (value: ProviderOverview | null, expired = false) => {
      setProviders(value);
      setProvidersExpired(expired);
    },
    [],
  );
  const expired = jobsExpired || providersExpired;
  const unavailable = jobs === null || providers === null;
  const ready = jobs && providers;
  const overview = view === "overview";

  useEffect(() => {
    function navigate() {
      const hash = window.location.hash.slice(1);
      const next =
        hash === "job-list"
          ? "jobs"
          : hash === "my-providers"
            ? "machines"
            : hash;
      setView(views.find((v) => v === next) ?? "overview");
      setTool(hash === "new-job" ? "submit" : null);
      setTarget(null);
      setMobileNav(false);
      window.scrollTo({ top: 0, behavior: "instant" });
    }
    navigate();
    window.addEventListener("hashchange", navigate);
    return () => window.removeEventListener("hashchange", navigate);
  }, []);

  function open(next: Tool, machine: JobTarget | null = null) {
    setTarget(machine);
    setMobileNav(false);
    setTool(next);
  }

  const counts: [View, IconName, string, number | string | undefined][] = [
    ["jobs", "box", "Submitted jobs", jobs === null ? "—" : jobs?.submitted],
    [
      "recipes",
      "recipes",
      "Approved recipes",
      jobs === null ? "—" : jobs?.recipes,
    ],
    [
      "machines",
      "machines",
      "Online machines",
      providers === null ? "—" : providers?.online,
    ],
    [
      "machines",
      "gpu",
      "Available machines",
      providers === null ? "—" : providers?.available,
    ],
  ];

  const navigation = (
    <>
      <div className={styles.brandRow}>
        <Brand />
      </div>
      <nav aria-label="Workspace sections" className={styles.nav}>
        <span className={styles.eyebrow}>Workspace</span>
        {views.map((key) => (
          <a
            key={key}
            href={"#" + key}
            title={sections[key].name}
            aria-label={sections[key].name}
            aria-current={view === key ? "page" : undefined}
            onClick={() => setMobileNav(false)}
          >
            <Icon name={sections[key].icon} size={19} />
            <span>{sections[key].name}</span>
          </a>
        ))}
        <span className={styles.eyebrow}>Quick actions</span>
        <button
          onClick={() => open("submit")}
          aria-label="New workload"
          title="New workload"
        >
          <Icon name="add" size={19} />
          <span>New workload</span>
        </button>
        <button
          onClick={() => open("pair")}
          aria-label="Link a machine"
          title="Link a machine"
        >
          <Icon name="link" size={19} />
          <span>Link a machine</span>
        </button>
      </nav>
      <div className={styles.sideFoot}>
        <button
          className={styles.textButton}
          onClick={() => open("help")}
          aria-label="Quick guide"
          title="Quick guide"
        >
          <Icon name="guide" />
          <span>Quick guide</span>
        </button>
        <div className={styles.account}>
          <div className={styles.avatar}>
            <Icon name="terminal" />
          </div>
          <div>
            <strong>My account</strong>
            <small>Private preview</small>
          </div>
          <form action="/auth/logout" method="post">
            <button
              aria-label="Sign out"
              title="Sign out"
              className={styles.iconButton}
            >
              <Icon name="exit" />
            </button>
          </form>
        </div>
      </div>
    </>
  );

  return (
    <main className={styles.shell}>
      <div className={styles.workspace} data-collapsed={collapsed}>
        <aside className={styles.sidebar}>{navigation}</aside>
        {mobileNav && (
          <Modal title="Navigation" onClose={() => setMobileNav(false)}>
            <div className={styles.mobileNav}>{navigation}</div>
          </Modal>
        )}
        <div className={styles.main}>
          <header className={styles.topbar}>
            <button
              className={styles.desktopToggle}
              aria-label={collapsed ? "Expand sidebar" : "Collapse sidebar"}
              aria-expanded={!collapsed}
              onClick={() => setCollapsed(!collapsed)}
            >
              <Icon name="panel" />
            </button>
            <button
              className={styles.mobileToggle}
              aria-label="Open navigation"
              onClick={() => setMobileNav(true)}
            >
              <Icon name="menu" size={21} />
            </button>
            <div className={styles.crumb}>
              <span>Console</span>
              <Icon name="right" size={14} />
              {sections[view].name}
            </div>
            <div
              className={styles.health}
              data-state={unavailable ? "error" : ready ? "ready" : "loading"}
            >
              {view === "network" ? <Icon name="network" size={15} /> : <i />}
              {expired
                ? "Session expired"
                : view === "network"
                  ? "Preview Circle"
                  : unavailable
                    ? "Reconnecting"
                    : ready
                      ? "API connected"
                      : "Connecting"}
            </div>
            <button
              className={styles.iconButton}
              aria-label="Workspace help"
              title="Workspace help"
              onClick={() => open("help")}
            >
              <Icon name="help" size={19} />
            </button>
          </header>
          <div className={styles.content}>
            {view !== "network" && (
              <section
                className={overview ? styles.hero : styles.pageTitle}
                aria-labelledby="workspace-title"
              >
                {overview && <Loom />}
                <div>
                  <h1 id="workspace-title">
                    {overview ? "Workspace" : sections[view].name}
                    {overview && <span aria-hidden="true">.</span>}
                  </h1>
                  {overview && (
                    <p>
                      {providers?.online === 0
                        ? "Link your first PC to see it here in real time."
                        : providers?.online && !providers.available
                          ? "Your PC is online. GPU sharing needs separate approval."
                          : "Run AI workloads and manage your GPU machines."}
                    </p>
                  )}
                  <div className={styles.actions}>
                    {view !== "machines" && (
                      <button
                        className={
                          overview && providers?.online === 0
                            ? styles.secondary
                            : styles.primary
                        }
                        onClick={() => open("submit")}
                      >
                        <Icon name="add" />
                        New workload
                      </button>
                    )}
                    {(overview || view === "machines") && (
                      <button
                        className={
                          overview && providers?.online !== 0
                            ? styles.secondary
                            : styles.primary
                        }
                        onClick={() => open("pair")}
                      >
                        <Icon name="link" size={16} />
                        Link a machine
                      </button>
                    )}
                  </div>
                </div>
              </section>
            )}
            {expired ? (
              <p className={styles.warning} role="status">
                Your session has ended. <a href="/auth/login">Sign in again</a>{" "}
                to continue.
              </p>
            ) : !ready && view !== "network" ? (
              <ComputeWait />
            ) : null}
            {overview && (
              <div
                className={styles.metrics}
                role="group"
                aria-label="Current workspace counts"
              >
                {counts.map(([section, icon, label, count]) => (
                  <a
                    href={"#" + section}
                    key={label}
                    data-live={label === "Online machines" && Boolean(count)}
                  >
                    <span>
                      <Icon name={icon} size={17} />
                      {label}
                    </span>
                    <strong>{count ?? "…"}</strong>
                  </a>
                ))}
              </div>
            )}
            <div className={overview ? styles.grid : styles.single}>
              {view === "machines" && <PreviewCircle />}
              {view === "machines" && <GpuReviews />}
              <JobConsole
                view={view}
                target={target}
                noCapacity={providers?.available === 0}
                composing={tool === "submit"}
                onCompose={() => open("submit")}
                onClose={() => open(null)}
                onOverview={onJobs}
                lobby={expired ? undefined : { machines: providers }}
              />
              <ProviderConsole
                view={view}
                onSend={(machine) => open("submit", machine)}
                pairing={tool === "pair"}
                mode={pairingMode}
                onPair={() => open("pair")}
                onClose={() => open(null)}
                onOverview={onProviders}
              />
            </div>
          </div>
        </div>
      </div>
      {tool === "help" && (
        <Modal title="Workspace guide" onClose={() => open(null)}>
          <div className={styles.guide}>
            <h3>Find a shared GPU</h3>
            <p>
              Open GPU lobby to join Preview Circle. Choose an available GPU or
              use automatic matching to run one fixed sample. Manage membership
              in Machines.
            </p>
            <h3>Connect a provider</h3>
            <p>
              Choose Link a machine. Paste the full HL2- (hosted) or HL1- (LAN)
              code into Pairing in the Windows app. A manual invitation needs an
              operator to issue a certificate.
            </p>
            <h3>Check GPU availability</h3>
            <p>
              API connected means this dashboard can reach the service. Online
              machines have authenticated within 90 seconds. Available machines
              also have a verified GPU and are accepting work.
            </p>
            <h3>Run a workload</h3>
            <p>
              Select an approved recipe, review its JSON input and queue it. A
              job waits until scheduling is enabled and a compatible provider is
              available. Open a job to cancel it or download its verified
              result.
            </p>
          </div>
        </Modal>
      )}
    </main>
  );
}
