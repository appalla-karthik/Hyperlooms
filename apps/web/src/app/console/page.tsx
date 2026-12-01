import Link from "next/link";
import { sessionToken, settings } from "@/lib/console-auth";
import { WorkspaceClient } from "./workspace-client";
import styles from "./console.module.css";

export const dynamic = "force-dynamic";

export default async function ConsolePage() {
  let configured = true;
  try {
    settings();
  } catch {
    configured = false;
  }
  const signedIn = configured && !!(await sessionToken());
  return (
    <main className={styles.shell}>
      <header className={styles.header}>
        <Link href="/" className={styles.brand}>
          Hyperlooms<span>.</span>
        </Link>
        <div className={styles.headerRight}>
          <span className={styles.technical}>COMPUTE WORKSPACE</span>
          {signedIn ? (
            <form action="/auth/logout" method="post">
              <button className={styles.quiet}>Sign out</button>
            </form>
          ) : (
            <Link href="/" className={styles.quiet}>
              Back to site
            </Link>
          )}
        </div>
      </header>
      <div className={signedIn ? styles.signedInContent : styles.content}>
        {!configured ? (
          <div className={styles.notice} role="status">
            <h1>Workspace unavailable</h1>
            Console configuration is incomplete. Set the server-only OIDC, API,
            origin and session-key variables before using it.
          </div>
        ) : !signedIn ? (
          <div className={styles.loginCard}>
            <span className={styles.technical}>IDENTITY REQUIRED</span>
            <h1>Sign in to your workspace.</h1>
            <p>
              Sign in through the configured identity provider to submit and
              inspect only your jobs. Public signup is not open.
            </p>
            <a className={styles.primary} href="/auth/login">
              Sign in to console
            </a>
          </div>
        ) : (
          <WorkspaceClient />
        )}
      </div>
    </main>
  );
}
