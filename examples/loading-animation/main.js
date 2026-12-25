// Анимация загрузки: заменяет картинки-индикаторы Steam анимированным SVG и рисует полосу сверху при переходах.
// Названия индикаторов Steam могут меняться, поэтому плагин заменяет только то, что узнаёт по имени.
const CONFIG = { style: "кольцо", color: "#4cb4ff", size: 32, bar: true, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const color = /^#[0-9a-fA-F]{6}$/.test(String(CONFIG.color).trim()) ? String(CONFIG.color).trim() : "#4cb4ff";
const size = Math.min(96, Math.max(16, Number(CONFIG.size) || 32));
const STYLE = ["кольцо", "точки", "волна", "пульс"].includes(CONFIG.style) ? CONFIG.style : "кольцо";

const SVG = {
  "кольцо": `<circle cx="20" cy="20" r="15" fill="none" stroke="${color}" stroke-opacity=".2" stroke-width="4"/><path d="M20 5a15 15 0 0 1 15 15" fill="none" stroke="${color}" stroke-width="4" stroke-linecap="round"><animateTransform attributeName="transform" type="rotate" from="0 20 20" to="360 20 20" dur=".9s" repeatCount="indefinite"/></path>`,
  "точки": [8, 20, 32].map((x, i) => `<circle cx="${x}" cy="20" r="4" fill="${color}"><animate attributeName="opacity" values=".2;1;.2" dur="1s" begin="${i * 0.18}s" repeatCount="indefinite"/><animate attributeName="r" values="3;5;3" dur="1s" begin="${i * 0.18}s" repeatCount="indefinite"/></circle>`).join(""),
  "волна": [7, 14, 21, 28, 35].map((x, i) => `<rect x="${x - 2}" y="10" width="4" height="20" rx="2" fill="${color}"><animate attributeName="height" values="8;24;8" dur=".9s" begin="${i * 0.1}s" repeatCount="indefinite"/><animate attributeName="y" values="16;8;16" dur=".9s" begin="${i * 0.1}s" repeatCount="indefinite"/></rect>`).join(""),
  "пульс": `<circle cx="20" cy="20" r="6" fill="${color}"/><circle cx="20" cy="20" r="6" fill="none" stroke="${color}" stroke-width="3"><animate attributeName="r" values="6;18" dur="1.1s" repeatCount="indefinite"/><animate attributeName="opacity" values="1;0" dur="1.1s" repeatCount="indefinite"/></circle>`,
};
const url = 'url("data:image/svg+xml,' + encodeURIComponent(`<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 40 40">${SVG[STYLE]}</svg>`) + '")';

const css = `
img[src*="throbber"], img[src*="loading" i], img.throbber, img.loadingthrobber { content: ${url} !important; width: ${size}px !important; height: ${size}px !important; object-fit: contain; }
.throbber, .loadingthrobber, .ajaxthrobber, #loading_indicator, .LoadingWrapper .Throbber { background: ${url} center / contain no-repeat !important; width: ${size}px !important; height: ${size}px !important; border: 0 !important; }
#steamskin-loadbar { position: fixed; left: 0; top: 0; height: 3px; width: 100%; z-index: 2147483646; pointer-events: none; opacity: 0; transition: opacity .2s; overflow: hidden; }
#steamskin-loadbar.on { opacity: 1; }
#steamskin-loadbar::before { content: ""; position: absolute; top: 0; bottom: 0; width: 40%; background: linear-gradient(90deg, transparent, ${color}, transparent); animation: steamskin-bar 1s ease-in-out infinite; }
@keyframes steamskin-bar { from { left: -40%; } to { left: 100%; } }
@media (prefers-reduced-motion: reduce) { #steamskin-loadbar::before { animation-duration: 3s; } }`;
let st = document.getElementById("steamskin-loading-style");
if (!st) { st = document.createElement("style"); st.id = "steamskin-loading-style"; (document.head || document.documentElement).append(st); }
st.textContent = css;

if (CONFIG.bar !== false && !document.getElementById("steamskin-loadbar")) {
  const bar = document.createElement("div"); bar.id = "steamskin-loadbar"; bar.setAttribute("aria-hidden", "true");
  document.documentElement.append(bar);
  const on = () => bar.classList.add("on"), off = () => bar.classList.remove("on");
  // Полоса показывается с клика по внутренней ссылке и до появления новой страницы.
  document.addEventListener("click", (e) => {
    const a = e.target && e.target.closest ? e.target.closest("a[href]") : null;
    if (!a || e.defaultPrevented || e.button !== 0 || e.ctrlKey || e.metaKey || e.shiftKey || (a.target && a.target !== "_self")) return;
    let u; try { u = new URL(a.href, location.href); } catch { return; }
    if (!/^https?:$/.test(u.protocol) || u.origin !== location.origin || (u.pathname === location.pathname && u.search === location.search)) return;
    on(); setTimeout(off, 15000);
  }, true);
  window.addEventListener("pageshow", off);
  window.addEventListener("beforeunload", on);
  if (document.readyState !== "complete") { on(); window.addEventListener("load", off, { once: true }); }
}
