"use client";

import { useEffect, useRef, type ReactNode } from "react";
import Link from "next/link";
import styles from "./console.module.css";

const paths = {
  check: "M4 12l5 5L20 6",
  home: "M3 3h7v7H3z M14 3h7v7h-7z M3 14h7v7H3z M14 14h7v7h-7z",
  network:
    "M12 2a3 3 0 1 0 .01 0 M5 15a3 3 0 1 0 .01 0 M19 15a3 3 0 1 0 .01 0 M6.5 15.4l4-7.7m3 0 4 7.7M8 18h8",
  jobs: "M3 12h4l3-8 4 16 3-8h4",
  recipes: "M12 3 2 8l10 5 10-5z M2 12l10 5 10-5 M2 16l10 5 10-5",
  machines: "M3 4h18v12H3z M8 20h8 M12 16v4",
  gpu: "M5 5h14v14H5z M9 9h6v6H9z M9 2v3m6-3v3M9 19v3m6-3v3M2 9h3m-3 6h3m14-6h3m-3 6h3",
  box: "M12 2 3 7v10l9 5 9-5V7z M3 7l9 5 9-5 M12 12v10 M7.5 4.5l9 5",
  add: "M12 5v14 M5 12h14",
  link: "M10 14l4-4 M8 11l-3 3a4 4 0 0 0 5.7 5.7l3-3 M16 13l3-3a4 4 0 0 0-5.7-5.7l-3 3",
  arrow: "M5 12h14m-6-6 6 6-6 6",
  right: "M9 6l6 6-6 6",
  down: "M6 9l6 6 6-6",
  close: "M6 6l12 12M18 6 6 18",
  panel:
    "M5 4h14a2 2 0 0 1 2 2v12a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2V6a2 2 0 0 1 2-2z M9 4v16",
  help: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M9 9a3 3 0 1 1 5 2.3c-1.3 1-2 1.3-2 2.7 M12 17h.01",
  exit: "M10 4H5a2 2 0 0 0-2 2v12a2 2 0 0 0 2 2h5 M9 12h12m-5-5 5 5-5 5",
  refresh:
    "M20 10a8 8 0 0 0-14-3L3 10m0-6v6h6 M4 14a8 8 0 0 0 14 3l3-3m0 6v-6h-6",
  search: "M17 10a7 7 0 1 1-14 0 7 7 0 1 1 14 0 M15 15l6 6",
  menu: "M3 6h18M3 12h18M3 18h18",
  guide:
    "M3 4h5a4 4 0 0 1 4 4v13a4 4 0 0 0-4-4H3z M21 4h-5a4 4 0 0 0-4 4v13a4 4 0 0 1 4-4h5z",
  terminal: "M4 6l6 6-6 6m9 0h7",
  clock: "M22 12a10 10 0 1 1-20 0 10 10 0 1 1 20 0 M12 6v6l4 2",
  copy: "M8 8h12v13H8z M4 16H3V3h12v1",
};
export type IconName = keyof typeof paths;
export function Icon({ name, size = 18 }: { name: IconName; size?: number }) {
  return (
    <svg
      aria-hidden="true"
      width={size}
      height={size}
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.7"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <path d={paths[name]} />
    </svg>
  );
}

export function Brand() {
  return (
    <Link className={styles.brand} href="/" aria-label="Hyperlooms home">
      <b>
        h<span>yperlooms</span>
      </b>
    </Link>
  );
}

export function Modal({
  title,
  children,
  onClose,
}: {
  title: string;
  children: ReactNode;
  onClose: () => void;
}) {
  const ref = useRef<HTMLDialogElement>(null);
  useEffect(() => {
    const dialog = ref.current!;
    dialog.showModal();
    return () => dialog.close();
  }, []);
  return (
    <dialog
      ref={ref}
      aria-label={title}
      className={styles.modal}
      onCancel={onClose}
      onClick={(event) => {
        if (event.target === ref.current) onClose();
      }}
    >
      <div className={styles.dialogBody}>
        <div className={styles.heading}>
          <h2>{title}</h2>
          <button
            className={styles.iconButton}
            aria-label="Close"
            type="button"
            onClick={onClose}
          >
            <Icon name="close" />
          </button>
        </div>
        {children}
      </div>
    </dialog>
  );
}

