// Визуальные часы: меняет только то, что показано у вас на экране.
// Реальное время в играх не меняется, на серверы Steam ничего не отправляется,
// другие пользователи видят настоящие цифры.
// Числа задаются в лаунчере: вкладка «Плагины» → шестерёнка рядом с плагином.
// После сохранения обновите страницу Steam (F5).
const CONFIG = { multiplier: 1, addHours: 500, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };

const me = window.g_steamID;
const data = window.g_rgProfileData;
// Работаем только на вашем собственном профиле.
const own = !!me && ((data && data.steamid === me) || (window.g_strProfileURL && location.href.startsWith(window.g_strProfileURL)));
if (!own) return;

const NUM = /(\d[\d\s .,]*\d|\d)(\s*)(hrs?|hours?|ч\.?|час(?:а|ов)?)(?![A-Za-zЀ-ӿ])/gi;
const RECENT = /2\s*weeks|two weeks|2\s*нед|двух недель|2 недел/i; // часы за две недели не трогаем
const NBSP = " ";

function parse(raw) {
  const s = raw.replace(/[\s ]/g, "");
  const dot = s.lastIndexOf("."), comma = s.lastIndexOf(",");
  let decimalAt = -1, decimalChar = "";
  if (dot >= 0 && comma >= 0) { decimalAt = Math.max(dot, comma); decimalChar = dot > comma ? "." : ","; }
  else if (dot >= 0) { decimalAt = dot; decimalChar = "."; }
  else if (comma >= 0 && s.length - comma - 1 !== 3) { decimalAt = comma; decimalChar = ","; }
  const intPart = (decimalAt >= 0 ? s.slice(0, decimalAt) : s).replace(/[.,]/g, "");
  const frac = decimalAt >= 0 ? s.slice(decimalAt + 1) : "";
  return { value: parseFloat(intPart + (frac ? "." + frac : "")), digits: frac.length, ru: decimalChar === "," || / /.test(raw) };
}
function format(v, digits, ru) {
  const [i, f] = v.toFixed(digits).split(".");
  const grouped = i.replace(/\B(?=(\d{3})+(?!\d))/g, ru ? NBSP : ",");
  return f ? grouped + (ru ? "," : ".") + f : grouped;
}

const last = new WeakMap();
function fix(node) {
  const text = node.nodeValue;
  if (last.get(node) === text || !NUM.test(text)) { NUM.lastIndex = 0; return; }
  NUM.lastIndex = 0;
  const parent = node.parentElement;
  if (RECENT.test(text) || (parent && RECENT.test(parent.textContent.slice(0, 200)))) return;
  const out = text.replace(NUM, (all, num, gap, unit) => {
    const p = parse(num);
    if (!isFinite(p.value)) return all;
    return format(p.value * CONFIG.multiplier + CONFIG.addHours, p.digits, p.ru) + gap + unit;
  });
  last.set(node, out);
  node.nodeValue = out;
}
function scan() {
  const walker = document.createTreeWalker(document.body, NodeFilter.SHOW_TEXT, {
    acceptNode: (n) => (/^(SCRIPT|STYLE|TEXTAREA)$/.test(n.parentElement?.tagName || "") ? NodeFilter.FILTER_REJECT : NodeFilter.FILTER_ACCEPT),
  });
  for (let n = walker.nextNode(); n; n = walker.nextNode()) fix(n);
}
let timer = 0;
new MutationObserver(() => { clearTimeout(timer); timer = setTimeout(scan, 150); })
  .observe(document.body, { childList: true, subtree: true, characterData: true });
scan();
