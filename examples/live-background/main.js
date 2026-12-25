// Живой фон: прозрачный слой поверх страницы со смешиванием «экран», поэтому текст остаётся читаемым.
// После смены настроек обновите страницу (F5).
const CONFIG = { effect: "северное сияние", intensity: 45, speed: 100, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const num = (v, lo, hi, d) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : d; };
const OPACITY = num(CONFIG.intensity, 10, 100, 45) / 100;
const SPEED = num(CONFIG.speed, 30, 200, 100) / 100;
const EFFECT = ["северное сияние", "звёздное небо", "матрица"].includes(CONFIG.effect) ? CONFIG.effect : "северное сияние";

if (!document.getElementById("steamskin-live-bg")) {
  const canvas = document.createElement("canvas");
  canvas.id = "steamskin-live-bg";
  canvas.style.cssText = `position:fixed;left:0;top:0;width:100vw;height:100vh;pointer-events:none;z-index:2147483640;mix-blend-mode:screen;opacity:${OPACITY}`;
  (document.body || document.documentElement).append(canvas);
  const ctx = canvas.getContext("2d");
  const R = (a, b) => a + Math.random() * (b - a);
  // Сияние рисуем в маленьком размере: растягивание само размывает края, и это почти не нагружает компьютер.
  const scale = EFFECT === "северное сияние" ? 0.18 : 1;
  let W, H, stars = [], shoot = null, nextShoot = 3, drops = [], blobs = [];
  const COLS = ["60,255,160", "40,200,255", "150,90,255", "255,80,200"];
  const GLYPHS = "01アイウエオカキクケコサシスセソ0123456789".split("");

  const fit = () => {
    W = Math.max(1, Math.round(innerWidth * scale)); H = Math.max(1, Math.round(innerHeight * scale));
    canvas.width = W; canvas.height = H;
    stars = Array.from({ length: Math.round(Math.min(260, innerWidth * innerHeight / 7000)) }, () => ({ x: R(0, W), y: R(0, H), r: R(0.4, 1.6), ph: R(0, 6.28), f: R(0.6, 2.2) }));
    const cw = 16; drops = Array.from({ length: Math.ceil(W / cw) }, (_, i) => ({ x: i * cw, y: R(-H, 0), v: R(60, 160) }));
    blobs = COLS.map((c, i) => ({ c, ax: R(0.1, 0.5), ay: R(0.1, 0.4), px: R(0, 6), py: R(0, 6), r: R(0.35, 0.6), y0: 0.2 + i * 0.15 }));
  };
  fit(); addEventListener("resize", fit);

  let last = performance.now(), t = 0;
  const frame = (now) => {
    requestAnimationFrame(frame);
    if (document.hidden) { last = now; return; }
    const dt = Math.min(0.05, (now - last) / 1000) * SPEED; last = now; t += dt;
    if (EFFECT === "северное сияние") {
      ctx.clearRect(0, 0, W, H);
      for (const b of blobs) {
        const x = W * (0.5 + Math.sin(t * b.ax + b.px) * 0.45), y = H * (b.y0 + Math.sin(t * b.ay + b.py) * 0.25), r = Math.max(W, H) * b.r;
        const g = ctx.createRadialGradient(x, y, 0, x, y, r);
        g.addColorStop(0, `rgba(${b.c},0.55)`); g.addColorStop(1, `rgba(${b.c},0)`);
        ctx.fillStyle = g; ctx.fillRect(0, 0, W, H);
      }
    } else if (EFFECT === "звёздное небо") {
      ctx.clearRect(0, 0, W, H);
      for (const s of stars) {
        ctx.globalAlpha = 0.25 + 0.75 * Math.abs(Math.sin(t * s.f + s.ph)); ctx.fillStyle = "#fff";
        ctx.beginPath(); ctx.arc(s.x, s.y, s.r, 0, 6.2832); ctx.fill();
      }
      ctx.globalAlpha = 1;
      nextShoot -= dt;
      if (!shoot && nextShoot <= 0) { shoot = { x: R(W * 0.3, W), y: R(0, H * 0.4), vx: -R(500, 800), vy: R(250, 420), life: 0 }; nextShoot = R(4, 9); }
      if (shoot) {
        shoot.life += dt; shoot.x += shoot.vx * dt; shoot.y += shoot.vy * dt;
        const g = ctx.createLinearGradient(shoot.x, shoot.y, shoot.x - shoot.vx * 0.12, shoot.y - shoot.vy * 0.12);
        g.addColorStop(0, "rgba(255,255,255,0.95)"); g.addColorStop(1, "rgba(255,255,255,0)");
        ctx.strokeStyle = g; ctx.lineWidth = 2; ctx.beginPath(); ctx.moveTo(shoot.x, shoot.y); ctx.lineTo(shoot.x - shoot.vx * 0.12, shoot.y - shoot.vy * 0.12); ctx.stroke();
        if (shoot.life > 1.2 || shoot.x < -50 || shoot.y > H + 50) shoot = null;
      }
    } else {
      // «матрица»: старые символы плавно гаснут, новые падают сверху
      ctx.globalCompositeOperation = "destination-out"; ctx.fillStyle = "rgba(0,0,0,0.12)"; ctx.fillRect(0, 0, W, H);
      ctx.globalCompositeOperation = "source-over"; ctx.font = "15px monospace";
      for (const d of drops) {
        ctx.fillStyle = "rgba(120,255,150,0.95)"; ctx.fillText(GLYPHS[Math.floor(Math.random() * GLYPHS.length)], d.x, d.y);
        d.y += d.v * dt; if (d.y > H + 20) { d.y = R(-60, 0); d.v = R(60, 160); }
      }
    }
  };
  requestAnimationFrame(frame);
}
