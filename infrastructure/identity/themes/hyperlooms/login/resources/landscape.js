// Paint one pixel per stitch, then weave the scene into a cached canvas.
// Only the sky, water highlights and the local pointer trail need to change.
const panel = document.querySelector(".tapestry");
const dawn = panel.dataset.scene === "dawn";
const canvas = panel.querySelector("canvas");
const button = panel.querySelector("button");
const ctx = canvas.getContext("2d", { alpha: false });
const cloth = document.createElement("canvas");
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const { abs, sin, cos, floor, round, min, max, PI } = Math;
const clamp = (n) => max(0, min(1, n));
const sunX = dawn ? 0.39 : 0.61;
const sunY = 0.41;
const lake = 0.66;
let w, h, thread, seed, stars, glints;
let time = 0,
  previous = 0,
  frame = 0,
  visible = false,
  paused = false;
const reverse = document.createElement("canvas");
const span = 3;
let tiles, cols, rows;
let pointer = null;
let moving = false;
function random() {
  seed = (Math.imul(1664525, seed) + 1013904223) >>> 0;
  return seed / 4294967296;
}
function gradient(c, y1, y2, colors) {
  const g = c.createLinearGradient(0, y1, 0, y2);
  colors.forEach((color, i) => g.addColorStop(i / (colors.length - 1), color));
  return g;
}
function pine(c, x, y, size) {
  c.fillRect(x, y - size, 1, size);
  for (let i = 1; i < size * 0.91; i++) {
    const width = floor(i * (0.12 + random() * 0.15));
    c.fillRect(x - width, y - size + i, 2 * width + 1, 1);
    if (random() > 0.42)
      c.fillRect(x - width - 1, y - size + i + 1, 2 * width + 3, 1);
  }
}

