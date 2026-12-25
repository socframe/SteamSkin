// Сезонные частицы: прозрачный слой поверх страницы, кнопки под ним нажимаются как обычно.
// После смены настроек обновите страницу (F5).
const CONFIG = { season: "авто", density: 40, size: 100, speed: 100, drifts: true, driftHeight: 40, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const num = (v, lo, hi, d) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : d; };
const DENSITY = num(CONFIG.density, 5, 100, 40) / 100;
const SIZE = num(CONFIG.size, 50, 200, 100) / 100;
const SPEED = num(CONFIG.speed, 30, 200, 100) / 100;
const MAXH = num(CONFIG.driftHeight, 10, 120, 40);
const NAMES = { зима: "winter", весна: "spring", лето: "summer", осень: "autumn" };
const byDate = () => { const m = new Date().getMonth(); return m === 11 || m < 2 ? "winter" : m < 5 ? "spring" : m < 8 ? "summer" : "autumn"; };
const SEASON = NAMES[CONFIG.season] || byDate();

if (!document.getElementById("steamskin-seasons")) {
  const canvas = document.createElement("canvas");
  canvas.id = "steamskin-seasons";
  canvas.style.cssText = "position:fixed;left:0;top:0;width:100vw;height:100vh;pointer-events:none;z-index:2147483645";
  (document.body || document.documentElement).append(canvas);
  const ctx = canvas.getContext("2d");
  const COL = 6; // ширина столбика сугроба
  let W = innerWidth, H = innerHeight, heights = [], parts = [], last = performance.now(), t0 = last;

  const target = () => Math.round(Math.min(260, (W * H) / 9000) * DENSITY * (SEASON === "summer" ? 0.5 : 1));
  const R = (a, b) => a + Math.random() * (b - a);
  const pick = (a) => a[Math.floor(Math.random() * a.length)];
  const LEAF = ["#e8731a", "#d9541e", "#f0a030", "#b8431a", "#c98a1c"];
  const PETAL = ["#ffb7c5", "#ffa3b8", "#ffc9d6", "#ff9db4"];

  const spawn = (anywhere) => {
    const p = { x: R(0, W), y: anywhere ? R(-20, H) : R(-30, -5), ph: R(0, 6.28), rot: R(0, 6.28), vr: R(-2, 2), w: R(0.6, 1.4) };
    if (SEASON === "winter") Object.assign(p, { r: R(1.4, 4) * SIZE, vy: R(35, 85), sway: R(8, 24), fz: R(0.6, 1.6) });
    else if (SEASON === "spring") Object.assign(p, { r: R(4, 7) * SIZE, vy: R(28, 60), sway: R(25, 60), fz: R(0.5, 1.2), c: pick(PETAL) });
    else if (SEASON === "autumn") Object.assign(p, { r: R(6, 11) * SIZE, vy: R(40, 85), sway: R(30, 70), fz: R(0.5, 1.1), c: pick(LEAF) });
    else Object.assign(p, { y: R(H * 0.3, H), r: R(2, 3.6) * SIZE, vx: R(-14, 14), vy: R(-12, 8), fz: R(0.5, 1.6), c: Math.random() < 0.8 ? "255,235,110" : "170,255,140" });
    return p;
  };

  const fit = () => {
    const k = window.devicePixelRatio || 1;
    W = innerWidth; H = innerHeight;
    canvas.width = Math.round(W * k); canvas.height = Math.round(H * k);
    ctx.setTransform(k, 0, 0, k, 0, 0);
    heights = new Array(Math.ceil(W / COL) + 2).fill(0);
  };
  fit(); addEventListener("resize", fit);

  const land = (x, r) => {
    const i = Math.min(heights.length - 1, Math.max(0, Math.floor(x / COL)));
    heights[i] = Math.min(MAXH, heights[i] + r * 3);
    // сугроб оседает вширь: высокий столбик делится с низкими соседями
    for (const j of [i - 1, i + 1]) if (heights[j] !== undefined && heights[j] < heights[i] - 1.5) { heights[j] += 1.2; heights[i] -= 1.2; }
  };

  const petal = (p, s) => { ctx.beginPath(); ctx.moveTo(0, -s); ctx.bezierCurveTo(s * 0.9, -s * 0.5, s * 0.7, s * 0.7, 0, s); ctx.bezierCurveTo(-s * 0.7, s * 0.7, -s * 0.9, -s * 0.5, 0, -s); ctx.fill(); };
  const leaf = (p, s) => {
    ctx.beginPath(); ctx.moveTo(0, -s); ctx.bezierCurveTo(s * 0.9, -s * 0.4, s * 0.8, s * 0.6, 0, s); ctx.bezierCurveTo(-s * 0.8, s * 0.6, -s * 0.9, -s * 0.4, 0, -s); ctx.fill();
    ctx.strokeStyle = "rgba(90,30,0,.45)"; ctx.lineWidth = 0.8; ctx.beginPath(); ctx.moveTo(0, -s); ctx.lineTo(0, s * 1.2); ctx.stroke();
  };

  const drawDrifts = () => {
    if (!heights.some((h) => h > 0.5)) return;
    ctx.beginPath(); ctx.moveTo(0, H);
    // сглаживаем соседние столбики, чтобы сугроб выглядел мягким, а не зубчатым
    const sm = (i) => { let a = 0, n = 0; for (let j = i - 3; j <= i + 3; j++) if (heights[j] !== undefined) { a += heights[j]; n++; } return a / n; };
    for (let i = 0; i < heights.length; i++) ctx.lineTo(i * COL, H - sm(i));
    ctx.lineTo(heights.length * COL, H); ctx.closePath();
    const g = ctx.createLinearGradient(0, H - MAXH, 0, H);
    g.addColorStop(0, "rgba(255,255,255,.96)"); g.addColorStop(1, "rgba(205,225,245,.96)");
    ctx.fillStyle = g; ctx.fill();
  };

  const frame = (now) => {
    requestAnimationFrame(frame);
    if (document.hidden) { last = now; return; }
    const dt = Math.min(0.05, (now - last) / 1000) * SPEED; last = now;
    const t = (now - t0) / 1000;
    ctx.clearRect(0, 0, W, H);
    while (parts.length < target()) parts.push(spawn(parts.length < 3 || SEASON === "summer" || t < 0.1));
    if (parts.length > target() + 5) parts.length = target();
    for (let i = 0; i < parts.length; i++) {
      const p = parts[i];
      if (SEASON === "summer") {
        p.x += (p.vx + Math.sin(t * p.fz + p.ph) * 14) * dt; p.y += (p.vy + Math.cos(t * p.fz * 1.3 + p.ph) * 10) * dt;
        if (p.x < -20) p.x = W + 10; if (p.x > W + 20) p.x = -10; if (p.y < H * 0.2 || p.y > H + 10) p.y = R(H * 0.5, H);
        const a = 0.25 + 0.75 * Math.max(0, Math.sin(t * p.fz * 2 + p.ph));
        const g = ctx.createRadialGradient(p.x, p.y, 0, p.x, p.y, p.r * 4);
        g.addColorStop(0, `rgba(${p.c},${a})`); g.addColorStop(1, `rgba(${p.c},0)`);
        ctx.fillStyle = g; ctx.fillRect(p.x - p.r * 4, p.y - p.r * 4, p.r * 8, p.r * 8);
        continue;
      }
      p.y += p.vy * dt; p.x += Math.sin(t * p.fz + p.ph) * p.sway * dt; p.rot += p.vr * dt;
      const floor = SEASON === "winter" && CONFIG.drifts !== false ? H - (heights[Math.floor(p.x / COL)] || 0) : H + 20;
      if (p.y >= floor) {
        if (SEASON === "winter" && CONFIG.drifts !== false) land(p.x, p.r);
        parts[i] = spawn(false); continue;
      }
      if (p.x < -30) p.x = W + 20; else if (p.x > W + 30) p.x = -20;
      if (SEASON === "winter") { ctx.fillStyle = "rgba(255,255,255,.9)"; ctx.beginPath(); ctx.arc(p.x, p.y, p.r, 0, 6.2832); ctx.fill(); continue; }
      ctx.save(); ctx.translate(p.x, p.y); ctx.rotate(p.rot); ctx.scale(1, 0.35 + 0.65 * Math.abs(Math.cos(t * p.fz + p.ph)));
      ctx.fillStyle = p.c; ctx.globalAlpha = 0.92;
      if (SEASON === "spring") petal(p, p.r); else leaf(p, p.r);
      ctx.restore();
    }
    ctx.globalAlpha = 1;
    if (SEASON === "winter" && CONFIG.drifts !== false) drawDrifts();
  };
  requestAnimationFrame(frame);
}
