// Выполняется на странице Steam. Страница сама ничего не отправляет приложению:
// приложение спрашивает (collect) и передаёт оформление (apply).
(function (action, expected, data) {
  if (location.href !== expected) return null;
  const state = window.__steamskin || (window.__steamskin = { sig: "" });

  // Админ-функции в самой странице: метка у ников и кнопки на чужом профиле. Данные приходят от приложения только администратору.
  function adminInit(st) {
    if (st.adminReady) { st.render(); return; }
    st.adminReady = true;
    const css = document.createElement("style");
    css.id = "steamskin-admin-style";
    css.textContent = `.steamskin-modmark { display: inline-block; margin-left: .3em; vertical-align: middle; line-height: 1; font: 700 9px/1 sans-serif; color: #4cb4ff; -webkit-text-fill-color: #4cb4ff; text-shadow: 0 0 5px #4cb4ff88; cursor: default; }
#steamskin-actions { display: inline-flex; gap: 6px; margin: 6px 6px 0 0; flex-wrap: wrap; vertical-align: middle; }
.steamskin-ov { position: fixed; inset: 0; z-index: 2147483647; background: rgba(0,0,0,.6); display: flex; align-items: center; justify-content: center; font: 14px/1.4 "Motiva Sans", Arial, sans-serif; }
.steamskin-dlg { width: 340px; max-width: 90vw; background: #1b2838; color: #c6d4df; border: 1px solid #3d4f63; border-radius: 6px; padding: 20px; box-shadow: 0 10px 40px rgba(0,0,0,.6); text-align: center; }
.steamskin-dlg h3 { margin: 0 0 10px; color: #fff; font-size: 16px; font-weight: 600; }
.steamskin-dlg input { width: 100%; box-sizing: border-box; margin: 6px 0; padding: 7px 9px; background: #101822; color: #fff; border: 1px solid #3d4f63; border-radius: 3px; font: inherit; }
.steamskin-row { display: flex; gap: 10px; justify-content: center; margin-top: 14px; }
.steamskin-b { min-width: 96px; padding: 8px 16px; border-radius: 3px; border: 1px solid #c6d4df; font: 600 13px "Motiva Sans", Arial, sans-serif; cursor: pointer; transition: transform .15s; }
.steamskin-b:hover, .steamskin-b:focus-visible { transform: scale(1.1); }
.steamskin-b.yes { background: #c6d4df; color: #101822; } .steamskin-b.no { background: #101822; color: #c6d4df; }
#steamskin-toast { position: fixed; left: 50%; bottom: 28px; transform: translateX(-50%); z-index: 2147483647; padding: 10px 18px; border-radius: 4px; background: #1b2838; color: #fff; border: 1px solid #4cb4ff; font: 14px "Motiva Sans", Arial, sans-serif; }
#steamskin-toast.bad { border-color: #e0443e; }`;
    (document.head || document.documentElement).append(css);

    const toast = (text, bad) => {
      document.getElementById("steamskin-toast")?.remove();
      const t = document.createElement("div"); t.id = "steamskin-toast"; t.setAttribute("role", "status"); if (bad) t.className = "bad"; t.textContent = text;
      document.body.append(t); setTimeout(() => t.remove(), 4000);
    };
    // Окно «Да / Нет», «Да» слева. field — необязательное поле ввода (например, причина).
    const ask = (title, text, field) => new Promise((resolve) => {
      const ov = document.createElement("div"); ov.className = "steamskin-ov";
      const d = document.createElement("div"); d.className = "steamskin-dlg"; d.setAttribute("role", "dialog"); d.setAttribute("aria-modal", "true");
      const h = document.createElement("h3"); h.textContent = title; d.append(h);
      const p = document.createElement("div"); p.textContent = text; d.append(p);
      let inp = null;
      if (field) { inp = document.createElement("input"); inp.placeholder = field; inp.maxLength = 100; inp.setAttribute("aria-label", field); d.append(inp); }
      const row = document.createElement("div"); row.className = "steamskin-row";
      const yes = document.createElement("button"); yes.className = "steamskin-b yes"; yes.textContent = "Да";
      const no = document.createElement("button"); no.className = "steamskin-b no"; no.textContent = "Нет";
      row.append(yes, no); d.append(row); ov.append(d);
      const done = (v) => { document.removeEventListener("keydown", key, true); ov.remove(); resolve(v); };
      const val = () => (inp ? inp.value : true);
      const key = (e) => { if (e.key === "Escape") { e.preventDefault(); e.stopPropagation(); done(null); } else if (e.key === "Enter" && document.activeElement !== no) { e.preventDefault(); e.stopPropagation(); done(val()); } };
      yes.onclick = () => done(val()); no.onclick = () => done(null);
      ov.onclick = (e) => { if (e.target === ov) done(null); };
      document.addEventListener("keydown", key, true);
      document.body.append(ov); (inp || no).focus();
    });
    let seq = 0, waiting = null;
    const send = (cmd) => new Promise((resolve) => {
      const nonce = Date.now() + "-" + ++seq;
      waiting = { nonce, resolve };
      st.cmd = { ...cmd, nonce };
      setTimeout(() => { if (waiting && waiting.nonce === nonce) { waiting = null; resolve({ ok: false, message: "Нет ответа от SteamSkin. Лаунчер запущен?" }); } }, 15000);
    });
    window.addEventListener("steamskin-result", (e) => { const r = e.detail || {}; if (waiting && waiting.nonce === r.nonce) { const w = waiting; waiting = null; w.resolve(r); } });
    const run = async (cmd) => { toast("Отправляю…"); const r = await send(cmd); toast(r.message || (r.ok ? "Готово" : "Не получилось"), !r.ok); };

    const idOf = (v) => (/^7656119\d{10}$/.test(String(v || "")) ? String(v) : "");
    const target = () => {
      let id = idOf(window.g_rgProfileData && window.g_rgProfileData.steamid);
      if (!id) id = (/\/profiles\/(7656119\d{10})/.exec(location.pathname) || [])[1] || "";
      return id;
    };
    const btn = (label, fn) => {
      const a = document.createElement("a");
      a.className = "btn_profile_action btn_medium"; a.href = "#"; a.setAttribute("role", "button");
      const s = document.createElement("span"); s.textContent = label; a.append(s);
      a.addEventListener("click", (e) => { e.preventDefault(); fn(); });
      return a;
    };
    const buttons = () => {
      const old = document.getElementById("steamskin-actions");
      const id = target();
      if (!st.adminUi || !id || id === idOf(window.g_steamID) || !/^\/(id|profiles)\//.test(location.pathname)) { old?.remove(); return; }
      if (old) return;
      const host = document.querySelector(".profile_header_actions") || document.querySelector(".profile_header_centered_persona") || document.querySelector(".profile_header");
      if (!host) return;
      const box = document.createElement("div"); box.id = "steamskin-actions";
      box.append(btn("Выдать значок", async () => { if (await ask("Выдать значок?", "Пользователь получит значок «звезда».")) run({ action: "grant", id, badge: "star" }); }));
      box.append(btn("Снять значок", async () => { if (await ask("Снять значок?", "У этого пользователя пропадёт значок.")) run({ action: "revoke", id }); }));
      box.append(btn("Заблокировать", async () => { const v = await ask("Заблокировать?", "Он не сможет пользоваться лаунчером SteamSkin. Причина:", "Причина"); if (v !== null) run({ action: "ban", id, reason: v }); }));
      box.append(btn("Разблокировать", async () => { if (await ask("Разблокировать?", "Блокировка будет снята.")) run({ action: "unban", id }); }));
      host.append(box);
    };
    const marks = () => {
      const mods = new Set(st.mods);
      for (const el of document.querySelectorAll(".steamskin-modmark")) {
        const host = el.previousElementSibling && el.previousElementSibling.closest("[data-miniprofile]");
        if (!host || !mods.has(host.getAttribute("data-miniprofile"))) el.remove();
      }
      for (const n of mods) {
        for (const name of document.querySelectorAll(`a[data-miniprofile="${n}"] bdi`)) {
          let at = name;
          while (at.nextElementSibling && at.nextElementSibling.classList.contains("steamskin-badge")) at = at.nextElementSibling;
          if (at.nextElementSibling && at.nextElementSibling.classList.contains("steamskin-modmark")) continue;
          const m = document.createElement("span"); m.className = "steamskin-modmark"; m.textContent = "\u25C6"; m.title = "Пользуется SteamSkin";
          at.after(m);
        }
      }
    };
    let t = 0;
    st.render = () => { clearTimeout(t); t = setTimeout(() => { buttons(); marks(); }, 300); };
    new MutationObserver(st.render).observe(document.body || document.documentElement, { childList: true, subtree: true });
    st.render();
  }

  if (action === "collect") {
    const id = (v) => (typeof v === "string" && /^7656119\d{10}$/.test(v) ? v : "");
    const mini = new Set();
    for (const el of document.querySelectorAll("[data-miniprofile]")) {
      const n = el.getAttribute("data-miniprofile");
      if (/^[1-9]\d{0,9}$/.test(n) && mini.size < 100) mini.add(n);
    }
    // Команда от плагина (см. плагин «Кнопки на профиле»): забираем один раз, дальше её выполняет приложение.
    const cmd = state.cmd && typeof state.cmd === "object" ? state.cmd : null;
    state.cmd = null;
    return {
      cmd: cmd ? { action: String(cmd.action || "").slice(0, 10), id: id(cmd.id), badge: String(cmd.badge || "").slice(0, 10), reason: String(cmd.reason || "").slice(0, 100), note: String(cmd.note || "").slice(0, 150), nonce: String(cmd.nonce || "").slice(0, 40) } : null,
      profileId: id(window.g_rgProfileData && window.g_rgProfileData.steamid),
      selfId: id(window.g_steamID),
      mini: [...mini],
      sig: document.getElementById("steamskin-style") ? state.sig : "",
    };
  }

  const css = [];
  const p = data.profile;
  // Данные для плагинов: кто из людей на странице пользуется модом и вы ли администратор.
  state.adminUi = data.adminUi === true;
  state.mods = Array.isArray(data.mods) ? data.mods.filter((n) => /^[1-9]\d{0,9}$/.test(n)).slice(0, 100) : [];
  if (state.adminUi || state.mods.length) adminInit(state);
  else if (state.render) state.render();
  // Объявление администратора: тонкая плашка вверху страницы сайта, закрывается крестиком (запоминается для этого объявления).
  (() => {
    const old = document.getElementById("steamskin-announce");
    const an = data.announce;
    const okHost = location.hostname === "steamcommunity.com" || location.hostname === "store.steampowered.com";
    let closed = false;
    try { closed = !!an && localStorage.getItem("steamskin-ann-" + an.id) === "1"; } catch {}
    if (!an || !okHost || closed || typeof an.text !== "string" || !an.text) { old?.remove(); return; }
    if (old && old.dataset.id === String(an.id) && old.dataset.text === an.text) return;
    old?.remove();
    const bar = document.createElement("div");
    bar.id = "steamskin-announce"; bar.dataset.id = String(an.id); bar.dataset.text = an.text; bar.setAttribute("role", "status");
    bar.style.cssText = "position:relative;z-index:2147483000;display:flex;gap:12px;align-items:center;justify-content:center;padding:7px 40px 7px 14px;background:linear-gradient(90deg,#1b4a73,#2a6a9c);color:#fff;font:13px/1.4 'Motiva Sans',Arial,sans-serif;text-align:center;box-shadow:0 2px 8px rgba(0,0,0,.35)";
    const tag = document.createElement("b"); tag.textContent = "SteamSkin"; tag.style.cssText = "opacity:.75;font-weight:600";
    const msg = document.createElement("span"); msg.textContent = an.text;
    const x = document.createElement("button"); x.type = "button"; x.textContent = "\u00d7"; x.setAttribute("aria-label", "Закрыть объявление");
    x.style.cssText = "position:absolute;right:10px;top:50%;transform:translateY(-50%);background:none;border:0;color:#fff;font:20px/1 sans-serif;cursor:pointer;padding:2px 8px;opacity:.8";
    x.onclick = () => { try { localStorage.setItem("steamskin-ann-" + an.id, "1"); } catch {} bar.remove(); };
    const vote = (label, reason) => {
      const b = document.createElement("button"); b.type = "button"; b.textContent = label; b.setAttribute("aria-label", reason === "up" ? "Полезно" : "Не интересно");
      b.style.cssText = "background:rgba(255,255,255,.15);border:0;border-radius:4px;color:#fff;font:13px/1 sans-serif;cursor:pointer;padding:4px 8px";
      b.onclick = () => { const st = window.__steamskin; if (!st) return; st.cmd = { action: "annvote", reason, note: String(an.id), nonce: String(Date.now()) }; up.remove(); dn.remove(); msg.textContent += "  ·  спасибо за отзыв"; };
      return b;
    };
    const up = vote("\ud83d\udc4d", "up"), dn = vote("\ud83d\udc4e", "down");
    bar.append(tag, msg, up, dn, x);
    (document.body || document.documentElement).prepend(bar);
  })();
  const color = (c) => (/^#[0-9a-fA-F]{6}$/.test(c || "") ? c : "");
  const image = (u) => (/^data:image\/(png|jpeg|gif|webp);base64,[A-Za-z0-9+/=]+$/.test(u || "") ? u : "");

  for (const [n, c] of Object.entries(data.names || {})) {
    if (!/^\d+$/.test(n) || !color(c)) continue;
    const s = `[data-miniprofile="${n}"]`;
    css.push(`a${s}, a${s} bdi, ${s} .friend_block_content, .persona${s} { color: ${c} !important; }`);
  }
  const GRAD = {
    gr_aurora: "linear-gradient(90deg,#42e695,#3bb2b8,#8e6cef)",
    gr_fire: "linear-gradient(90deg,#ff512f,#f09819,#ffd200)",
    gr_ocean: "linear-gradient(90deg,#2193b0,#6dd5ed,#a1c4fd)",
    gr_candy: "linear-gradient(90deg,#ff6fd8,#ffa3c7,#a18cd1)",
    gr_gold: "linear-gradient(90deg,#bf953f,#fcf6ba,#b38728,#fbf5b7,#aa771c)",
  };
  const gradCss = (sel, g) => `${sel} { background-image: ${GRAD[g]} !important; background-clip: text !important; -webkit-background-clip: text !important; color: transparent !important; -webkit-text-fill-color: transparent !important; }`;
  for (const [n, g] of Object.entries(data.grads || {})) {
    if (!/^\d+$/.test(n) || !(g in GRAD)) continue;
    css.push(gradCss(`a[data-miniprofile="${n}"] bdi, .persona[data-miniprofile="${n}"]`, g));
  }
  // Значки рядом с именем. Подсказка при наведении рисуется над значком.
  const svg = (body) => 'url("data:image/svg+xml,' + encodeURIComponent('<svg xmlns="http://www.w3.org/2000/svg" viewBox="0 0 24 24">' + body + "</svg>") + '")';
  const ICONS = {
    clover: svg('<g fill="#ff7ab8" stroke="#d6408a" stroke-width=".7" stroke-linejoin="round"><path id="l" d="M12 11.2C8.4 9.8 6.9 6.7 8.7 4.8c1.4-1.4 2.9-.7 3.3.7.4-1.4 1.9-2.1 3.3-.7 1.8 1.9.3 5-3.3 6.4z"/><use href="#l" transform="rotate(90 12 12)"/><use href="#l" transform="rotate(180 12 12)"/><use href="#l" transform="rotate(270 12 12)"/></g><path d="M12 12.5q.6 5.5 3.6 8.5" fill="none" stroke="#d6408a" stroke-width="1.2" stroke-linecap="round"/>'),
    owner: svg('<path d="M3 18.5 2 7.5l5.4 4.6L12 4.5l4.6 7.6L22 7.5l-1 11z" fill="#ffc83d" stroke="#b9790a" stroke-width="1" stroke-linejoin="round"/><path d="M3.6 20.5h16.8" stroke="#b9790a" stroke-width="1.6" stroke-linecap="round"/><circle cx="12" cy="14" r="1.4" fill="#e0443e"/><circle cx="7.2" cy="15" r="1" fill="#3b82f6"/><circle cx="16.8" cy="15" r="1" fill="#3b82f6"/>'),
  };
  const STATUS = { play: ["\u{1F3AE}", "Играю"], sleep: ["\u{1F319}", "Не беспокоить"], work: ["\u{1F6E0}", "Занят"], music: ["\u{1F3A7}", "Слушаю музыку"], afk: ["\u{1F4A4}", "Отошёл"], food: ["\u{1F355}", "Перекусываю"], fire: ["\u{1F525}", "В ударе"], love: ["\u2764\uFE0F", "Хорошее настроение"], focus: ["\u{1F3AF}", "Сосредоточен"], study: ["\u{1F4DA}", "Учусь"] };
  const TIPS = { star: "Поддержал разработку SteamSkin", clover: "Розовый клевер SteamSkin", owner: "Значок владельца SteamSkin" };
  css.push(`.steamskin-badge { position: relative; display: inline-block; margin-left: .35em; vertical-align: -.15em; cursor: help; }
.steamskin-badge[data-kind="star"] { color: #f5c542; text-shadow: 0 0 6px #f5c54299; font-weight: 700; vertical-align: baseline; }
.steamskin-badge[data-kind="clover"], .steamskin-badge[data-kind="owner"] { width: 1.15em; height: 1.15em; background-position: center; background-size: contain; background-repeat: no-repeat; }
.steamskin-badge[data-kind="clover"] { background-image: ${ICONS.clover}; }
.steamskin-badge[data-kind="owner"] { background-image: ${ICONS.owner}; }
.steamskin-badge:hover::after { content: attr(data-tip); position: absolute; bottom: 140%; left: 50%; transform: translateX(-50%); white-space: nowrap; padding: 3px 9px; border: 1px solid #4cb4ff; border-radius: 4px; background: #171a21; color: #fff; font: 12px/1.4 sans-serif; text-shadow: none; z-index: 2147483647; pointer-events: none; }`);
  // Подпись при наведении: один слой поверх страницы, поэтому её не обрежут родительские блоки Steam.
  if (!state.tip) {
    state.tip = true;
    const tip = () => {
      let t = document.getElementById("steamskin-tip");
      if (!t) {
        t = document.createElement("div");
        t.id = "steamskin-tip";
        t.style.cssText = "position:fixed;display:none;z-index:2147483647;pointer-events:none;white-space:nowrap;padding:3px 9px;border:1px solid #4cb4ff;border-radius:4px;background:#171a21;color:#fff;font:12px/1.4 sans-serif";
        (document.body || document.documentElement).appendChild(t);
      }
      return t;
    };
    document.addEventListener("mouseover", (e) => {
      const b = e.target && e.target.closest ? e.target.closest(".steamskin-badge") : null;
      if (!b) return;
      const t = tip(), r = b.getBoundingClientRect();
      t.textContent = b.dataset.tip || "";
      t.style.display = "block";
      const w = t.offsetWidth, h = t.offsetHeight;
      t.style.left = Math.max(4, Math.min(innerWidth - w - 4, r.left + r.width / 2 - w / 2)) + "px";
      t.style.top = (r.top - h - 8 < 4 ? r.bottom + 8 : r.top - h - 8) + "px";
    }, true);
    document.addEventListener("mouseout", (e) => {
      if (e.target && e.target.closest && e.target.closest(".steamskin-badge")) { const t = document.getElementById("steamskin-tip"); if (t) t.style.display = "none"; }
    }, true);
    document.addEventListener("scroll", () => { const t = document.getElementById("steamskin-tip"); if (t) t.style.display = "none"; }, true);
  }
  const makeBadge = (kind) => {
    const b = document.createElement("span");
    b.className = "steamskin-badge";
    b.dataset.kind = kind;
    b.dataset.tip = TIPS[kind];
    b.setAttribute("aria-label", TIPS[kind]);
    if (kind === "star") b.textContent = "\u2605";
    return b;
  };
  const makeStatus = (id) => {
    const b = document.createElement("span");
    b.className = "steamskin-badge";
    b.dataset.kind = "status";
    b.dataset.tip = STATUS[id][1];
    b.setAttribute("aria-label", STATUS[id][1]);
    b.textContent = STATUS[id][0];
    return b;
  };
  document.querySelectorAll(".steamskin-badge").forEach((e) => e.remove());
  for (const [n, id] of Object.entries(data.statuses || {})) {
    if (!/^\d+$/.test(n) || !(id in STATUS)) continue;
    for (const name of document.querySelectorAll(`a[data-miniprofile="${n}"] bdi`)) name.after(makeStatus(id));
  }
  for (const [n, kind] of Object.entries(data.badges || {})) {
    if (!/^\d+$/.test(n) || !(kind in TIPS)) continue;
    for (const name of document.querySelectorAll(`a[data-miniprofile="${n}"] bdi`)) name.after(makeBadge(kind));
  }

  document.getElementById("steamskin-card")?.remove();
  document.getElementById("steamskin-banner")?.remove();
  document.getElementById("steamskin-supporter")?.remove();
  document.getElementById("steamskin-status")?.remove();
  if (window.__ssWeatherStop) { window.__ssWeatherStop(); window.__ssWeatherStop = null; }
  document.getElementById("steamskin-weather")?.remove();
  if (p && ["rain", "snow", "stars"].includes(p.weather) && !window.matchMedia("(prefers-reduced-motion: reduce)").matches && document.querySelector("div.profile_page")) {
    // Лёгкие частицы поверх фона профиля. Не перехватывают мышь, останавливаются при смене оформления.
    const cv = document.createElement("canvas"); cv.id = "steamskin-weather";
    cv.style.cssText = "position:fixed;inset:0;width:100vw;height:100vh;pointer-events:none;z-index:1";
    document.body.append(cv);
    const g = cv.getContext("2d"); let W = 0, H = 0, raf = 0, last = 0;
    const size = () => { W = cv.width = innerWidth; H = cv.height = innerHeight; };
    size(); addEventListener("resize", size);
    const N = p.weather === "stars" ? 90 : 120;
    const ps = Array.from({ length: N }, () => ({ x: Math.random() * W, y: Math.random() * H, s: 0.5 + Math.random(), p: Math.random() * 6.28 }));
    const tick = (t) => {
      raf = requestAnimationFrame(tick);
      if (t - last < 33 || document.hidden) return; last = t;
      g.clearRect(0, 0, W, H);
      for (const q of ps) {
        if (p.weather === "rain") {
          q.y += 14 * q.s; q.x -= 2 * q.s; if (q.y > H) { q.y = -20; q.x = Math.random() * W + 40; }
          g.strokeStyle = "rgba(170,200,255,.45)"; g.lineWidth = 1; g.beginPath(); g.moveTo(q.x, q.y); g.lineTo(q.x - 2 * q.s, q.y + 12 * q.s); g.stroke();
        } else if (p.weather === "snow") {
          q.y += 1.2 * q.s; q.p += 0.03; q.x += Math.sin(q.p) * 0.6; if (q.y > H) { q.y = -5; q.x = Math.random() * W; }
          g.fillStyle = "rgba(255,255,255,.8)"; g.beginPath(); g.arc(q.x, q.y, 1.2 + q.s, 0, 6.28); g.fill();
        } else {
          q.p += 0.04 * q.s; g.fillStyle = "rgba(255,255,230," + (0.25 + 0.6 * Math.abs(Math.sin(q.p))).toFixed(2) + ")"; g.beginPath(); g.arc(q.x, q.y, 0.6 + q.s * 0.8, 0, 6.28); g.fill();
        }
      }
    };
    raf = requestAnimationFrame(tick);
    window.__ssWeatherStop = () => { cancelAnimationFrame(raf); removeEventListener("resize", size); };
  }
  if (p) {
    if (color(p.nameColor)) {
      css.push(`.profile_header .actual_persona_name, .profile_header .persona_name bdi { color: ${p.nameColor} !important; }`);
    }
    if (p.gradient in GRAD) css.push(gradCss(".profile_header .actual_persona_name, .profile_header .persona_name bdi", p.gradient));
    if (image(p.background)) {
      css.push(`div.profile_page { background-image: url("${p.background}") !important; background-position: center top !important; background-repeat: no-repeat !important; background-size: cover !important; }
.profile_animated_background { display: none !important; }
.profile_page .profile_background_holder_content { background-image: none !important; }`);
    }
    const nameEl = document.querySelector(".profile_header .actual_persona_name");
    if (p.status in STATUS && nameEl) {
      const st = makeStatus(p.status);
      st.id = "steamskin-status";
      st.style.marginLeft = "10px";
      nameEl.after(st);
    }
    if (p.badge in TIPS && nameEl) {
      const badge = makeBadge(p.badge);
      badge.id = "steamskin-supporter";
      badge.style.marginLeft = "10px";
      if (p.badge === "star") badge.style.fontSize = ".8em";
      else { badge.style.width = badge.style.height = "1.1em"; badge.style.verticalAlign = "middle"; }
      nameEl.after(badge);
    }
    const header = document.querySelector(".profile_header_bg") || document.querySelector(".profile_header");
    if (image(p.banner) && header) {
      const banner = document.createElement("div");
      banner.id = "steamskin-banner";
      header.parentNode.insertBefore(banner, header);
      css.push(`#steamskin-banner { max-width: 948px; height: 200px; margin: 0 auto 8px; border-radius: 4px; background: url("${p.banner}") center / cover no-repeat; }`);
    }
    if (image(p.frame)) {
      css.push(`.profile_header .playerAvatarAutoSizeInner { position: relative !important; overflow: visible !important; }
.profile_header .profile_avatar_frame { display: none !important; }
.profile_header .playerAvatarAutoSizeInner::after { content: ""; position: absolute; inset: -11%; background: url("${p.frame}") center / 100% 100% no-repeat; pointer-events: none; z-index: 5; }`);
    }
    const plugins = (p.plugins || []).slice(0, 20);
    const host = document.querySelector(".profile_header_content") || document.querySelector(".profile_header");
    if (plugins.length && host) {
      const card = document.createElement("div");
      card.id = "steamskin-card";
      card.style.cssText = "clear:both;position:relative;z-index:6;margin-top:8px;padding:6px 10px;background:rgba(0,0,0,.55);color:#c6d4df;font-size:12px;border-radius:3px";
      // Только textContent: имена плагинов приходят от других людей.
      card.textContent = "SteamSkin · плагины: " + plugins.map((x) => `${x.name} ${x.version || ""}`.trim()).join(", ");
      host.appendChild(card);
    }
  }

  let style = document.getElementById("steamskin-style");
  if (!style) {
    style = document.createElement("style");
    style.id = "steamskin-style";
    (document.head || document.documentElement).appendChild(style);
  }
  style.textContent = css.join("\n");
  state.sig = data.sig;
  return true;
})