function paintLandscape() {
  seed = dawn ? 754 : 1397;
  stars = [];
  glints = [];
  pointer = null;
  moving = false;
  const scene = document.createElement("canvas");
  scene.width = w;
  scene.height = h;
  const c = scene.getContext("2d");
  const sx = round(w * sunX),
    sy = round(h * sunY);
  const water = round(lake * h);
  const radius = round(min(w * 0.16, h * 0.145));
  const sky = dawn
    ? ["#135699", "#499dd0", "#9bcddd", "#fbd4ac", "#ffbc70"]
    : ["#10152d", "#3f3452", "#974855", "#ec7446", "#ffb461"];
  c.fillStyle = gradient(c, 0, h * 0.51, sky);
  c.fillRect(0, 0, w, h);
  const glow = c.createRadialGradient(sx, sy, 0, sx, sy, radius * 2.4);
  glow.addColorStop(0, "#fff7b9");
  glow.addColorStop(0.5, "#ffbe6b86");
  glow.addColorStop(1, "#ffba7100");
  c.fillStyle = glow;
  c.fillRect(0, 0, w, h);
  // Blocky, uneven cloud banks and small detached streaks.
  for (let i = 0; i < 23; i++) {
    const x = floor(random() * w),
      y = floor((0.08 + random() * 0.35) * h);
    const length = round((0.04 + random() * 0.25) * w);
    const height = max(1, round(length * (0.05 + random() * 0.1)));
    for (let j = 0; j < length; j++) {
      const top = round(
        height *
          sin((j / length) * PI) *
          (0.7 + 0.24 * sin(j * 0.36) + 0.24 * random()),
      );
      c.fillStyle = dawn ? "#fff4e19c" : "#f99b796e";
      c.fillRect(x + j - round(length / 2), y - top, 1, top);
    }
    c.fillStyle = dawn ? "#fff7e7ba" : "#ffbd8180";
    c.fillRect(x - floor(length * 0.55), y, length, 1);
  }
  for (let i = 0; i < w * h * 0.003; i++) {
    stars.push([floor(random() * w), floor(random() * h * 0.33), random() * 6]);
  }
  c.fillStyle = dawn ? "#fff7d9" : "#fff2be";
  for (let i = -radius; i <= radius; i++) {
    const edge = round(Math.sqrt(radius * radius - i * i));
    c.fillRect(sx - edge, sy + i, 2 * edge + 1, 1);
  }
  // The peaks use several spatial frequencies so their silhouettes stay crisp
  // at a phone's wide aspect ratio as well as on a tall desktop panel.
  const tones = dawn
    ? [
        "#d59477",
        "#ac7374",
        "#75617a",
        "#4c5c75",
        "#294d62",
        "#173e4c",
        "#0b2a33",
      ]
    : [
        "#e47848",
        "#c2553a",
        "#9b4140",
        "#713443",
        "#4d2839",
        "#2c2032",
        "#171729",
      ];
  for (let layer = 0; layer < tones.length; layer++) {
    const phase = layer * 3.74 + (dawn ? 1.37 : 0);
    const ridges = [];
    const fill = gradient(c, (0.35 + layer * 0.046) * h, water, [
      tones[layer],
      dawn ? "#edb38b" : "#ff964b",
    ]);
    for (let x = 0; x < w; x++) {
      const u = x / w;
      const edge = abs(u - sunX);
      const ridge =
        sin(u * 12 + phase) +
        0.48 * sin(u * 23 + phase * 3) +
        0.23 * cos(u * 64 + phase) +
        0.15 * sin(u * 109 + phase * 2);
      const valley = 0.5 + layer * 0.022 - edge * (0.3 - 0.019 * layer);
      const y = min(
        water - 1,
        round(
          (valley - (ridge * 0.049 + 0.014 * random()) * (0.36 + edge)) * h,
        ),
      );
      ridges.push(y);
      c.fillStyle = fill;
      c.fillRect(x, y, 1, water - y);
      if (layer < 4 && x > 0 && (y - ridges[x - 1]) * (sx - x) > 0) {
        c.fillStyle = dawn ? "#ffedb99c" : "#ffc0839c";
        c.fillRect(x, y, 1, round(random() * 4));
      }
      if (layer >= 4) {
        c.fillStyle = tones[layer];
        const trees = round((layer - 3) * random() * h * 0.011);
        if (trees > 0) pine(c, x, min(y + 1, water - 1), trees);
      }
    }
  }
  // Reflect the ridgelines in strips with a broken path of light.
  for (let y = water; y < h; y++) {
    const dist = (y - water) / (h - water);
    const shift = round((random() - 0.5) * dist * w * 0.08);
    c.drawImage(
      scene,
      0,
      water - 1 - floor((y - water) * 0.59),
      w,
      1,
      shift,
      y,
      w,
      1,
    );
  }
  c.fillStyle = gradient(
    c,
    water,
    h,
    dawn
      ? ["#ffc685ea", "#75a8b9ab", "#152d4ce0"]
      : ["#ffa95eec", "#b85d5999", "#161329e8"],
  );
  c.fillRect(0, water, w, h - water);
  for (let i = 0; i < w * (h - water) * 0.075; i++) {
    const y = water + floor(random() * (h - water));
    const x = floor(random() * w);
    c.fillStyle = random() < 0.5 ? "#ffdfab52" : "#140e242b";
    c.fillRect(x, y, 1 + round(random() * w * 0.06), 1);
  }
  for (let y = water; y < h; y++) {
    const dist = (y - water) / (h - water);
    for (let i = 0; i < 3; i++) {
      const x = sx + round((random() - 0.5) * w * (0.11 + 0.33 * dist));
      const length = round(1 + random() * w * (0.06 + 0.04 * dist));
      c.fillStyle = random() < 0.5 ? "#fff5bd" : "#ffd182";
      c.fillRect(x - floor(length / 2), y, length, 1);
      glints.push([x, y, random() * 6, length]);
    }
  }
  // Stepped shorelines with successive stands of firs.
  const bank = Array(w).fill(h);
  const foreground = [];
  for (let side = 0; side < 2; side++) {
    const reach = w * ((side === 0) === dawn ? 0.29 : 0.43);
    for (let i = 0; i < reach; i++) {
      const x = side ? w - 1 - i : i;
      const u = 1 - i / reach;
      const y = round(
        (0.71 + u * (side ? 0.095 : 0.17) + sin(i * 0.12) * 0.01) * h,
      );
      bank[x] = y - round(u * h * 0.12);
      c.fillStyle = dawn ? "#14303c" : "#151323";
      c.fillRect(x, y - round(u * h * 0.12), 1, 1 + round(u * h * 0.12));
      pine(c, x, y, round(2 + random() * u * h * 0.15));
    }
  }
  c.fillStyle = dawn ? "#081f29" : "#0a0a15";
  for (let x = 0; x < w; x++) {
    const edge = abs(x / w - 0.52) * 2;
    const y = round(
      h * (0.985 - 0.198 * edge ** 2 + 0.019 * sin(x * 0.13) + 0.02 * random()),
    );
    foreground[x] = y;
    bank[x] = min(bank[x], y);
    c.fillRect(x, y, 1, h - y);
    if (random() < 0.29)
      pine(c, x, y + 1, round((0.012 + 0.11 * edge ** 3 * random()) * h));
  }
  for (const [fraction, height] of [
    [0.026, 0.3],
    [0.105, 0.205],
    [0.157, 0.105],
    [0.91, 0.16],
    [0.98, 0.245],
  ]) {
    const x = round(fraction * w);
    pine(c, x, foreground[x] + 4, round(h * height));
  }
  glints = glints.filter(([x, y, , length]) => {
    const margin = 2 + Math.ceil(length / 2);
    return (
      x >= margin &&
      x + margin < w &&
      bank.slice(x - margin, x + margin + 1).every((edge) => y < edge)
    );
  });
  const out = cloth.getContext("2d", { alpha: false });
  out.imageSmoothingEnabled = false;
  out.drawImage(scene, 0, 0, cloth.width, cloth.height);
  // Each cell has a different dye density and a diagonal thread.
  for (let y = 0; y < h; y++)
    for (let x = 0; x < w; x++) {
      const left = x * thread,
        top = y * thread;
      out.fillStyle = random() < 0.46 ? "#ffecce" : "#0e0c16";
      out.globalAlpha = random() * 0.105;
      out.fillRect(left, top, thread, thread);
      out.globalAlpha = 0.13;
      out.fillStyle = "#0b0913";
      out.fillRect(left, top, thread, 0.65);
      out.fillRect(left, top, 0.65, thread);
      out.fillStyle = "#ffefd8";
      out.globalAlpha = 0.085;
      const flip = (x + y) % 2;
      for (let i = 0; i < thread; i++)
        out.fillRect(left + (flip ? thread - 1 - i : i), top + i, 1, 1);
    }
  out.globalAlpha = 1;
  // Cache a lighter, reversed weave for the backs of the squares.
  reverse.width = cloth.width;
  reverse.height = cloth.height;
  const back = reverse.getContext("2d", { alpha: false });
  back.translate(0, cloth.height);
  back.scale(1, -1);
  back.drawImage(cloth, 0, 0);
  back.globalCompositeOperation = "screen";
  back.drawImage(cloth, 0, 0);
  back.fillStyle = "#ffffff38";
  back.fillRect(0, 0, cloth.width, cloth.height);
  cols = Math.ceil(w / span);
  rows = Math.ceil(h / span);
  tiles = Array.from({ length: cols * rows }, (_, i) => {
    const col = i % cols,
      row = floor(i / cols);
    const x = col * span,
      y = row * span;
    return {
      x,
      y,
      cx: x + span * (random() + 0.7 * sin(row * 0.8)),
      cy: y + span * (random() + 0.7 * cos(col * 0.9)),
      reach: 0.36 + 0.6 * random(),
      weight: 0.75 + 0.25 * random(),
      bend: ((col + row) % 2 ? 0.75 : 0.29) + 0.25 * random(),
      lift: 0,
      turn: 0,
      hit: null,
    };
  });
}

