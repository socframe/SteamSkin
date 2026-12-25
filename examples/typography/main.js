// Типографика: один тег <style> с тремя правилами. Шрифт не меняется, поэтому иконки остаются на месте.
const CONFIG = { zoom: 100, spacing: 0, lineHeight: 0, smooth: true, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const num = (v, lo, hi, d) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : d; };
const zoom = num(CONFIG.zoom, 70, 160, 100), spacing = num(CONFIG.spacing, -0.5, 3, 0), lh = num(CONFIG.lineHeight, 0, 2.4, 0);
const rules = [];
if (zoom !== 100) rules.push(`body { zoom: ${zoom / 100} !important; }`);
if (spacing !== 0) rules.push(`body { letter-spacing: ${spacing}px; }`);
if (lh > 0) rules.push(`body, body p, body li, body td, body .commentthread_comment_text, body .profile_summary, body .game_description_snippet { line-height: ${lh} !important; }`);
if (CONFIG.smooth !== false) rules.push(`body { -webkit-font-smoothing: antialiased; text-rendering: optimizeLegibility; }`);
let st = document.getElementById("steamskin-typography");
if (!st) { st = document.createElement("style"); st.id = "steamskin-typography"; (document.head || document.documentElement).append(st); }
st.textContent = rules.join("\n");
