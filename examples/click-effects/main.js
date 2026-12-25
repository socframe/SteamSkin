// Эффекты кликов: рисуем частицы на прозрачном слое поверх страницы. Страницу и её кнопки слой не трогает.
// После смены настроек обновите страницу (F5).
const CONFIG = { effect: "искры", color: "", count: 14, size: 6, trail: false, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const num = (v, lo, hi, d) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : d; };
const COUNT = Math.round(num(CONFIG.count, 4, 40, 14));
const SIZE = num(CONFIG.size, 3, 16, 6);
const FIXED = /^#[0-9a-fA-F]{6}$/.test(String(CONFIG.color).trim()) ? String(CONFIG.color).trim() : "";
const EFFECT = ["искры", "кольца", "сердечки", "звёзды", "конфетти"].includes(CONFIG.effect) ? CONFIG.effect : "искры";

if (!document.getElementById("steamskin-fx")) {
  const canvas = document.createElement("canvas");
  canvas.id = "steamskin-fx";
  canvas.style.cssText = "position:fixed;left:0;top:0;width:100vw;height:100vh;pointer-events:none;z-index:2147483646";
  (document.body || document.documentElement).append(canvas);
  const ctx = canvas.getContext("2d");
  let parts = [], running = false, last = 0, hue = 0;

  const fit = () => {
    const k = window.devicePixelRatio || 1;
    canvas.width = Math.round(innerWidth * k); canvas.height = Math.round(innerHeight * k);
    ctx.setTransform(k, 0, 0, k, 0, 0);
  };
  fit(); addEventListener("resize", fit);

  const pick = () => FIXED || `hsl(${(hue = (hue + 37) % 360)},90%,62%)`;
  const heart = (s) => { ctx.beginPath(); ctx.moveTo(0, s * 0.35); ctx.bezierCurveTo(-s, -s * 0.3, -s * 0.5, -s, 0, -s * 0.4); ctx.bezierCurveTo(s * 0.5, -s, s, -s * 0.3, 0, s * 0.35); ctx.fill(); };
  const star = (s) => { ctx.beginPath(); for (let i = 0; i < 10; i++) { const r = i % 2 ? s * 0.45 : s, a = (Math.PI / 5) * i - Math.PI / 2; ctx.lineTo(Math.cos(a) * r, Math.sin(a) * r); } ctx.closePath(); ctx.fill(); };

  const burst = (x, y) => {
    if (EFFECT === "кольца") {
      for (let i = 0; i < 3; i++) parts.push({ x, y, vx: 0, vy: 0, life: 0, max: 0.5 + i * 0.12, ring: true, r0: SIZE * (1 + i), c: pick(), delay: i * 0.08 });
      start();
      return;
    }
    for (let i = 0; i < COUNT; i++) {
      const a = Math.random() * Math.PI * 2, v = 60 + Math.random() * 190;
      parts.push({ x, y, vx: Math.cos(a) * v, vy: Math.sin(a) * v - (EFFECT === "сердечки" ? 70 : 0), g: EFFECT === "конфетти" ? 380 : EFFECT === "сердечки" ? -30 : 120,
        life: 0, max: 0.55 + Math.random() * 0.55, s: SIZE * (0.6 + Math.random() * 0.8), rot: Math.random() * 6, vr: (Math.random() - 0.5) * 10, c: pick() });
    }
    start();
  };

  const frame = (t) => {
    const dt = Math.min(0.05, (t - last) / 1000 || 0.016); last = t;
    ctx.clearRect(0, 0, innerWidth, innerHeight);
    parts = parts.filter((p) => p.life < p.max);
    for (const p of parts) {
      if (p.delay > 0) { p.delay -= dt; continue; }
      p.life += dt;
      const k = 1 - p.life / p.max;
      ctx.globalAlpha = Math.max(0, k);
      ctx.fillStyle = ctx.strokeStyle = p.c;
      if (p.ring) {
        ctx.lineWidth = 2; ctx.beginPath(); ctx.arc(p.x, p.y, p.r0 + (1 - k) * SIZE * 7, 0, Math.PI * 2); ctx.stroke(); continue;
      }
      p.vy += (p.g || 0) * dt; p.x += p.vx * dt; p.y += p.vy * dt; p.rot += p.vr * dt; p.vx *= 0.985;
      ctx.save(); ctx.translate(p.x, p.y); ctx.rotate(p.rot);
      if (EFFECT === "сердечки") heart(p.s * 1.3);
      else if (EFFECT === "звёзды") star(p.s * 1.2);
      else if (EFFECT === "конфетти") ctx.fillRect(-p.s / 2, -p.s / 4, p.s, p.s / 2);
      else { ctx.beginPath(); ctx.arc(0, 0, p.s / 2.2, 0, Math.PI * 2); ctx.fill(); }
      ctx.restore();
    }
    ctx.globalAlpha = 1;
    if (parts.length) requestAnimationFrame(frame); else { running = false; ctx.clearRect(0, 0, innerWidth, innerHeight); }
  };
  const start = () => { if (!running) { running = true; last = performance.now(); requestAnimationFrame(frame); } };

  addEventListener("pointerdown", (e) => { if (e.isPrimary !== false) burst(e.clientX, e.clientY); }, true);

  if (CONFIG.trail === true) {
    let lastT = 0;
    addEventListener("pointermove", (e) => {
      const now = performance.now(); if (now - lastT < 45) return; lastT = now;
      parts.push({ x: e.clientX, y: e.clientY, vx: (Math.random() - 0.5) * 30, vy: (Math.random() - 0.5) * 30, g: 0, life: 0, max: 0.45, s: SIZE * 0.55, rot: 0, vr: 0, c: pick() });
      start();
    }, true);
  }
}
