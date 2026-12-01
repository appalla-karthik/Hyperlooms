"use client";

import { useState } from "react";
import { JobConsole } from "./job-console";
import { ProviderConsole } from "./provider-console";
import type { JobOverview, ProviderOverview } from "./workspace-summary";
import styles from "./console.module.css";

type Observed<T> = T | null | undefined;

function value(count: number | undefined, unavailable: boolean) {
  return unavailable ? "—" : count === undefined ? "…" : String(count);
}

export function WorkspaceClient() {
  const [jobs, setJobs] = useState<Observed<JobOverview>>(undefined);
  const [providers, setProviders] =
    useState<Observed<ProviderOverview>>(undefined);
  const unavailable = jobs === null || providers === null;

  return (
    <div className={styles.workspace}>
      <nav className={styles.sidebar} aria-label="Workspace sections">
        <span className={styles.sidebarLabel}>WORKSPACE</span>
        <a href="#overview">Overview</a>
        <a href="#new-job">New workload</a>
        <a href="#job-list">Job activity</a>
        <a href="#my-providers">Machines</a>
        <p>Private preview · This account only</p>
      </nav>
      <div className={styles.workspaceMain}>
        <section
          id="overview"
          className={styles.overview}
          aria-labelledby="workspace-title"
        >
          <div className={styles.overviewHead}>
            <div>
              <span className={styles.technical}>LOCAL OPERATOR WORKSPACE</span>
              <h1 id="workspace-title">Workspace</h1>
              <p>
                Submit approved AI work, follow its state, and see your
                connected provider machines.
              </p>
            </div>
            <span className={styles.previewBadge}>Private preview</span>
          </div>
          {unavailable && (
            <p className={styles.overviewWarning} role="status">
              Some workspace data is unavailable. Check the service connection
              below; missing counts are not zero.
            </p>
          )}
          <div
            className={styles.metricGrid}
            role="group"
            aria-label="Current workspace counts"
          >
            <div>
              <span>Submitted jobs</span>
              <strong>{value(jobs?.submitted, jobs === null)}</strong>
              <small>Your jobs in this workspace</small>
            </div>
            <div>
              <span>Approved recipes</span>
              <strong>{value(jobs?.recipes, jobs === null)}</strong>
              <small>Eligible for submission</small>
            </div>
            <div>
              <span>Online machines</span>
              <strong>{value(providers?.online, providers === null)}</strong>
              <small>Authenticated recent heartbeat</small>
            </div>
            <div>
              <span>Available machines</span>
              <strong>{value(providers?.available, providers === null)}</strong>
              <small>Separately approved for jobs</small>
            </div>
          </div>
        </section>
        <JobConsole onOverview={setJobs} />
        <ProviderConsole onOverview={setProviders} />
      </div>
    </div>
  );
}
