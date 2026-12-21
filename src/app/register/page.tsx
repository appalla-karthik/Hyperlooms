"use client";

import { useEffect, useState } from "react";
import { Brand, Icon } from "../console/ui";
import styles from "../console/console.module.css";
import card from "./register.module.css";

export default function RegisterPC() {
  const [challenge, setChallenge] = useState("");
  const [account, setAccount] = useState("");
  const [phase, setPhase] = useState("loading");
  useEffect(() => {
    const id = location.hash.slice(1);
    let active = true;
    async function check() {
      if (!/^[a-f0-9]{64}$/.test(id)) {
        setPhase("invalid");
        return;
      }
      setChallenge(id);
      try {
        const response = await fetch("/api/console/reviews", {
          cache: "no-store",
        });
        const user = response.ok ? (await response.json()).account : "";
        if (active) {
          setAccount(user);
          setPhase(
            user ? "ready" : response.status === 401 ? "login" : "offline",
          );
        }
      } catch {
        if (active) setPhase("offline");
      }
    }
    void check();
    function resume() {
      if (active) void check();
    }
    window.addEventListener("focus", resume);
    return () => {
      active = false;
      window.removeEventListener("focus", resume);
    };
  }, []);
  const [result, setResult] = useState("");
  async function confirm() {
    setResult("saving");
    try {
      const response = await fetch("/api/console/reviews", {
        method: "POST",
        headers: { "Content-Type": "application/json" },
        body: JSON.stringify({ challenge }),
      });
      setResult(response.ok ? "done" : "failed");
    } catch {
      setResult("failed");
    }
  }
  const done = result === "done";
  return (
    <main className={styles.shell}>
      <div className={card.center}>
        <div className={card.card}>
          <Brand />
          <div className={card.mark}>
            <Icon name={done ? "check" : "machines"} size={26} />
          </div>
          <h1>{done ? "Return to your PC" : "Connect this PC"}</h1>
          <div role="status">
            {done ? (
              <p>
                In the Windows agent, select <strong>Check account</strong>.
                Confirm your account and select{" "}
                <strong>Register this PC</strong> to submit the GPU report.
                Sharing stays off.
              </p>
            ) : result === "failed" ? (
              <p>
                Couldn’t confirm this request. Check your account in the agent
                first. If the request expired, cancel it and start again.
              </p>
            ) : phase === "loading" ? (
              <p>Checking your account…</p>
            ) : phase === "invalid" ? (
              <p>
                Open this page from Compatibility in the Hyperlooms agent after
                passing the GPU check.
              </p>
            ) : phase === "offline" ? (
              <p>
                The compute service is unavailable. Please retry in a moment.
              </p>
            ) : phase === "login" ? (
              <p>
                Sign in with your provider account in a new tab, then return
                here.
              </p>
            ) : (
              <>
                <p>
                  Signed in as <strong>{account}</strong>. Confirm only if you
                  started registration on this PC and the agent shows the same
                  code.
                </p>
                <code>{challenge.slice(0, 10).toUpperCase()}</code>
                <p>
                  Confirmation expires in 10 minutes. GPU sharing stays off.
                </p>
              </>
            )}
          </div>
          {done ? (
            <a className={styles.secondary} href="/console#machines">
              View machines <Icon name="arrow" />
            </a>
          ) : result === "failed" || phase === "invalid" ? null : phase ===
            "login" ? (
            <a
              className={styles.primary}
              href="/auth/login"
              target="_blank"
              rel="noopener noreferrer"
            >
              Sign in <Icon name="arrow" />
            </a>
          ) : phase === "offline" ? (
            <button
              className={styles.secondary}
              onClick={() => location.reload()}
            >
              Retry
            </button>
          ) : phase === "ready" ? (
            <button
              className={styles.primary}
              disabled={!!result}
              onClick={confirm}
            >
              Confirm account <Icon name="arrow" />
            </button>
          ) : null}
        </div>
      </div>
    </main>
  );
}
