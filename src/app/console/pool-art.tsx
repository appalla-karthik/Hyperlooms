import { useId } from "react";
import c from "./gpu-lobby.module.css";

// Illustrative hardware, never a temperature, load or fan-speed reading.
export function PoolArt({
  running,
  integrated,
}: {
  running: boolean;
  integrated: boolean;
}) {
  const id = useId();
  const fill = (key: string) => "url(#" + id + key + ")";
  return (
    <svg
      className={c.hardware}
      viewBox="0 0 260 156"
      aria-hidden="true"
      data-running={running}
    >
      <defs>
        <pattern
          id={id + "grid"}
          patternUnits="userSpaceOnUse"
          width="14"
          height="14"
        >
          <path
            d="M14 0H0V14"
            stroke="currentColor"
            strokeOpacity=".22"
            strokeWidth=".6"
            fill="none"
          />
        </pattern>
        <linearGradient id={id + "metal"} x1="0%" y1="0%" x2="30%" y2="100%">
          <stop stopColor="#cfcebd" />
          <stop offset=".08" stopColor="#655e58" />
          <stop offset=".48" stopColor="#26222a" />
          <stop offset="1" stopColor="#15141a" />
        </linearGradient>
        <linearGradient id={id + "blade"} x2="1" y2="1">
          <stop stopColor="#a8a6a5" />
          <stop offset=".39" stopColor="#585457" />
          <stop offset="1" stopColor="#19181c" />
        </linearGradient>
        <radialGradient id={id + "glow"}>
          <stop stopColor="currentColor" stopOpacity=".35" />
          <stop offset="1" stopColor="currentColor" stopOpacity="0" />
        </radialGradient>
        <pattern
          id={id + "fins"}
          width="3"
          height="3"
          patternUnits="userSpaceOnUse"
        >
          <rect width="3" height="3" fill="#131214" />
          <path d="M1 0V3" stroke="#5a4d42" strokeWidth="1" />
        </pattern>
      </defs>
      <rect width="260" height="156" fill={fill("grid")} />
      <rect width="260" height="156" fill={fill("glow")} />
      {[0, 180].map((angle) => (
        <g
          key={angle}
          transform={"rotate(" + angle + " 130 78)"}
          stroke="currentColor"
          fill="none"
          strokeWidth=".8"
          opacity=".65"
        >
          <path d="M0 126H46l35-35h54M0 132h52l32-32h65M0 139h57l28-28h65M20 156h46l16-16h31l12-12h128M151 156l32-32h77M0 54h13l12 12h46" />
          <circle cx="113" cy="140" r="2" fill="currentColor" />
          <path d="M10 12h8m-4-4v8M246 80h8m-4-4v8" />
        </g>
      ))}
      {integrated ? (
        <g transform="translate(130 77) rotate(-14)">
          <rect
            x="-56"
            y="-56"
            width="112"
            height="112"
            rx="6"
            fill="#12252b"
            stroke="currentColor"
          />
          {[0, 90, 180, 270].map((a) => (
            <g key={a} transform={"rotate(" + a + ")"}>
              {Array.from({ length: 20 }, (_, i) => (
                <rect
                  key={i}
                  x={i * 5 - 49}
                  y="-59"
                  width="2.6"
                  height="11"
                  fill="#e2bd74"
                />
              ))}
            </g>
          ))}
          <rect
            x="-43"
            y="-43"
            width="86"
            height="86"
            rx="7"
            fill={fill("metal")}
            stroke="#bbb"
          />
          <rect
            x="-34"
            y="-34"
            width="68"
            height="68"
            fill="#191923"
            stroke="currentColor"
          />
          <text
            y="14"
            textAnchor="middle"
            fill="#fff5de"
            fontSize="46"
            fontWeight="750"
          >
            h<tspan fill="currentColor">.</tspan>
          </text>
        </g>
      ) : (
        <g transform="translate(130 77) rotate(-12) translate(-130 -77)">
          <path
            d="M36 51H227V121H125V128H61V121H36Z"
            fill="#121418"
            stroke="#c49162"
          />
          {Array.from({ length: 29 }, (_, i) => (
            <rect
              key={i}
              x={62 + i * 2.15}
              y="121"
              width="1.45"
              height="6.5"
              fill="#f7bb64"
            />
          ))}
          <path
            d="M32 26h-9v4h6v92l5 7h3V26ZM38 46H25v16h13M38 74H25v16h13"
            fill={fill("metal")}
            stroke="#c4ac93"
            strokeWidth=".9"
          />
          <path
            d="M37 34H211l17 15v55l-14 13H37Z"
            stroke="#d5b598"
            strokeWidth="1.4"
            fill={fill("metal")}
          />
          <path d="M44 39h163l15 13v49l-13 11H44Z" fill={fill("fins")} />
          <path
            d="M38 34h171l10 9h-76l-14 18-14-18H38ZM38 117h175l10-10h-84l-10-16-13 16H38Z"
            fill={fill("metal")}
            stroke="#73635b"
            strokeWidth=".7"
          />
          <path
            d="M40 36h66l9 6H40ZM151 110h65l-7 5h-68Z"
            fill="currentColor"
          />
          {[84, 174].map((x) => (
            <g key={x} transform={"translate(" + x + " 76)"}>
              <circle
                r="40"
                stroke="#ae9888"
                strokeWidth="1.5"
                fill="#131213"
              />
              <circle
                r="37"
                stroke="currentColor"
                strokeWidth="1.4"
                fill="#151619"
              />
              <g className={c.rotor}>
                {Array.from({ length: 11 }, (_, i) => (
                  <path
                    key={i}
                    d="M-4 -10Q-18 -20 -5 -35Q2 -36 11 -33Q-2 -25 2 -9Z"
                    fill={fill("blade")}
                    stroke="#82756c"
                    strokeWidth=".45"
                    transform={"rotate(" + (i * 360) / 11 + ")"}
                  />
                ))}
              </g>
              <circle r="12" fill="#201e1e" stroke="#91837e" />
              <text
                x="0"
                y="5"
                textAnchor="middle"
                fontSize="15"
                fontWeight="800"
                fill="#fff"
              >
                h<tspan fill="currentColor">.</tspan>
              </text>
            </g>
          ))}
          <path
            d="M125 72h8m-8 4h8m-8 4h8"
            stroke="currentColor"
            strokeWidth="2"
          />
        </g>
      )}
    </svg>
  );
}