// Each new flock crosses in the opposite direction after the last bird exits.
let flock = null;
let nextEast = Math.random() < 0.5;
let nextFlight = 1 + Math.random() * 1.5;
function drawBirds() {
  if (reduced.matches || time < nextFlight) return;
  if (!flock) {
    const count = 2 + floor(Math.random() * 4);
    flock = {
      start: time,
      duration: 9 + Math.random() * 4,
      east: nextEast,
      altitude: 0.19 + Math.random() * 0.09,
      slope: (Math.random() - 0.5) * 0.075,
      birds: Array.from({ length: count }, (_, i) => ({
        delay: i * (0.042 + Math.random() * 0.024),
        offset: i % 2 ? (-0.024 * (i + 1)) / 2 : (0.018 * i) / 2,
        size: i === 0 ? 1 : 0.62 + 0.32 * Math.random(),
        phase: Math.random() * PI * 2,
      })),
    };
  }
  const progress = (time - flock.start) / flock.duration;
  if (flock.birds.every((bird) => progress > 1 + bird.delay)) {
    nextEast = !flock.east;
    nextFlight = time + 1.5 + Math.random() * 2.5;
    flock = null;
    return;
  }
  ctx.save();
  ctx.fillStyle = dawn ? "#142738" : "#211523";
  for (const bird of flock.birds) {
    const t = progress - bird.delay;
    if (t < 0 || t > 1) continue;
    const x = (w + 12) * t - 6;
    const y =
      h *
      (flock.altitude +
        bird.offset +
        flock.slope * (t - 0.5) +
        0.014 * sin(t * 6 + bird.phase * 0.35));
    // Short bursts of wingbeats separated by glides.
    const beat =
      sin(time * 14 + bird.phase) * clamp(2 * sin(time * 1.65 + bird.phase));
    const size = bird.size * min(1.1, w / 145);
    ctx.save();
    ctx.translate(flock.east ? x : w - x, y);
    ctx.scale(size, size);
    ctx.globalAlpha = 0.86;
    ctx.fillRect(-0.52, -0.18, 1.04, 0.75);
    for (const side of [-1, 1]) {
      for (let k = 0; k < 4; k++) {
        const rise =
          round(
            (beat * 1.95 - 0.85) * ((k + 1) / 4) - 0.6 * sin((k * PI) / 4),
          ) * 0.75;
        ctx.fillRect(
          side * (0.62 + k * 0.62) - 0.36,
          rise - 0.1,
          0.75,
          k === 3 ? 0.48 : 0.75,
        );
      }
    }
    ctx.restore();
  }
  ctx.restore();
}

