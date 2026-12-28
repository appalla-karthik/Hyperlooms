import { useEffect, useState } from "react";
import c from "./gpu-lobby.module.css";

// Local illustration of IntelTrial.FIXED_INPUT. Never sent with RUN.
const points = [1, 2, 3, 4];
function fit(round: number) {
  let w = 0,
    b = 0;
  for (let step = 0; step < round; step++) {
    const errors = points.map((x) => w * x + b - 2 * x);
    w -= (0.02 * errors.reduce((sum, e, i) => sum + e * (i + 1), 0)) / 4;
    b -= (0.02 * errors.reduce((sum, e) => sum + e, 0)) / 4;
  }
  const loss = points.reduce((sum, x) => sum + (w * x + b - 2 * x) ** 2, 0) / 4;
  return { w, b, loss };
}
const frames = Array.from({ length: 21 }, (_, i) => fit(i));

export function SampleLab() {
  const [round, setRound] = useState(6);
  const [playing, setPlaying] = useState(false);
  useEffect(() => {
    if (!playing) return;
    const timer = setTimeout(() => {
      setRound(round + 1);
      if (round >= 19) setPlaying(false);
    }, 350);
    return () => clearTimeout(timer);
  }, [round, playing]);
  const { w, b, loss } = frames[round]!;
  const y = (val: number) => 118 - val * 12;
  return (
    <section className={c.lab} aria-label="Local sample simulation">
      <h2>
        Sample lab <span>Local</span>
      </h2>
      <p>Linear regression · 4 data points</p>
      <svg
        viewBox="0 0 226 143"
        role="img"
        aria-label={
          "Round " + round + ", mean squared error " + loss.toFixed(4)
        }
      >
        {[0, 2, 4, 6, 8].map((n) => (
          <g key={n}>
            <text x="9" y={y(n) + 3}>
              {n}
            </text>
            <path
              d={"M26 " + y(n) + "h187"}
              stroke="#3b3746"
              strokeDasharray="3 3"
            />
          </g>
        ))}
        {points.map((x) => (
          <g key={x} transform={"translate(" + (26 + x * 43) + " 0)"}>
            <path d="M0 12V118" stroke="#36323e" />
            <text x="-3" y="134">
              {x}
            </text>
            <path
              d={"M0 " + y(x * 2) + "V" + y(w * x + b)}
              stroke="#e1b3ff"
              strokeDasharray="3 2"
            />
          </g>
        ))}
        <path
          d={"M26 " + y(b) + "L213 " + y((w * 187) / 43 + b)}
          stroke="#bd9aff"
          strokeWidth="2.4"
          strokeLinecap="round"
        />
        {points.map((x) => (
          <circle
            key={x}
            cx={26 + x * 43}
            cy={y(2 * x)}
            r="4.3"
            fill="#ffb678"
            stroke="#211c2b"
            strokeWidth="1.6"
          />
        ))}
      </svg>
      <div className={c.scrub}>
        <button
          aria-label={playing ? "Pause simulation" : "Play simulation"}
          onClick={() => {
            if (round === 20) setRound(0);
            setPlaying(!playing);
          }}
        >
          {playing ? "Ⅱ" : "▶"}
        </button>
        <input
          type="range"
          aria-label="Preview training round"
          value={round}
          min={0}
          max={20}
          onChange={(e) => {
            setPlaying(false);
            setRound(+e.target.value);
          }}
        />
      </div>
      <div className={c.readout}>
        <span>
          Round <b>{round}/20</b>
        </span>
        <span title="Mean squared error">
          MSE <b>{loss.toFixed(4)}</b>
        </span>
      </div>
      <p>Drag to explore the fit. The Circle sample runs all 20 rounds.</p>
      <details>
        <summary>What gets sent?</summary>
        <p>
          Four fixed pairs (1, 2), (2, 4), (3, 6), (4, 8). The worker fits a
          line at a learning rate of 0.01. Your files stay on your device.
        </p>
      </details>
    </section>
  );
}
