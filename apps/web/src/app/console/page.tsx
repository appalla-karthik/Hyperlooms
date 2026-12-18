import Link from "next/link";
import { recentlySignedOut, sessionToken, settings } from "@/lib/console-auth";
import { WorkspaceClient } from "./workspace-client";
import { Brand, Icon } from "./ui";
import styles from "./console.module.css";
import gateway from "./gateway.module.css";

export const dynamic = "force-dynamic";
export const metadata = { title: "Workspace - Hyperlooms" };

export default async function ConsolePage({
  searchParams,
}: {
  searchParams: Promise<{ auth?: string }>;
}) {
  const { auth } = await searchParams;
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
  const signedOut = !auth && (await recentlySignedOut());
  return (
    <main className={`${styles.shell} ${gateway.page}`}>
      <header className={gateway.header}>
        <Brand />
        <Link className={gateway.back} href="/">
          Back to site <Icon name="arrow" />
        </Link>
      </header>
      <div className={gateway.content}>
        {configured ? (
          <>
            {signedOut ? (
              <>
                <h1>
                  See you <em>soon.</em>
                </h1>
                <p role="status">
                  You’ve signed out of your Hyperlooms workspace.
                </p>
              </>
            ) : (
              <>
                <h1>
                  Sign in to your <em>workspace.</em>
                </h1>
                <p>
                  Manage your machines, run approved AI jobs and view results.
                </p>
              </>
            )}
            {auth && (
              <p className={gateway.error} role="alert">
                {auth === "expired"
                  ? "Your sign-in link expired. Please start again."
                  : auth === "unavailable"
                    ? "The sign-in service is unavailable. Please try again shortly."
                    : "We couldn’t complete sign-in. Please try again."}
              </p>
            )}
            <div className={gateway.actions}>
              <a href="/auth/login">
                Sign in to console <Icon name="arrow" />
              </a>
              <a href="/auth/login?mode=signup">Create an account</a>
            </div>
          </>
        ) : (
          <div role="status">
            <h1>Workspace unavailable</h1>
            <p>
              Console configuration is incomplete. Check the identity provider,
              API and session settings.
            </p>
          </div>
        )}
      </div>
    </main>
  );
}
