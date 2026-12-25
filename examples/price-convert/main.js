// Пересчёт цен в магазине по курсу из настроек. Работает только у вас на экране.
const CONFIG = { rate: 0.011, unit: "$", unitPos: "до числа", decimals: 2, mode: "рядом с ценой", ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };

if (CONFIG.rate > 0) {
  // Классы, в которых магазин показывает цены. Берём только самые вложенные элементы.
  const SELECTOR = [".discount_final_price", ".discount_original_price", ".game_purchase_price", ".price",
    ".search_price", ".match_price", ".tab_item_discount .discount_final_price", ".game_area_dlc_price",
    ".wishlist_row .price", ".cart_item_price"].join(",");

  // Из текста цены достаём число. Понимает "1 299 руб.", "$19.99", "1.299,00€", "19,99€".
  const parse = (text) => {
    const m = text.replace(/ /g, " ").match(/\d[\d .,]*\d|\d/);
    if (!m) return null;
    let n = m[0].replace(/ /g, "");
    const lastDot = n.lastIndexOf("."), lastComma = n.lastIndexOf(",");
    if (lastDot >= 0 && lastComma >= 0) {
      const dec = Math.max(lastDot, lastComma);
      n = n.slice(0, dec).replace(/[.,]/g, "") + "." + n.slice(dec + 1);
    } else if (lastDot >= 0 || lastComma >= 0) {
      const at = Math.max(lastDot, lastComma), tail = n.length - at - 1;
      n = tail <= 2 ? n.slice(0, at).replace(/[.,]/g, "") + "." + n.slice(at + 1) : n.replace(/[.,]/g, "");
    }
    const v = Number(n);
    return Number.isFinite(v) ? v : null;
  };
  const format = (v) => {
    const s = (v * CONFIG.rate).toFixed(CONFIG.decimals);
    return CONFIG.unitPos === "после числа" ? s + " " + CONFIG.unit : CONFIG.unit + s;
  };

  const convert = (el) => {
    if (el.dataset.steamskinConv || el.querySelector(SELECTOR)) return;
    const original = el.textContent.trim();
    const v = parse(original);
    if (v === null || v === 0) return; // "Бесплатно" и подобное
    el.dataset.steamskinConv = "1";
    if (CONFIG.mode === "вместо цены") {
      el.title = original;
      el.textContent = "≈ " + format(v);
    } else {
      const span = document.createElement("span");
      span.className = "steamskin-conv";
      span.style.cssText = "margin-left:6px;font-size:.85em;opacity:.8;white-space:nowrap";
      span.textContent = "≈ " + format(v);
      el.appendChild(span);
    }
  };
  const run = () => document.querySelectorAll(SELECTOR).forEach(convert);
  run();
  let t = 0;
  new MutationObserver(() => { clearTimeout(t); t = setTimeout(run, 150); }).observe(document.documentElement, { childList: true, subtree: true });
}
