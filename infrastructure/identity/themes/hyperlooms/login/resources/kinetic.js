// A ribbon of projected strands. Geometry changes on its own, even without a pointer.
const panel = document.querySelector(".sculpture");
const canvas = panel.querySelector("canvas");
const ctx = canvas.getContext("2d");
const toggle = panel.querySelector("button");
const bloom = panel.dataset.shape === "bloom";
const reduced = matchMedia("(prefers-reduced-motion: reduce)");
const narrow = matchMedia("(max-width: 900px)");
const { PI, sin, cos } = Math;
const turn = 2 * PI;
const segments = 192;
const points = Array.from({ length: segments }, (_, i) => {
  const u = (i * turn) / segments;
  return { u, c: cos(u), s: sin(u), c2: cos(2 * u), s2: sin(2 * u) };
});
let width, height, size, strands;
let clock = 0,
  last = 0,
  frame = 0;
let x = 0,
  y = 0,
  targetX = 0,
  targetY = 0;
let paused = false,
  visible = false;

// Project a closed curve and a rotating ribbon section into a reusable basis.
// Each strand then needs only a linear combination per vertex.
function project(t) {
  const tilt = (bloom ? 0.43 : 0.28) + 0.19 * sin(0.35 * t) + y * 0.28;
  const yaw = 0.27 * cos(0.31 * t) + x * 0.35;
  const ca = cos(tilt),
    sa = sin(tilt),
    cb = cos(yaw),
    sb = sin(yaw);
  for (const p of points) {
    const { u, c, s, c2, s2 } = p;
    const twist = 3 * u + 0.38 * t;
    const a = cos(twist),
      b = sin(twist);
    const pulse = cos(3 * u - 0.49 * t);
    const radius = 0.62 + 0.065 * pulse;
    const spread = 0.26 + 0.055 * sin(2 * u + 0.67 * t);
    const cx = bloom ? radius * c : 0.335 * c + 0.39 * c2;
    const cy = bloom ? radius * s : 0.335 * s - 0.39 * s2;
    const cz = bloom ? 0.22 * sin(3 * u + 0.24 * t) : 0.32 * sin(3 * u);
    const nx = bloom ? c : c2;
    const ny = bloom ? s : -s2;
    const dx = nx * cb,
      dy = ny * ca + nx * sa * sb;
    p.x = cx * cb + cz * sb;
    p.y = cy * ca + (cx * sb - cz * cb) * sa;
    p.ax = spread * (dx * a + sb * b);
    p.ay = spread * (dy * a - sa * cb * b);
    p.bx = 0.115 * (sb * a - dx * b);
    p.by = 0.115 * (-sa * cb * a - dy * b);
  }
}

