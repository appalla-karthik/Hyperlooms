import Link from "next/link";
import {
  recentlySignedOut,
  hasSession,
  settings,
  signupEnabled,
} from "@/lib/console-auth";
import { WorkspaceClient } from "./workspace-client";
import { Brand, Icon } from "./ui";
import styles from "./console.module.css";
import gateway from "./gateway.module.css";

export const dynamic = "force-dynamic";
export const metadata = { title: "Workspace - Hyperlooms" };

function authMessage(reason: string) {
  switch (reason) {
    case "expired":
      return "Your sign-in link expired. Please start again.";
    case "unavailable":
      return "The sign-in service is unavailable. Please try again shortly.";
    case "origin":
      return "Open the published Hyperlooms site to sign in. This preview uses a different address.";
    case "private":
      return "Registration is closed during the private preview. Sign in with your test account.";
    default:
      return "We couldn’t complete sign-in. Please try again.";
  }
}

export default async function ConsolePage({
  searchParams,
}: {
  searchParams: Promise<{ auth?: string }>;
}) {
  const { auth } = await searchParams;
  let config;
  try {
    config = settings();
  } catch {
    config = null;
  }
  const signedIn = Boolean(config && (await hasSession()));
  if (signedIn && config?.api) {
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
  const signedOut = !signedIn && !auth && (await recentlySignedOut());
  return (
    <main className={`${styles.shell} ${gateway.page}`}>
      <div className={gateway.landscape} aria-hidden="true">
        {signedOut && (
          <svg
            className={gateway.orbits}
            viewBox="-250 -250 500 500"
            fill="none"
          >
            <g stroke="#ffd4a2" strokeWidth=".7">
              <circle r="183" opacity=".42" />
              <circle r="201" opacity=".42" strokeDasharray="1 6" />
              <circle r="218" opacity=".22" />
            </g>
            <g className={gateway.outer}>
              <circle
                r="218"
                stroke="#ffb67c"
                strokeDasharray="24 500 90 756"
              />
              <circle cx="-218" r="3" fill="#ffd4a2" />
              <circle cy="-218" r="5" stroke="#ffb67c" />
            </g>
            <g className={gateway.inner}>
              <circle
                r="183"
                stroke="#ffe5bb"
                strokeDasharray="74 390 12 674"
              />
              <circle cy="-183" r="3" fill="#fff5da" />
              <circle cx="183" r="2" fill="#fff5da" />
            </g>
          </svg>
        )}
      </div>
      {signedOut && (
        <input
          type="checkbox"
          className={gateway.pause}
          aria-label="Pause orbit animation"
        />
      )}
      <header className={gateway.header}>
        <Brand />
        <Link className={gateway.back} href="/">
          Back to site <Icon name="arrow" />
        </Link>
      </header>
      <div className={gateway.content}>
        {signedIn ? (
          <>
            <h1>
              Welcome to <em>Hyperlooms.</em>
            </h1>
            <p role="status">
              You’re signed in. Machine pairing and jobs will be available when
              the compute service is connected.
            </p>
            <form
              action="/auth/logout"
              method="post"
              className={gateway.actions}
            >
              <button type="submit">
                Sign out <Icon name="exit" />
              </button>
            </form>
          </>
        ) : config ? (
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
                  {config.api
                    ? "Manage your machines, run approved AI jobs and view results."
                    : "Use your Hyperlooms account to access the private preview."}
                </p>
              </>
            )}
            {auth && (
              <p className={gateway.error} role="alert">
                {authMessage(auth)}
              </p>
            )}
            <div className={gateway.actions}>
              <a href="/auth/login">
                Sign in to console <Icon name="arrow" />
              </a>
              {signupEnabled() && (
                <a href="/auth/login?mode=signup">Create an account</a>
              )}
            </div>
          </>
        ) : (
          <>
            <div role="status">
              <h1>Workspace preview</h1>
              <p>
                This preview isn’t connected to the account service yet. Sign-in
                and account creation are unavailable.
              </p>
            </div>
            <div className={gateway.actions}>
              <Link href="/#network">
                Explore Hyperlooms <Icon name="arrow" />
              </Link>
            </div>
          </>
        )}
      </div>
    </main>
  );
}