// Each curve is a thread in the same folded ribbon. No activity data is simulated.
// The orbital grid is static. Only the small signal markers move.
const meridians = Array.from({ length: 13 }, (_, i) => (i + 1) * 7.5);
const parallels = Array.from({ length: 23 }, (_, i) => (i - 11) * 8.5);

export function Loom() {
  return (
    <div className={styles.loom} aria-hidden="true">
      <svg viewBox="0 0 570 250" fill="none">
        <defs>
          <radialGradient id="horizon" cx=".23" cy=".14" r=".88">
            <stop stopColor="#b65022" stopOpacity=".58" />
            <stop offset=".46" stopColor="#442116" />
            <stop offset="1" stopColor="#101012" />
          </radialGradient>
          <linearGradient id="arc" x2=".74" y2="1">
            <stop stopColor="#ffe1ba" />
            <stop offset=".4" stopColor="#ff7736" />
            <stop offset="1" stopColor="#ff6924" stopOpacity=".12" />
          </linearGradient>
        </defs>
        <g transform="translate(330 127) rotate(-19)">
          <ellipse rx="230" ry="58" stroke="#ff9057" strokeOpacity=".32" />
          <circle r="102" fill="url(#horizon)" stroke="url(#arc)" />
          <g stroke="url(#arc)" strokeWidth=".62" opacity=".74">
            {meridians.map((rx) => (
              <ellipse key={rx} rx={rx} ry="102" />
            ))}
            {parallels.map((y) => {
              const x = Number(Math.sqrt(10404 - y * y).toFixed(2));
              return (
                <path key={y} d={`M${-x} ${y} q${x} ${x * 0.36} ${2 * x} 0`} />
              );
            })}
          </g>
          <path d="M-230 0a230 58 0 0 0 460 0" stroke="#ff9154" />
          <ellipse
            rx="256"
            ry="75"
            stroke="#ffb27c"
            opacity=".42"
            strokeDasharray="2 7"
          />
          {[
            [0, 58],
            [184, 34.8],
            [-184, -34.8],
            [230, 0],
          ].map(([x, y]) => (
            <g key={x} transform={`translate(${x} ${y})`}>
              <circle
                className={styles.signal}
                r="10"
                fill="#ff7636"
                opacity=".24"
              />
              <circle r="3.5" fill="#ffe9cf" stroke="#ff7622" />
            </g>
          ))}
        </g>
      </svg>
    </div>
  );
}

export function MachineArt() {
  return (
    <svg
      aria-hidden="true"
      width="112"
      height="82"
      viewBox="0 0 112 82"
      fill="none"
      strokeLinejoin="round"
    >
      <path
        d="m0 41 56 29 56-29M0 53l56 29 56-29M0 29l56 29 56-29"
        stroke="#343436"
        strokeDasharray="2 3"
      />
      {[28, 14, 0].map((offset, i) => (
        <g
          key={offset}
          transform={"translate(0 " + offset + ")"}
          stroke={i === 1 ? "#ff7136" : "#66666a"}
        >
          <path
            d="m19 22 37-18 37 18v8L56 48 19 30z"
            fill={i === 1 ? "#562712" : "#1e1f22"}
          />
          <path
            d="m19 22 37 18 37-18-37-18z"
            fill={i === 1 ? "#ff6827" : "#2b2c30"}
          />
          <path
            d="M56 40v8m-29-18 3 1.5m2 1 3 1.5m37 2 13-6"
            stroke={i === 1 ? "#ffa978" : "#939397"}
          />
        </g>
      ))}
      <path d="m45 22 11-5 11 5-11 5z" fill="#ff7239" stroke="#ff9b70" />
    </svg>
  );
}
