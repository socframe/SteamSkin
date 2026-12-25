// Копирование в один клик: SteamID64 и ссылка на профиль. Страницу и данные Steam плагин не меняет.
const CONFIG = { id: true, link: true, linkKind: "как в адресной строке", ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };

const steamId = () => {
  let id = window.g_rgProfileData && String(window.g_rgProfileData.steamid || "");
  if (!/^7656119\d{10}$/.test(id || "")) id = (/\/profiles\/(7656119\d{10})/.exec(location.pathname) || [])[1];
  if (!id) id = (/"steamid"\s*:\s*"(7656119\d{10})"/.exec(document.documentElement.innerHTML) || [])[1];
  return id || "";
};

const copy = async (text) => {
  try { await navigator.clipboard.writeText(text); return true; } catch {}
  const t = document.createElement("textarea");
  t.value = text; t.style.cssText = "position:fixed;left:-999px;top:0;opacity:0";
  document.body.append(t); t.select();
  let ok = false; try { ok = document.execCommand("copy"); } catch {}
  t.remove(); return ok;
};

const make = (label, getText) => {
  const a = document.createElement("a");
  a.className = "btn_profile_action btn_medium steamskin-copy-btn"; a.href = "#"; a.setAttribute("role", "button");
  const s = document.createElement("span"); s.textContent = label; a.append(s);
  a.addEventListener("click", async (e) => {
    e.preventDefault();
    const text = getText();
    const ok = text ? await copy(text) : false;
    s.textContent = ok ? "Скопировано ✓" : "Не получилось";
    setTimeout(() => { s.textContent = label; }, 1500);
  });
  return a;
};

const mount = () => {
  if (document.getElementById("steamskin-copy")) return true;
  const host = document.querySelector(".profile_header_actions") || document.querySelector(".profile_header_centered_persona") || document.querySelector(".profile_header");
  if (!host) return false;
  const box = document.createElement("div");
  box.id = "steamskin-copy"; box.style.cssText = "display:inline-flex;gap:6px;margin:6px 6px 0 0;flex-wrap:wrap;vertical-align:middle";
  if (CONFIG.id !== false) box.append(make("Скопировать ID", steamId));
  if (CONFIG.link !== false) box.append(make("Скопировать ссылку", () => {
    const id = steamId();
    if (CONFIG.linkKind === "всегда по номеру (profiles)" && id) return "https://steamcommunity.com/profiles/" + id;
    return location.origin + location.pathname.replace(/\/+$/, "");
  }));
  if (!box.children.length) return true;
  host.append(box);
  return true;
};

if (!mount()) {
  // Шапка профиля может дорисоваться позже: ждём её не дольше десяти секунд.
  const stop = Date.now() + 10000;
  const timer = setInterval(() => { if (mount() || Date.now() > stop) clearInterval(timer); }, 300);
}