function draw(delta = 0) {
  if (!stars) return;
  ctx.drawImage(cloth, 0, 0);
  ctx.save();
  ctx.scale(thread, thread);
  ctx.fillStyle = "#fff7c9";
  for (const [x, y, p] of stars) {
    ctx.globalAlpha =
      (dawn ? 0.14 : 0.64) * (0.56 + 0.44 * sin(time * 1.2 + p));
    ctx.fillRect(x, y, 1, 1);
    if (p < 0.34) {
      ctx.fillRect(x - 1, y + 0.35, 3, 0.3);
      ctx.fillRect(x + 0.35, y - 1, 0.3, 3);
    }
  }
  const rippleTime = time * 1.12;
  for (const [x, y, p, length] of glints) {
    ctx.globalAlpha = 0.5 + 0.45 * sin(rippleTime * 1.5 + p);
    ctx.fillStyle = p > 3 ? "#fffbd1" : "#fd9140";
    ctx.fillRect(
      x + round(1.7 * sin(rippleTime * 1.25 + p)) - floor(length / 2),
      y,
      length,
      0.75,
    );
  }
  drawBirds();
  drawFlips(delta);
  ctx.restore();
}

// Each tile flips its own patch of the landscape. Unlike the fold angle,
// the opacity follows the pointer's influence, so distant tiles fade away.
function drawFlips(delta) {
  if (!moving && !pointer) return;
  const decay = Math.exp(-delta / 79);
  const rise = 1 - Math.exp(-min(32, delta) / 42);
  const settle = 1 - Math.exp(-min(32, delta) / 32);
  const size = span * thread;
  moving = false;
  ctx.fillStyle = "#140e20";
  for (const cell of tiles) {
    if (!cell.lift) continue;
    const target = pointer ? coverage(cell, pointer) : 0;
    if (cell.hit === null) cell.hit = time;
    if (time - cell.hit > 0.078) cell.lift = max(target, cell.lift * decay);
    cell.turn +=
      (cell.lift - cell.turn) * (cell.lift > cell.turn ? rise : settle);
    if (cell.turn < 0.012 && cell.lift < 0.018) {
      cell.lift = cell.turn = 0;
      continue;
    }
    if (abs(cell.turn - target) > 0.002 || cell.lift > target) moving = true;
    const { x, y, turn } = cell;
    const angle = PI * turn * cell.bend;
    const fold = cos(angle);
    cell.back = fold < 0;
    cell.height = max(1 / thread, span * abs(fold));
    ctx.globalAlpha = turn * (0.17 + 0.46 * sin(angle));
    ctx.fillRect(x, y, span, span);
  }
  // Batch by face so rapid swipes don't switch source textures per square.
  ctx.imageSmoothingEnabled = false;
  for (const back of [false, true]) {
    const image = back ? reverse : cloth;
    for (const cell of tiles) {
      const { x, y, height, turn } = cell;
      if (turn < 0.06 || cell.back !== back) continue;
      ctx.globalAlpha = min(1, turn * 1.6);
      ctx.drawImage(
        image,
        x * thread,
        back ? cloth.height - y * thread - size : y * thread,
        size,
        size,
        x,
        y + (span - height) / 2,
        span,
        height,
      );
    }
  }
  ctx.strokeStyle = "#fff5df";
  ctx.lineWidth = 1 / thread;
  for (const cell of tiles) {
    if (cell.turn < 0.08) continue;
    ctx.globalAlpha = cell.turn * 0.55;
    ctx.strokeRect(cell.x, cell.y, span, span);
  }
}

