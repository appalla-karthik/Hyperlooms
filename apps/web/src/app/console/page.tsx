import Link from "next/link";
import { sessionToken, settings } from "@/lib/console-auth";
import { WorkspaceClient } from "./workspace-client";
import { Brand, Icon, Loom } from "./ui";
import styles from "./console.module.css";

export const dynamic = "force-dynamic";
export const metadata = { title: "Workspace - Hyperlooms" };

export default async function ConsolePage() {
  let configured = true;
  try {
    settings();
  } catch {
    configured = false;
  }
  if (configured && (await sessionToken())) {
    const pairing = process.env.HYPERLOOMS_LAN_PAIRING_ENABLED;
    return (
      <WorkspaceClient
        pairingMode={
          pairing === "true"
            ? "lan"
            : pairing === "false"
              ? "manual"
              : "unknown"
        }
      />
    );
  }
  return (
    <main className={styles.shell}>
      <div className={styles.login}>
        <div className={styles.heading}>
          <Brand />
          <Link className={styles.textButton} href="/">
            Back to site <Icon name="arrow" />
          </Link>
        </div>
        <div className={styles.loginContent}>
          <Loom />
          {configured ? (
            <div>
              <h1>
                Sign in to your workspace<span>.</span>
              </h1>
              <p>
                Sign in through the configured identity provider to manage your
                machines and AI jobs. Access is by invitation.
              </p>
              <a className={styles.primary} href="/auth/login">
                Sign in to console <Icon name="arrow" />
              </a>
            </div>
          ) : (
            <div role="status">
              <h1>Workspace unavailable</h1>
              <p>
                Console configuration is incomplete. Check the identity
                provider, API and session settings.
              </p>
            </div>
          )}
        </div>
      </div>
    </main>
  );
}