function draw() {
  ctx.clearRect(0, 0, width, height);
  const t = clock;
  ctx.save();
  ctx.translate(width * 0.5, height * (narrow.matches ? 0.51 : 0.48));
  ctx.scale(size, size);
  ctx.lineWidth = 0.75 / size;
  ctx.strokeStyle = "#ffcca338";
  ctx.beginPath();
  ctx.arc(0, 0, 0.98, 0, turn);
  ctx.stroke();
  for (let i = 0; i < 72; i++) {
    const a = (turn * i) / 72;
    const r = i % 6 === 0 ? 1.01 : 0.991;
    ctx.beginPath();
    ctx.moveTo(cos(a) * 0.98, sin(a) * 0.98);
    ctx.lineTo(cos(a) * r, sin(a) * r);
    ctx.stroke();
  }
  ctx.rotate((bloom ? -0.21 : -0.6) + 0.11 * t + 0.17 * x);
  ctx.fillStyle = "#ffb781";
  ctx.beginPath();
  ctx.arc(0.98, 0, 2.5 / size, 0, turn);
  ctx.fill();
  project(t);
  const gradient = ctx.createLinearGradient(-0.73, -0.58, 0.69, 0.63);
  const sweep = 0.48 + 0.24 * sin(t * 0.43);
  gradient.addColorStop(0, "#ff7848");
  gradient.addColorStop(sweep - 0.22, bloom ? "#ff7960" : "#ffa046");
  gradient.addColorStop(sweep, "#fff5da");
  gradient.addColorStop(sweep + 0.16, bloom ? "#ff8552" : "#ff6427");
  gradient.addColorStop(1, bloom ? "#bc84ff" : "#ffb76d");
  ctx.strokeStyle = gradient;
  ctx.globalCompositeOperation = "lighter";
  for (let j = 0; j < strands; j++) {
    const v = (turn * j) / strands;
    const a = cos(v),
      b = sin(v);
    ctx.lineWidth = (j % 12 === 0 ? 1.1 : 0.65) / size;
    ctx.globalAlpha =
      0.14 +
      0.2 * (0.5 + 0.5 * sin(2 * v + t * 0.55)) +
      (j % 12 === 0 ? 0.3 : 0);
    ctx.beginPath();
    for (const p of points)
      ctx.lineTo(p.x + p.ax * a + p.bx * b, p.y + p.ay * a + p.by * b);
    ctx.closePath();
    ctx.stroke();
    if (j % 6 === 0) {
      const p = points[Math.floor(((j * 0.618 + t * 0.086) % 1) * segments)];
      ctx.fillStyle = "#fff4dc";
      ctx.globalAlpha = 0.92;
      ctx.beginPath();
      ctx.arc(
        p.x + p.ax * a + p.bx * b,
        p.y + p.ay * a + p.by * b,
        1.5 / size,
        0,
        turn,
      );
      ctx.fill();
    }
  }
  ctx.restore();
}

function tick(now) {
  frame = requestAnimationFrame(tick);
  const dt = now - last;
  if (dt < 1000 / 25) return;
  clock += Math.min(dt, 80) / 1000;
  last = now;
  x += (targetX - x) * 0.12;
  y += (targetY - y) * 0.12;
  draw();
}
function sync() {
  cancelAnimationFrame(frame);
  toggle.hidden = reduced.matches || !ctx;
  if (!toggle.hidden && !paused && visible && !document.hidden) {
    last = performance.now();
    frame = requestAnimationFrame(tick);
  }
}
if (ctx) {
  const resize = new ResizeObserver(() => {
    width = panel.clientWidth;
    height = panel.clientHeight;
    if (!width || !height) return;
    const ratio = Math.min(
      devicePixelRatio,
      1.6,
      1240 / Math.max(width, height),
    );
    canvas.width = Math.round(width * ratio);
    canvas.height = Math.round(height * ratio);
    ctx.setTransform(ratio, 0, 0, ratio, 0, 0);
    strands = narrow.matches ? 66 : 108;
    size = narrow.matches
      ? Math.min(width * 0.44, (height - 130) * 0.48)
      : Math.min(width, Math.max(height * 0.8, height - 74)) * 0.46;
    draw();
  });
  resize.observe(panel);
  new IntersectionObserver(([entry]) => {
    visible = entry.isIntersecting;
    sync();
  }).observe(panel);
  panel.addEventListener("pointermove", (event) => {
    if (event.pointerType !== "mouse" || paused || reduced.matches) return;
    const rect = panel.getBoundingClientRect();
    targetX = (2 * (event.clientX - rect.left)) / width - 1;
    targetY = (2 * (event.clientY - rect.top)) / height - 1;
  });
  panel.addEventListener("pointerleave", () => {
    targetX = targetY = 0;
  });
  toggle.addEventListener("click", () => {
    paused = !paused;
    toggle.classList.toggle("paused", paused);
    toggle.setAttribute(
      "aria-label",
      paused ? "Play animation" : "Pause animation",
    );
    sync();
  });
  reduced.addEventListener("change", sync);
  document.addEventListener("visibilitychange", sync);
}
