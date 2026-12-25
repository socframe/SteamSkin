// Горячие клавиши для страниц Steam. Сочетание и клавиши задаются в настройках плагина.
const CONFIG = {
  modifier: "Alt", keyProfile: "P", keyStore: "S", keyCommunity: "C", keyFriends: "F",
  keyWishlist: "W", keyInventory: "I", keySearch: "Q", keyHelp: "H",
  ...(typeof steamskin !== "undefined" ? steamskin.settings : {}),
};

const ACTIONS = [
  ["keyProfile", "Мой профиль", "https://steamcommunity.com/my/"],
  ["keyStore", "Магазин", "https://store.steampowered.com/"],
  ["keyCommunity", "Сообщество", "https://steamcommunity.com/"],
  ["keyFriends", "Друзья", "https://steamcommunity.com/my/friends/"],
  ["keyWishlist", "Список желаемого", "https://store.steampowered.com/wishlist/"],
  ["keyInventory", "Инвентарь", "https://steamcommunity.com/my/inventory/"],
  ["keySearch", "Поиск на странице", "search"],
  ["keyHelp", "Подсказка", "help"],
];

const codeOf = (k) => {
  k = String(k || "").trim().toUpperCase();
  if (/^[A-Z]$/.test(k)) return "Key" + k;
  if (/^[0-9]$/.test(k)) return "Digit" + k;
  return "";
};
const mods = { "Alt": [false, true, false], "Ctrl+Alt": [true, true, false], "Shift+Alt": [false, true, true] }[CONFIG.modifier] || [false, true, false];
const bound = ACTIONS.map(([key, title, target]) => ({ code: codeOf(CONFIG[key]), key: String(CONFIG[key] || "").toUpperCase(), title, target })).filter((a) => a.code);

const toggleHelp = () => {
  const old = document.getElementById("steamskin-hotkeys-help");
  if (old) { old.remove(); return; }
  const box = document.createElement("div");
  box.id = "steamskin-hotkeys-help";
  box.style.cssText = "position:fixed;right:16px;bottom:16px;z-index:2147483647;background:#171a21;color:#c7d5e0;border:1px solid #4cb4ff;border-radius:8px;padding:12px 16px;font:13px/1.6 sans-serif;box-shadow:0 8px 30px #000a";
  const head = document.createElement("div");
  head.style.cssText = "font-weight:700;margin-bottom:4px;color:#fff";
  head.textContent = "Горячие клавиши (" + CONFIG.modifier + " + …)";
  box.appendChild(head);
  for (const a of bound) {
    const row = document.createElement("div");
    row.textContent = a.key + " — " + a.title;
    box.appendChild(row);
  }
  box.addEventListener("click", () => box.remove());
  document.body.appendChild(box);
  setTimeout(() => box.remove(), 8000);
};

document.addEventListener("keydown", (e) => {
  if (!e.isTrusted || e.repeat) return;
  if (e.ctrlKey !== mods[0] || e.altKey !== mods[1] || e.shiftKey !== mods[2] || e.metaKey) return;
  const a = bound.find((x) => x.code === e.code);
  if (!a) return;
  e.preventDefault();
  if (a.target === "help") return toggleHelp();
  if (a.target === "search") {
    const input = document.querySelector("#store_nav_search_term, input[type=search], input[name=q], input[name=term], input[name=text]");
    if (input) { input.focus(); input.select(); }
    return;
  }
  location.href = a.target;
}, true);
