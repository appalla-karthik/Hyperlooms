"use client";
import { useEffect, useRef, useState } from "react";

export function SiteHeader({
  signedIn,
  canRegister,
}: {
  signedIn: boolean;
  canRegister: boolean;
}) {
  const [open, setOpen] = useState(false);
  const [onLight, setOnLight] = useState(false);
  const toggle = useRef<HTMLButtonElement>(null);
  useEffect(() => {
    const hero = document.getElementById("hero-vista");
    if (!hero) return;
    const updateTheme = () =>
      setOnLight(hero.getBoundingClientRect().bottom <= 90);
    updateTheme();
    window.addEventListener("scroll", updateTheme, { passive: true });
    window.addEventListener("resize", updateTheme);
    return () => {
      window.removeEventListener("scroll", updateTheme);
      window.removeEventListener("resize", updateTheme);
    };
  }, []);
  useEffect(() => {
    function closeOnEscape(event: KeyboardEvent) {
      if (event.key === "Escape" && open) {
        setOpen(false);
        toggle.current?.focus();
      }
    }
    document.addEventListener("keydown", closeOnEscape);
    return () => document.removeEventListener("keydown", closeOnEscape);
  }, [open]);
  return (
    <header className={`site-header${onLight ? " is-light" : ""}`}>
      <div className="header-inner section-shell">
        <a
          className="brand"
          href="#main"
          onClick={() => setOpen(false)}
          aria-label="Hyperlooms home"
        >
          hyperlooms
        </a>
        <button
          ref={toggle}
          className="menu-toggle"
          aria-expanded={open}
          aria-controls="primary-navigation"
          onClick={() => setOpen(!open)}
          aria-label={open ? "Close navigation" : "Open navigation"}
        >
          <span />
          <span />
        </button>
        <nav
          id="primary-navigation"
          className={`primary-navigation${open ? " is-open" : ""}`}
          aria-label="Main navigation"
        >
          <a href="#network" onClick={() => setOpen(false)}>
            Product
          </a>
          <a href="#approach" onClick={() => setOpen(false)}>
            How it works
          </a>
          <a href="#progress" onClick={() => setOpen(false)}>
            Hardware
          </a>
          <a
            href="https://github.com/appalla-karthik/Hyperlooms/tree/main/docs"
            onClick={() => setOpen(false)}
          >
            Docs
          </a>
          {!signedIn && (
            <a
              className="header-login"
              href="/auth/login"
              onClick={() => setOpen(false)}
            >
              Sign in
            </a>
          )}
          <a
            className="header-cta"
            href={
              signedIn
                ? "/console"
                : canRegister
                  ? "/auth/login?mode=signup"
                  : "https://github.com/appalla-karthik/Hyperlooms"
            }
            onClick={() => setOpen(false)}
          >
            {signedIn
              ? "Open workspace"
              : canRegister
                ? "Get started"
                : "Explore GitHub"}{" "}
            <span aria-hidden="true">↗</span>
          </a>
        </nav>
      </div>
    </header>
  );
}
