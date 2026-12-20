import styles from "./wake.module.css";

// One illustration per surface. All motion is local, with no video or image downloads.
export function SpaceCat() {
  return (
    <svg
      viewBox="0 0 400 242"
      aria-hidden="true"
      className={styles.art}
      fill="none"
      strokeLinecap="round"
      strokeLinejoin="round"
    >
      <defs>
        <linearGradient id="fur" x2="0" y2="1">
          <stop stopColor="#ffcf8e" />
          <stop offset=".54" stopColor="#ff9850" />
          <stop offset="1" stopColor="#d95725" />
        </linearGradient>
        <linearGradient id="case" x2=".2" y2="1">
          <stop stopColor="#554544" />
          <stop offset=".16" stopColor="#383032" />
          <stop offset="1" stopColor="#201e24" />
        </linearGradient>
        <radialGradient id="sunset">
          <stop stopColor="#ff8038" stopOpacity=".28" />
          <stop offset="1" stopColor="#ff8038" stopOpacity="0" />
        </radialGradient>
        <path
          id="spark"
          d="M0-7Q1-1 5 0Q1 1 0 7Q-1 1-5 0Q-1-1 0-7"
          fill="#ffd5a0"
        />
        <g id="paw">
          <path
            d="M-16 0Q-19 25-8 27Q1 32 12 26Q20 21 16 1"
            fill="#150f14"
            opacity=".5"
            transform="translate(0 4)"
          />
          <path d="M-16-4Q-21 23-9 25Q2 30 12 24Q21 20 15-4" fill="#ffe2b8" />
          <path d="M-6 25v-6m12 7v-7" stroke="#dc925c" strokeWidth="2.5" />
        </g>
      </defs>
      <ellipse cx="200" cy="146" rx="185" ry="95" fill="url(#sunset)" />
      <g transform="rotate(-13 200 144)">
        <ellipse
          cx="200"
          cy="144"
          rx="183"
          ry="56"
          stroke="#ffc888"
          strokeOpacity=".26"
          strokeDasharray="2 6"
        />
        <circle cx="27" cy="126" r="3" fill="#ffaa6c" />
        <circle cx="373" cy="162" r="2" fill="#ffe6c4" />
      </g>
      <g className={styles.stars}>
        <use href="#spark" x="80" y="79" />
        <use href="#spark" x="328" y="63" />
        <use href="#spark" x="57" y="206" />
        <use href="#spark" x="351" y="171" />
      </g>
      <path d="M108 38a13 13 0 1 0 12 19q-17 2-12-19" fill="#ffcb8e" />
      <ellipse cx="200" cy="221" rx="121" ry="9" fill="#09090b" opacity=".8" />
      <g className={styles.tail} strokeWidth="25">
        <path d="M260 191Q321 216 325 164Q325 140 344 134" stroke="#ed7a37" />
        <path d="M315 191l3-4m7-21v-5" stroke="#bc4c26" strokeWidth="26" />
        <path d="M330 147q5-10 14-13" stroke="#ffe1b0" />
      </g>
      <path d="M107 187Q79 91 199 90Q323 91 295 189" fill="url(#fur)" />
      <g className={styles.head}>
        <path
          d="M125 108Q110 67 128 48Q135 44 168 66Q198 57 231 66Q263 43 271 48Q289 73 274 108C289 160 241 165 199 165C152 165 108 153 125 108Z"
          fill="url(#fur)"
          stroke="#ffbb76"
          strokeWidth="2"
        />
        <path
          d="M131 92q-7-20 1-34 10 3 22 15m114 19q7-20-1-34-10 3-22 15"
          fill="#a13f32"
        />
        <path d="M130 86q0-11 4-17l13 8m122 9q0-11-4-17l-13 8" fill="#ff9781" />
        <path
          d="M177 65q10 32 10-2m6-1q6 47 13 0m6 1q0 34 10 2M122 115q42-5 1-10m0 24q40-15-2-9m156-5q-42-5-1-10m0 24q-40-15 2-9"
          fill="#ce5422"
        />
        <path
          d="M142 139q10-9 29-6c16 2 15-22 29-22s13 24 29 22q22-2 29 6-4 22-59 22-49-1-57-22"
          fill="#ffe5bc"
        />
        <g stroke="#40202a" strokeWidth="4.4">
          <g className={styles.lids}>
            <path d="M151 109q10 13 23 0m51 0q13 13 23 0" />
          </g>
          <g className={styles.eyes} fill="#40202a">
            <ellipse cx="163" cy="110" rx="4" ry="6" />
            <ellipse cx="236" cy="110" rx="4" ry="6" />
          </g>
          <path d="M191 127q6 6 9-3 3 9 9 3" strokeWidth="2.5" />
        </g>
        <path d="M194 120q6-3 12 0-6 10-12 0" fill="#803734" />
        <path d="M145 125h12m85 0h12" stroke="#fa7051" strokeWidth="7" />
        <path
          d="M139 130l-29-3m30 9-25 5m145-11 29-3m-30 9 25 5"
          stroke="#ffe6c4"
          strokeWidth="2"
        />
      </g>
      <path
        d="M101 152Q100 142 110 142H290Q300 142 299 152L290 212H110Z"
        fill="url(#case)"
        stroke="#9e7c68"
        strokeWidth="1.6"
      />
      <path d="M88 212h224q-3 10-15 10H103q-12 0-15-10" fill="#675250" />
      <path d="M90 212h220" stroke="#f7bc91" strokeWidth="1.6" />
      <path
        d="M191 166v23m0-8c0-10 13-10 13-1v9"
        stroke="#fff3dc"
        strokeWidth="5"
      />
      <circle cx="213" cy="188" r="3" fill="#ff763b" />
      <use href="#paw" x="139" y="143" />
      <use href="#paw" x="261" y="143" />
      <g stroke="#ffcf9e" strokeWidth="3">
        <path className={styles.sleep} d="M286 64h10l-10 10h10" />
        <path
          className={styles.sleep}
          d="M299 40h14l-14 14h14"
          style={{ animationDelay: "-.85s" }}
        />
        <path
          className={styles.sleep}
          d="M282 15h17l-17 17h17"
          style={{ animationDelay: "-1.6s" }}
        />
      </g>
    </svg>
  );
}