function coverage(cell, point) {
  // Fixed offsets give neighbouring squares different reach. No random
  // changes per frame, so resting the cursor keeps the weave still.
  const dx = abs(cell.cx - point.x) / point.radius;
  const dy = abs(cell.cy - point.y) / point.radius;
  const d = (max(dx, dy) + min(dx, dy) * 0.32) / cell.reach;
  const influence = clamp(1 - d);
  return influence * influence * (3 - 2 * influence) * cell.weight;
}

function stamp(point) {
  const { x, y, radius } = point;
  const left = max(0, floor((x - radius) / span));
  const top = max(0, floor((y - radius) / span));
  const right = min(cols, Math.ceil((x + radius) / span));
  const bottom = min(rows, Math.ceil((y + radius) / span));
  for (let row = top; row < bottom; row++) {
    for (let col = left; col < right; col++) {
      const cell = tiles[row * cols + col];
      const weight = coverage(cell, point);
      if (weight < 0.018 || weight <= cell.lift) continue;
      cell.lift = weight;
      cell.hit = null;
      if (!cell.turn) cell.turn = weight * 0.28;
    }
  }
}

function brush(event) {
  if (paused || reduced.matches || !w || !event.isPrimary) return;
  const rect = canvas.getBoundingClientRect();
  const x = ((event.clientX - rect.left) * w) / rect.width;
  const y = ((event.clientY - rect.top) * h) / rect.height;
  const radius = min(32, min(w, h) * 0.4);
  // Fill the gap between sparse input events, including fast diagonal flicks.
  if (pointer) {
    const dx = x - pointer.x,
      dy = y - pointer.y;
    const count = Math.ceil(Math.hypot(dx, dy) / (radius * 0.18));
    for (let i = 1; i < count; i++) {
      stamp({
        x: pointer.x + (dx * i) / count,
        y: pointer.y + (dy * i) / count,
        radius,
      });
    }
  }
  pointer = { x, y, radius };
  stamp(pointer);
  moving = true;
}
function endBrush() {
  if (pointer) moving = true;
  pointer = null;
}
function tick(now) {
  frame = requestAnimationFrame(tick);
  const delta = now - previous;
  // Track input on every display refresh. Idle water and stars need only 10fps.
  if (!moving && delta < (flock ? 30 : 95)) return;
  time += min(delta, 120) / 1000;
  previous = now;
  draw(delta);
}
function sync() {
  cancelAnimationFrame(frame);
  button.hidden = reduced.matches;
  if (reduced.matches || paused || !visible || document.hidden) {
    endBrush();
    moving = false;
    if (tiles) {
      for (const cell of tiles) cell.lift = cell.turn = 0;
    }
    draw();
  }
  if (!button.hidden && !paused && visible && !document.hidden) {
    previous = performance.now();
    frame = requestAnimationFrame(tick);
  }
}
if (ctx) {
  new ResizeObserver(() => {
    const width = panel.clientWidth,
      height = panel.clientHeight;
    if (!width || !height) return;
    const stitch = max(3, max(width, height) / 205);
    w = round(width / stitch);
    h = round(height / stitch);
    thread = min(8, max(4, round(stitch * devicePixelRatio)));
    canvas.width = cloth.width = w * thread;
    canvas.height = cloth.height = h * thread;
    paintLandscape();
    draw();
  }).observe(panel);
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    sync();
  }).observe(panel);
  canvas.addEventListener("pointermove", brush);
  canvas.addEventListener("pointerdown", brush);
  canvas.addEventListener("pointerleave", endBrush);
  canvas.addEventListener("pointercancel", endBrush);
  canvas.addEventListener("pointerup", (event) => {
    if (event.pointerType !== "mouse") endBrush();
  });
  button.addEventListener("click", () => {
    paused = !paused;
    button.classList.toggle("paused", paused);
    button.setAttribute(
      "aria-label",
      paused ? "Play animation" : "Pause animation",
    );
    sync();
  });
  reduced.addEventListener("change", sync);
  document.addEventListener("visibilitychange", sync);
}
