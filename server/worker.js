// Сервер SteamSkin для Cloudflare Workers.
// Нужны: KV namespace с привязкой DATA и секрет SECRET (длинная случайная строка).
// Необязательно: BANNED — SteamID64 через запятую.
// ADMINS — SteamID64 администраторов через запятую: они выдают значки из панели в приложении.
// DOWNLOAD_URL (необязательно) — адрес, где скачать SteamSkin: показывается кнопкой на странице-визитке.
// Админ-бот (необязательно, отдельный бот): секреты ADMIN_TG_TOKEN и ADMIN_TG_SECRET, вебхук /tg/admin, ваш ID в TG_ADMIN.
// Значок поддержки через Telegram Stars (необязательно): секреты TG_TOKEN и TG_SECRET,
// переменные TG_BOT (имя бота без @), TG_ADMIN (ваш числовой Telegram ID), TG_PRICE (по умолчанию 150).

const STEAM = "https://steamcommunity.com/openid/login";
const ID = /^7656119\d{10}$/;
const COLOR = /^#[0-9a-fA-F]{6}$/;
const LIMITS = { background: 7 * 1024 * 1024, frame: 1024 * 1024, banner: 2 * 1024 * 1024 };
const TOKEN_DAYS = 30;
const COOLDOWN_MS = 30_000;
const REPORT_REASONS = ["оскорбительное", "для взрослых", "спам или реклама", "чужие права", "другое"];

const json = (body, status = 200) =>
  new Response(JSON.stringify(body), { status, headers: { "content-type": "application/json", "x-content-type-options": "nosniff" } });
const fail = (status, error) => json({ error }, status);
const bannedByVar = (env, id) => (env.BANNED || "").split(",").map((s) => s.trim()).includes(id);
// Бан: переменная BANNED или запись ban:<id>, которую делает администратор из лаунчера.
const banned = async (env, id) => bannedByVar(env, id) || !!(await env.DATA.get(`ban:${id}`));

const same = (a, b) => {
  if (typeof a !== "string" || typeof b !== "string" || a.length !== b.length) return false;
  let diff = 0;
  for (let i = 0; i < a.length; i++) diff |= a.charCodeAt(i) ^ b.charCodeAt(i);
  return diff === 0;
};

const b64 = (buf) => btoa(String.fromCharCode(...new Uint8Array(buf))).replace(/\+/g, "-").replace(/\//g, "_").replace(/=+$/, "");

async function sign(env, text) {
  const key = await crypto.subtle.importKey("raw", new TextEncoder().encode(env.SECRET), { name: "HMAC", hash: "SHA-256" }, false, ["sign"]);
  return b64(await crypto.subtle.sign("HMAC", key, new TextEncoder().encode(text)));
}

export async function makeToken(env, id, now = Date.now()) {
  const body = `v1.${id}.${Math.floor(now / 1000) + TOKEN_DAYS * 86400}`;
  return `${body}.${await sign(env, body)}`;
}

async function userOf(env, request) {
  const m = /^Bearer (v1\.(7656119\d{10})\.(\d+))\.([A-Za-z0-9_-]+)$/.exec(request.headers.get("authorization") || "");
  if (!m || Number(m[3]) * 1000 < Date.now()) return null;
  const want = await sign(env, m[1]);
  if (want.length !== m[4].length) return null;
  let diff = 0;
  for (let i = 0; i < want.length; i++) diff |= want.charCodeAt(i) ^ m[4].charCodeAt(i);
  return diff === 0 ? m[2] : null;
}

export function imageType(bytes) {
  const s = String.fromCharCode(...bytes.slice(0, 12));
  if (s.startsWith("\x89PNG\r\n\x1a\n")) return "image/png";
  if (s.startsWith("\xff\xd8\xff")) return "image/jpeg";
  if (s.startsWith("GIF87a") || s.startsWith("GIF89a")) return "image/gif";
  if (bytes.length > 12 && s.startsWith("RIFF") && s.slice(8, 12) === "WEBP") return "image/webp";
  return null;
}

function loginParams(url) {
  const port = url.searchParams.get("port") || "";
  const state = url.searchParams.get("state") || "";
  if (!/^\d{4,5}$/.test(port) || +port < 1024 || +port > 65535 || !/^[a-f0-9]{32,64}$/.test(state)) return null;
  return { port, state };
}

function login(url) {
  const p = loginParams(url);
  if (!p) return fail(400, "bad parameters");
  const back = `${url.origin}/auth/callback?port=${p.port}&state=${p.state}`;
  const q = new URLSearchParams({
    "openid.ns": "http://specs.openid.net/auth/2.0",
    "openid.mode": "checkid_setup",
    "openid.return_to": back,
    "openid.realm": url.origin,
    "openid.identity": "http://specs.openid.net/auth/2.0/identifier_select",
    "openid.claimed_id": "http://specs.openid.net/auth/2.0/identifier_select",
  });
  return Response.redirect(`${STEAM}?${q}`, 302);
}

// Отпечатки для блокировки по устройству и сети. Сервер хранит только хэш с секретом: ни номер устройства,
// ни IP-адрес в открытом виде не сохраняются. Устройство — случайный номер, который создаёт сам лаунчер.
async function fingerprint(env, request) {
  const dev = /^[0-9a-f]{32}$/.test(request.headers.get("x-device") || "") ? request.headers.get("x-device") : "";
  const ip = clean(request.headers.get("cf-connecting-ip") || "", 64);
  return {
    dev: dev ? (await sign(env, "dev:" + dev)).slice(0, 32) : "",
    ip: ip ? (await sign(env, "ip:" + ip)).slice(0, 32) : "",
  };
}
// Закрыт ли доступ этому устройству или сети (после блокировки с соответствующей галочкой).
async function blockedBy(env, request) {
  const fp = await fingerprint(env, request);
  const hit = fp.dev ? await env.DATA.get(`bandev:${fp.dev}`, "json") : null;
  if (hit) return { reason: clean(hit.reason, 100) };
  const net = fp.ip ? await env.DATA.get(`banip:${fp.ip}`, "json") : null;
  return net ? { reason: clean(net.reason, 100) } : null;
}

// Учёт пользователей для статистики владельца: не чаще раза в час на человека.
async function touchUser(env, id, request) {
  try {
    const now = Date.now();
    const u = await env.DATA.get(`user:${id}`, "json");
    const fp = request ? await fingerprint(env, request) : { dev: "", ip: "" };
    const changed = (fp.dev && fp.dev !== u?.dev) || (fp.ip && fp.ip !== u?.ip);
    if (u && now - u.last < 3_600_000 && !changed) return;
    if (!u) await env.DATA.put(`newu:${now}:${id}`, "1", { expirationTtl: 7200 });
    const meta = { first: u?.first || now, last: now };
    await env.DATA.put(`user:${id}`, JSON.stringify({ ...meta, dev: fp.dev || u?.dev || "", ip: fp.ip || u?.ip || "" }), { metadata: meta });
  } catch (e) { console.error("touchUser", e); }
}

async function listAll(env, prefix) {
  const out = [];
  let cursor;
  for (let i = 0; i < 10; i++) {
    const r = await env.DATA.list({ prefix, cursor, limit: 1000 });
    out.push(...r.keys);
    if (r.list_complete) break;
    cursor = r.cursor;
  }
  return out;
}

async function callback(env, url, request) {
  const p = loginParams(url);
  const q = url.searchParams;
  const claimed = /^https:\/\/steamcommunity\.com\/openid\/id\/(7656119\d{10})$/.exec(q.get("openid.claimed_id") || "");
  const signed = (q.get("openid.signed") || "").split(",");
  const issued = Date.parse((q.get("openid.response_nonce") || "").slice(0, 20));
  const valid =
    p && claimed &&
    q.get("openid.mode") === "id_res" &&
    q.get("openid.op_endpoint") === STEAM &&
    q.get("openid.return_to") === `${url.origin}/auth/callback?port=${p.port}&state=${p.state}` &&
    ["claimed_id", "return_to", "response_nonce", "op_endpoint"].every((f) => signed.includes(f)) &&
    Math.abs(Date.now() - issued) < 5 * 60_000;
  if (!valid) return fail(400, "login failed");
  // Подпись проверяет сам Steam.
  const body = new URLSearchParams();
  for (const [k, v] of q) if (k.startsWith("openid.")) body.set(k, v);
  body.set("openid.mode", "check_authentication");
  const res = await fetch(STEAM, { method: "POST", headers: { "content-type": "application/x-www-form-urlencoded" }, body: body.toString() });
  if (!res.ok || !/^is_valid:true$/m.test(await res.text())) return fail(403, "Steam did not confirm login");
  if (await banned(env, claimed[1])) return fail(403, "banned");
  if ((await blockedBy(env, request)) && !(await isAdmin(env, claimed[1]))) return fail(403, "banned");
  await touchUser(env, claimed[1], request);
  const token = await makeToken(env, claimed[1]);
  return Response.redirect(`http://127.0.0.1:${p.port}/auth/callback?token=${token}&state=${p.state}`, 302);
}

async function readLimited(request, limit) {
  if (Number(request.headers.get("content-length") || 0) > limit || !request.body) return null;
  const chunks = [];
  let size = 0;
  for await (const chunk of request.body) {
    size += chunk.length;
    if (size > limit) return null;
    chunks.push(chunk);
  }
  const out = new Uint8Array(size);
  let at = 0;
  for (const c of chunks) { out.set(c, at); at += c.length; }
  return out;
}

const clean = (s, n) => (typeof s === "string" ? s.replace(/[\u0000-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g, "").slice(0, n) : "");
const version = (v) => (Number.isSafeInteger(v) && v > 0 ? v : 0);

async function saveProfile(env, id, request) {
  await touchUser(env, id, request);
  const raw = await readLimited(request, 8192);
  let body;
  try { body = JSON.parse(new TextDecoder().decode(raw)); } catch { return fail(400, "bad json"); }
  if (!body || typeof body !== "object") return fail(400, "bad json");
  // Много жалоб за сутки: публиковать можно не чаще раза в час, пока администратор не разберётся.
  if (await env.DATA.get(`slow:${id}`)) {
    if (await env.DATA.get(`slowlast:${id}`)) return fail(429, "на ваш профиль пришло много жалоб: публиковать оформление можно раз в час");
    await env.DATA.put(`slowlast:${id}`, "1", { expirationTtl: 3600 });
  }
  const profile = {
    nameColor: COLOR.test(body.nameColor) ? body.nameColor : "",
    status: STATUSES.includes(body.status) ? body.status : "",
    weather: WEATHER.includes(body.weather) ? body.weather : "",
    background: version(body.background),
    frame: version(body.frame),
    banner: version(body.banner),
    plugins: (Array.isArray(body.plugins) ? body.plugins : []).slice(0, 20)
      .map((p) => ({ name: clean(p?.name, 48), version: clean(p?.version, 16) })).filter((p) => p.name),
    shop: { background: "", frame: "", gradient: "" },
    updatedAt: Date.now(),
  };
  // Купленное можно надеть, чужое и неоплаченное нет.
  const want = body.shop && typeof body.shop === "object" ? body.shop : {};
  const mine = Object.keys(profile.shop).some((k) => want[k]) ? await loadPts(env, id) : null;
  for (const k of Object.keys(profile.shop)) {
    if (!want[k]) continue;
    if (!SHOP_BY[want[k]] || SHOP_BY[want[k]].kind !== k || !mine.owned.includes(want[k])) return fail(400, "этот предмет не куплен: " + clean(String(want[k]), 20));
    profile.shop[k] = want[k];
  }
  const old = await env.DATA.get(`profile:${id}`, "json");
  for (const kind of Object.keys(LIMITS)) {
    if (!profile[kind] && old?.[kind]) await env.DATA.delete(`img:${id}:${kind}`);
  }
  await env.DATA.put(`profile:${id}`, JSON.stringify(profile));
  return json({ ok: true });
}

// ---- Баллы, ежедневные задания и магазин косметики.
// Картинки фонов и рамок лежат в самом приложении, сервер хранит только то, что человек купил.
const SHOP = [
  ["bg_sunset", "background", "Закат", 150], ["bg_neon", "background", "Неоновый город", 200], ["bg_space", "background", "Космос", 200],
  ["bg_forest", "background", "Лес", 150], ["bg_sakura", "background", "Сакура", 250], ["bg_ice", "background", "Лёд", 150],
  ["fr_gold", "frame", "Золотая рамка", 120], ["fr_neon", "frame", "Неоновая рамка", 150], ["fr_pixel", "frame", "Пиксельная рамка", 120],
  ["fr_rainbow", "frame", "Радужная рамка", 250], ["fr_ice", "frame", "Ледяная рамка", 150],
  ["gr_aurora", "gradient", "Градиент «Северное сияние»", 100], ["gr_fire", "gradient", "Градиент «Огонь»", 100], ["gr_ocean", "gradient", "Градиент «Океан»", 100],
  ["gr_candy", "gradient", "Градиент «Конфета»", 120], ["gr_gold", "gradient", "Градиент «Золото»", 150],
].map(([id, kind, name, price]) => ({ id, kind, name, price }));
const SHOP_BY = Object.fromEntries(SHOP.map((i) => [i.id, i]));
const TASKS = [
  ["status", "launcher", "Сменить статус во вкладке «Профиль»"], ["color", "launcher", "Выбрать цвет ника"], ["preset", "launcher", "Сохранить набор оформления"],
  ["friends", "launcher", "Найти друзей с модом"], ["take", "launcher", "Взять оформление друга или визитку"], ["plugin", "launcher", "Включить любой плагин"],
  ["goal", "launcher", "Добавить цель или отметить прогресс"], ["publish", "launcher", "Опубликовать своё оформление"], ["news", "launcher", "Прочитать новости"],
  ["profile", "steam", "Открыть свой профиль в Steam"], ["store", "steam", "Открыть магазин Steam"], ["community", "steam", "Зайти в сообщество Steam"],
].map(([id, kind, title]) => ({ id, kind, title }));
const REWARD = { task: 10, login: 5, all: 15, streak: 20, anniv: 100 };
const moscowDay = (t = Date.now()) => new Date(t + 3 * 3600e3).toISOString().slice(0, 10);
const dayNum = (day) => Math.floor(Date.parse(day) / 86400000);
// Неделя считается с понедельника: 1 января 1970 был четвергом.
const weekNum = (day) => Math.floor((dayNum(day) + 3) / 7);
const CHEST_DAYS = 5;
// Три задания дня: одно в Steam и два в лаунчере. Одинаковы у всех и меняются каждый день.
const todayTasks = (day) => {
  const n = dayNum(day), L = TASKS.filter((t) => t.kind === "launcher"), S = TASKS.filter((t) => t.kind === "steam");
  const a = (n * 2) % L.length, b = (a + 3 + (n % 3)) % L.length;
  return [S[n % S.length], L[a], L[b]];
};
async function loadPts(env, id) {
  const r = (await env.DATA.get(`pts:${id}`, "json")) || {};
  const day = moscowDay();
  const fresh = r.day === day;
  return {
    pts: Number.isSafeInteger(r.pts) && r.pts > 0 ? r.pts : 0,
    owned: (Array.isArray(r.owned) ? r.owned : []).filter((x) => SHOP_BY[x]),
    streak: Number.isSafeInteger(r.streak) ? r.streak : 0, last: typeof r.last === "string" ? r.last : "",
    day, done: fresh && Array.isArray(r.done) ? r.done : [], all: fresh && r.all === true,
    anniv: (Array.isArray(r.anniv) ? r.anniv : []).filter(Number.isSafeInteger),
    week: weekNum(day),
    wdays: r.week === weekNum(day) && Array.isArray(r.wdays) ? r.wdays.filter((x) => typeof x === "string" && weekNum(x) === weekNum(day)).slice(0, 7) : [],
    chest: r.week === weekNum(day) && r.chest === true,
  };
}
const savePts = (env, id, r) => env.DATA.put(`pts:${id}`, JSON.stringify(r));
const questView = (r) => ({
  points: r.pts, streak: r.last === r.day || r.last === moscowDay(Date.parse(r.day) - 86400000) ? r.streak : 0, day: r.day,
  tasks: todayTasks(r.day).map((t) => ({ ...t, reward: REWARD.task, done: r.done.includes(t.id) })),
  allBonus: REWARD.all, allDone: r.all, loginDone: r.last === r.day, anniversaryReward: REWARD.anniv, anniv: r.anniv,
  week: { days: r.wdays.length, need: CHEST_DAYS, claimed: r.chest },
  shop: SHOP.map((i) => ({ ...i, owned: r.owned.includes(i.id) })),
});
async function questClaim(env, id, task, year) {
  const r = await loadPts(env, id), day = r.day;
  if (task === "login") {
    if (r.last === day) return questView(r);
    r.streak = r.last === moscowDay(Date.parse(day) - 86400000) ? r.streak + 1 : 1;
    r.pts += REWARD.login + (r.streak % 7 === 0 ? REWARD.streak : 0);
    r.last = day;
  } else if (task === "anniv") {
    const y = Number(year);
    if (!Number.isSafeInteger(y) || y < 2003 || y > new Date().getUTCFullYear() + 1) return fail(400, "неверный год");
    if (r.anniv.includes(y)) return fail(409, "награда за годовщину в этом году уже получена");
    r.anniv.push(y); r.pts += REWARD.anniv;
  } else {
    if (!todayTasks(day).some((t) => t.id === task)) return fail(400, "этого задания сегодня нет");
    if (r.done.includes(task)) return questView(r);
    r.done.push(task); r.pts += REWARD.task;
    if (!r.all && todayTasks(day).every((t) => r.done.includes(t.id))) {
      r.all = true; r.pts += REWARD.all;
      if (!r.wdays.includes(day)) r.wdays.push(day);
    }
  }
  await savePts(env, id, r);
  return questView(r);
}

const BADGES = ["star", "clover", "owner"];
const SLOW_REPORTS = 5;
const WEATHER = ["rain", "snow", "stars"];
const STATUSES = ["play", "sleep", "work", "music", "afk", "food", "fire", "love", "focus", "study"];
const kindOf = (s) => (BADGES.includes(s?.badge) ? s.badge : "star");
const adminList = (env) => (env.ADMINS || "").split(",").map((x) => x.trim()).filter(Boolean);
// Администратор: из ADMINS или тот, кто первым нажал «Стать администратором» в приложении.
const isAdmin = async (env, id) => adminList(env).includes(id) || (await env.DATA.get("owner")) === id;
const claimable = async (env) => !adminList(env).length && !(await env.DATA.get("owner"));

const price = (env) => (Number.isSafeInteger(Number(env.TG_PRICE)) && Number(env.TG_PRICE) > 0 ? Number(env.TG_PRICE) : 150);
const PAYLOAD = /^sup:(7656119\d{10})$/;

async function tg(env, method, body, token = env.TG_TOKEN) {
  try {
    const r = await fetch(`https://api.telegram.org/bot${token}/${method}`, { method: "POST", headers: { "content-type": "application/json" }, body: JSON.stringify(body) });
    return await r.json();
  } catch (e) {
    console.error("telegram", method, e);
    return { ok: false };
  }
}

// Steam: ссылка на профиль, короткое имя или SteamID64 превращаются в SteamID64 (публичный XML профиля).
async function steamXml(url) {
  try {
    const r = await fetch(url, { signal: AbortSignal.timeout(4000) });
    return r.ok ? await r.text() : "";
  } catch { return ""; }
}
async function resolveSteam(arg) {
  const a = String(arg || "").trim();
  if (ID.test(a)) return a;
  const prof = /^(?:https?:\/\/)?(?:www\.)?steamcommunity\.com\/profiles\/(7656119\d{10})/i.exec(a);
  if (prof) return prof[1];
  const v = /^(?:https?:\/\/)?(?:www\.)?steamcommunity\.com\/id\/([A-Za-z0-9_-]{2,32})/i.exec(a) || /^([A-Za-z0-9_-]{2,32})$/.exec(a);
  if (!v) return "";
  const m = /<steamID64>(7656119\d{10})<\/steamID64>/.exec(await steamXml(`https://steamcommunity.com/id/${v[1]}/?xml=1`));
  return m ? m[1] : "";
}
async function steamNick(id) {
  const m = /<steamID><!\[CDATA\[([\s\S]*?)\]\]><\/steamID>/.exec(await steamXml(`https://steamcommunity.com/profiles/${id}/?xml=1`));
  return m ? clean(m[1], 40) : "";
}

// Вебхук бота. Оплату подтверждает сам Telegram (successful_payment), скриншоты проверять не нужно.
async function telegram(request, env) {
  if (!env.TG_TOKEN || !env.TG_SECRET) return fail(404, "not found");
  if (!same(request.headers.get("x-telegram-bot-api-secret-token") || "", env.TG_SECRET)) return fail(403, "forbidden");
  const raw = await readLimited(request, 65536);
  let u;
  try { u = JSON.parse(new TextDecoder().decode(raw)); } catch { return fail(400, "bad json"); }
  const say = (chat, text) => tg(env, "sendMessage", { chat_id: chat, text });
  const admin = Number(env.TG_ADMIN) || 0;

  const q = u?.pre_checkout_query;
  if (q) {
    const m = PAYLOAD.exec(String(q.invoice_payload));
    const ok = !!m && q.currency === "XTR" && q.total_amount === price(env) && !(await banned(env, m[1]));
    await tg(env, "answerPreCheckoutQuery", ok ? { pre_checkout_query_id: q.id, ok: true } : { pre_checkout_query_id: q.id, ok: false, error_message: "Не удалось принять оплату. Начните заново из приложения SteamSkin." });
    return json({ ok: true });
  }

  const msg = u?.message;
  if (!msg || msg.chat?.type !== "private" || !Number.isSafeInteger(msg.from?.id)) return json({ ok: true });
  const chat = msg.chat.id, from = msg.from.id;

  const sp = msg.successful_payment;
  if (sp) {
    const m = PAYLOAD.exec(String(sp.invoice_payload));
    if (!m || sp.currency !== "XTR" || sp.total_amount !== price(env)) {
      if (admin) await say(admin, `Странная оплата от ${from}: ${clean(JSON.stringify(sp), 500)}`);
      return json({ ok: true });
    }
    const old = await env.DATA.get(`sup:${m[1]}`, "json");
    await env.DATA.put(`sup:${m[1]}`, JSON.stringify({ since: old?.since || Date.now(), tg: from, charge: clean(sp.telegram_payment_charge_id, 200), amount: sp.total_amount, badge: old?.badge || "star" }), { metadata: { badge: kindOf(old) } });
    await say(chat, "Спасибо за поддержку! Значок ★ появится у вашего ника в течение пары минут у всех, у кого стоит SteamSkin.");
    if (admin) await say(admin, `Новый поддержавший: Steam ${m[1]}, Telegram ${from}${msg.from.username ? " @" + clean(msg.from.username, 40) : ""}`);
    return json({ ok: true });
  }

  const text = typeof msg.text === "string" ? msg.text : "";
  const cmd = /^\/(\w+)(?:@\w+)?(?:\s+(\S+))?/.exec(text);
  if (!cmd) return json({ ok: true });

  if (cmd[1] === "start") {
    const m = /^s(7656119\d{10})$/.exec(cmd[2] || "");
    if (!m) { await say(chat, "Откройте SteamSkin, вкладку «Поддержать», и нажмите кнопку оттуда: так бот узнает, какому профилю Steam выдать значок."); return json({ ok: true }); }
    if (await banned(env, m[1])) { await say(chat, "Для этого профиля значок недоступен."); return json({ ok: true }); }
    if (await env.DATA.get(`sup:${m[1]}`, "json")) { await say(chat, "Этот профиль уже поддержал проект. Спасибо!"); return json({ ok: true }); }
    await tg(env, "sendInvoice", {
      chat_id: chat, title: "Значок поддержки SteamSkin",
      description: `Значок ★ рядом с ником для профиля Steam ${m[1]}. Его видят пользователи SteamSkin.`,
      payload: `sup:${m[1]}`, currency: "XTR", prices: [{ label: "Значок поддержки", amount: price(env) }],
    });
    return json({ ok: true });
  }

  // Команды владельца: ручная выдача, снятие, возврат Stars.
  if (!admin || from !== admin) return json({ ok: true });
  const id = /^7656119\d{10}$/.test(cmd[2] || "") ? cmd[2] : "";
  if (!id) { await say(chat, "Команды: /grant <SteamID64>, /revoke <SteamID64>, /refund <SteamID64>, /who <SteamID64>"); return json({ ok: true }); }
  const cur = await env.DATA.get(`sup:${id}`, "json");
  if (cmd[1] === "grant") {
    await env.DATA.put(`sup:${id}`, JSON.stringify(cur || { since: Date.now(), tg: 0, charge: "", amount: 0, manual: true }), { metadata: { badge: kindOf(cur) } });
    await say(chat, "Значок выдан: " + id);
  } else if (cmd[1] === "revoke") {
    await env.DATA.delete(`sup:${id}`);
    await say(chat, "Значок снят: " + id);
  } else if (cmd[1] === "who") {
    await say(chat, cur ? `Поддержал с ${new Date(cur.since).toISOString()}, Telegram ${cur.tg || "—"}, ${cur.amount} Stars${cur.manual ? " (выдан вручную)" : ""}` : "Не поддерживал");
  } else if (cmd[1] === "refund") {
    if (!cur?.charge || !cur.tg) { await say(chat, "Нет платежа для возврата (значок выдан вручную или не найден)."); return json({ ok: true }); }
    const r = await tg(env, "refundStarPayment", { user_id: cur.tg, telegram_payment_charge_id: cur.charge });
    if (r.ok) { await env.DATA.delete(`sup:${id}`); await say(chat, "Stars возвращены, значок снят."); } else await say(chat, "Telegram не вернул Stars: " + clean(r.description, 200));
  }
  return json({ ok: true });
}

// ---- Журнал действий администратора и отдельный админ-бот в Telegram (свой токен ADMIN_TG_TOKEN, свой вебхук /tg/admin).
const atg = (env, method, body) => tg(env, method, body, env.ADMIN_TG_TOKEN);
const LOGGED = /^\/v1\/me\/admin\/(grant|revoke|ban|unban|dismiss|wipe|release|points|announce|poll|news)$/;

async function pushResult(env, reporter, outcome) {
  if (!ID.test(reporter)) return;
  const cur = (await env.DATA.get(`rres:${reporter}`, "json")) || [];
  cur.push({ o: outcome, t: Date.now() });
  await env.DATA.put(`rres:${reporter}`, JSON.stringify(cur.slice(-10)), { expirationTtl: 14 * 86400 });
}

async function logEntry(env, by, act, tgt, note, via) {
  const meta = { t: Date.now(), by: by || "", act, tgt: ID.test(tgt) ? tgt : "", note: clean(String(note || ""), 80), via: via === "tg" ? "tg" : "app" };
  await env.DATA.put(`log:${String(meta.t).padStart(13, "0")}:${Math.random().toString(36).slice(2, 6)}`, "1", { metadata: meta, expirationTtl: 90 * 86400 });
}

async function routeLogged(request, env) {
  const m = LOGGED.exec(new URL(request.url).pathname);
  if (!m || (request.method !== "POST" && request.method !== "DELETE")) return route(request, env);
  let body = {};
  try { body = JSON.parse(new TextDecoder().decode((await request.clone().arrayBuffer()).slice(0, 4096))) || {}; } catch {}
  const res = await route(request, env);
  if (res.status === 200) {
    try {
      const by = await userOf(env, request);
      const act = m[1] === "news" ? (request.method === "DELETE" ? "news-delete" : body.pin !== undefined ? "news-pin" : "news") : m[1] === "poll" ? (body.clear ? "poll-clear" : body.close ? "poll-close" : "poll") : m[1];
      const note = clean(String(body.reason ?? body.text ?? body.q ?? body.title ?? body.version ?? body.badge ?? body.amount ?? body.id ?? ""), 80);
      await logEntry(env, by, act, body.id, note, request.headers.get("x-via"));
    } catch (e) { console.error("log", e); }
  }
  return res;
}

// Вызов админского маршрута от имени администратора (из бота). Так вся проверка и журнал остаются в одном месте.
async function tgAdmin(env, origin, method, action, body) {
  const sid = adminList(env).find((x) => ID.test(x)) || (await env.DATA.get("owner"));
  if (!sid) return { status: 0, data: { error: "сначала назначьте администратора в приложении SteamSkin (вкладка «Админ») или задайте ADMINS" } };
  const token = await makeToken(env, sid);
  const r = await routeLogged(new Request(`${origin}/v1/me/admin/${action}`, {
    method, headers: { authorization: "Bearer " + token, "content-type": "application/json", "x-via": "tg" }, body: method === "GET" ? undefined : JSON.stringify(body || {}),
  }), env);
  let data = {};
  try { data = await r.json(); } catch {}
  return { status: r.status, data };
}
const tgOk = (r) => r.status === 200;
const tgErr = (r) => "Не вышло: " + clean(r.data?.error || "ошибка " + r.status, 200);

const REPORT_KB = (id) => ({ inline_keyboard: [
  [{ text: "✅ Принять (убрать оформление)", callback_data: `rp:a:${id}` }],
  [{ text: "🚫 Принять и забанить", callback_data: `rp:b:${id}` }, { text: "❌ Отклонить", callback_data: `rp:d:${id}` }],
  [{ text: "👤 Профиль Steam", url: `https://steamcommunity.com/profiles/${id}` }],
] });

async function reportText(env, origin, target, lastReason, lastNote) {
  const keys = await listAll(env, `rep:${target}:`);
  const reasons = {};
  for (const k of keys) { const r = clean(k.metadata?.r, 30); reasons[r] = (reasons[r] || 0) + 1; }
  const slow = await env.DATA.get(`slow:${target}`);
  const [adminNote, trusted, banEntry] = await Promise.all([env.DATA.get(`note:${target}`), env.DATA.get(`trusted:${target}`), env.DATA.get(`ban:${target}`, "json")]);
  const extra = (adminNote ? `\n📝 Заметка: ${clean(adminNote, 200)}` : "") + (trusted ? "\n✅ В белом списке" : "") + (banEntry ? "\n🚫 Уже заблокирован" : "");
  return `⚠️ Жалоба на ${target}\nПоследняя причина: ${lastReason || "—"}${lastNote ? "\nКомментарий: " + lastNote : ""}\nВсего жалоб: ${keys.length} (${Object.entries(reasons).map(([k, v]) => k + " ×" + v).join(", ")})${slow ? "\n⏳ Публикация замедлена" : ""}${extra}\nВизитка: ${origin}/card/${target}`;
}

async function notifyReport(env, origin, target, reason, note) {
  const admin = Number(env.TG_ADMIN) || 0;
  if (!env.ADMIN_TG_TOKEN || !admin) return;
  try {
    const text = clean(await reportText(env, origin, target, reason, note), 1000);
    const kb = REPORT_KB(target);
    // Новая жалоба на того же человека обновляет прежнее сообщение, пока вы его не обработали.
    const prev = await env.DATA.get(`repmsg:${target}`, "json");
    if (prev?.mid) {
      const r = await atg(env, prev.photo ? "editMessageCaption" : "editMessageText", prev.photo
        ? { chat_id: admin, message_id: prev.mid, caption: text, reply_markup: kb }
        : { chat_id: admin, message_id: prev.mid, text, reply_markup: kb, disable_web_page_preview: true });
      if (r.ok) return;
    }
    // Превью баннера или фона помогает решить, не открывая визитку.
    const p = await env.DATA.get(`profile:${target}`, "json");
    const kind = version(p?.banner) ? "banner" : version(p?.background) ? "background" : "";
    let r = null, photo = false;
    if (kind) {
      r = await atg(env, "sendPhoto", { chat_id: admin, photo: `${origin}/v1/image/${target}/${kind}?v=${version(p[kind])}`, caption: text, reply_markup: kb });
      photo = !!r.ok;
    }
    if (!r?.ok) r = await atg(env, "sendMessage", { chat_id: admin, text, reply_markup: kb, disable_web_page_preview: true });
    if (r.ok && Number.isSafeInteger(r.result?.message_id)) await env.DATA.put(`repmsg:${target}`, JSON.stringify({ mid: r.result.message_id, photo }), { expirationTtl: 86400 });
  } catch (e) { console.error("notifyReport", e); }
}

async function tgWho(env, say, id) {
  const [p, sup, pts, ban, user, reps, logs] = await Promise.all([
    env.DATA.get(`profile:${id}`, "json"), env.DATA.get(`sup:${id}`, "json"), env.DATA.get(`pts:${id}`, "json"), env.DATA.get(`ban:${id}`, "json"),
    env.DATA.get(`user:${id}`, "json"), listAll(env, `rep:${id}:`), listAll(env, "log:"),
  ]);
  const [nick, note, trusted, appeal] = await Promise.all([steamNick(id), env.DATA.get(`note:${id}`), env.DATA.get(`trusted:${id}`), env.DATA.get(`appeal:${id}`, "json")]);
  if (!p && !sup && !pts && !ban && !user && !note) return say(`Про ${id} ничего нет.`);
  const lines = [`👤 ${id}${nick ? " · " + nick : ""}`, `https://steamcommunity.com/profiles/${id}`];
  if (note) lines.push(`📝 Заметка: ${clean(note, 200)}`);
  if (trusted) lines.push("✅ В белом списке (жалобы не замедляют публикацию)");
  if (user) lines.push(`В SteamSkin с ${fmtTime(user.first)}, последний раз ${fmtTime(user.last)}`);
  if (p) lines.push(`Оформление: ${["banner", "background", "frame"].filter((k) => version(p[k])).join(", ") || "без картинок"}${p.nameColor ? ", цвет ника " + p.nameColor : ""}${p.status ? ", статус " + p.status : ""}${p.weather ? ", эффект " + p.weather : ""}`);
  lines.push(sup ? `Значок: ${BADGE_VIEW[kindOf(sup)]}${sup.manual ? " (вручную)" : ""}` : "Значка нет");
  if (pts) lines.push(`Баллы: ${Number(pts.pts) || 0}, предметов: ${(pts.owned || []).length}`);
  lines.push(ban ? `🚫 Заблокирован с ${fmtTime(ban.t)}: ${clean(ban.reason, 100) || "без причины"}${ban.dev ? " · устройство" : ""}${ban.ip ? " · IP" : ""}${ban.until ? " · до " + fmtTime(ban.until) : ""}${appeal ? " · апелляция: " + (appeal.state === "denied" ? "отклонена" : "ждёт ответа") : ""}` : "Не заблокирован");
  lines.push(`Жалоб на него: ${reps.length}`);
  const mine = logs.filter((k) => k.metadata?.tgt === id).sort((a, b) => (a.name < b.name ? 1 : -1)).slice(0, 5);
  if (mine.length) lines.push("Журнал:\n" + mine.map((k) => `${fmtTime(k.metadata.t)} · ${clean(k.metadata.act, 20)}${k.metadata.note ? " · " + clean(k.metadata.note, 60) : ""}`).join("\n"));
  const kb = ban ? [[{ text: "Разблокировать", callback_data: `ub:${id}` }]] : [[{ text: "Забанить…", callback_data: `bn:${id}` }]];
  return say(lines.join("\n"), { reply_markup: { inline_keyboard: kb } });
}

async function digest(env) {
  const admin = Number(env.TG_ADMIN) || 0;
  if (!env.ADMIN_TG_TOKEN || !admin) return;
  const day = Date.now() - 86_400_000;
  const [users, reps, bans, profs] = await Promise.all([listAll(env, "user:"), listAll(env, "rep:"), listAll(env, "ban:"), listAll(env, "profile:")]);
  const targets = new Set(reps.map((k) => k.name.split(":")[1]));
  const lines = ["🗓 Сводка за сутки",
    `Новых пользователей: ${users.filter((k) => Number(k.metadata?.first) > day).length} (всего ${users.length}, заходили сегодня: ${users.filter((k) => Number(k.metadata?.last) > day).length})`,
    `Опубликовано оформлений: ${profs.length}`,
    `Необработанных жалоб: ${reps.length} (на ${targets.size} чел.)`,
    `Блокировок: ${bans.filter((k) => ID.test(k.name.slice(4))).length}`];
  const poll = await env.DATA.get("poll", "json");
  if (poll) {
    const keys = await listAll(env, `vote:${poll.id}:`);
    lines.push(`Опрос «${poll.q}»${poll.closed ? " (закрыт)" : ""}: ${poll.options.map((o, i) => `${o} ${keys.filter((k) => k.metadata?.o === i).length}`).join(", ")}`);
  }
  const ann = await env.DATA.get("announce", "json");
  if (ann && !(ann.until && ann.until < Date.now())) {
    const keys = await listAll(env, `av:${ann.id}:`);
    lines.push(`Объявление: 👍 ${keys.filter((k) => k.metadata?.v === 1).length}, 👎 ${keys.filter((k) => k.metadata?.v === -1).length}`);
  }
  await atg(env, "sendMessage", { chat_id: admin, text: lines.join("\n") });
}

const BOT_COMMANDS = [
  ["menu", "Быстрые кнопки"], ["stats", "Статистика"], ["reports", "Жалобы"], ["bans", "Блокировки"], ["log", "Журнал действий"],
  ["who", "Сведения о человеке: /who SteamID64"], ["find", "Найти по ссылке или имени профиля"], ["note", "Заметка о человеке"], ["trust", "В белый список"], ["untrust", "Из белого списка"],
  ["announce_at", "Объявление по расписанию"], ["scheduled", "Объявления по расписанию"], ["tpl", "Шаблоны текстов"], ["tpl_add", "Добавить шаблон"], ["tpl_del", "Удалить шаблон"], ["digest", "Сводка за сутки"], ["ban", "Заблокировать: /ban SteamID64 причина"],
  ["unban", "Разблокировать: /unban SteamID64"], ["wipe", "Убрать оформление: /wipe SteamID64"], ["dismiss", "Отклонить жалобы: /dismiss SteamID64"],
  ["grant", "Выдать значок: /grant SteamID64 вид"], ["revoke", "Снять значок: /revoke SteamID64"], ["points", "Баллы: /points SteamID64 число"],
  ["announce", "Объявление: /announce часы текст"], ["announce_off", "Убрать объявление"], ["poll", "Опрос: /poll Вопрос | вариант | вариант"],
  ["poll_close", "Закрыть опрос"], ["poll_clear", "Убрать опрос"], ["news", "Новость: /news Заголовок | текст"], ["release", "Версия: /release 0.1.0 ссылка"], ["help", "Список команд"],
];
// Меню команд Telegram (список при вводе «/») задаём один раз и обновляем при смене списка.
async function ensureCommands(env) {
  const ver = "v2:" + BOT_COMMANDS.length;
  if ((await env.DATA.get("tgcmds")) === ver) return;
  const r = await atg(env, "setMyCommands", { commands: BOT_COMMANDS.map(([command, description]) => ({ command, description })) });
  if (r.ok) await env.DATA.put("tgcmds", ver);
}

async function notifyAppeal(env, id, banReason, text) {
  const admin = Number(env.TG_ADMIN) || 0;
  if (!env.ADMIN_TG_TOKEN || !admin) return;
  try {
    await atg(env, "sendMessage", { chat_id: admin, text: `🙏 Апелляция от ${id}\nПричина блокировки: ${banReason || "не указана"}\nСообщение: ${text}\nhttps://steamcommunity.com/profiles/${id}`, disable_web_page_preview: true,
      reply_markup: { inline_keyboard: [[{ text: "✅ Разблокировать", callback_data: `ap:y:${id}` }, { text: "❌ Отклонить", callback_data: `ap:n:${id}` }], [{ text: "ℹ️ Карточка", callback_data: `wh:${id}` }]] } });
  } catch (e) { console.error("notifyAppeal", e); }
}

const REASONS = ["спам или реклама", "оскорбления", "контент 18+", "обман", "нарушение правил"];

// Выполняется по расписанию каждые 15 минут: отложенные объявления и оповещения о всплесках.
async function periodic(env) {
  const admin = Number(env.TG_ADMIN) || 0;
  const now = Date.now();
  for (const k of await listAll(env, "sched:")) {
    if (Number(k.metadata?.at) > now) continue;
    const it = await env.DATA.get(k.name, "json");
    await env.DATA.delete(k.name);
    if (!it?.text) continue;
    const hours = Number(it.hours) || 0;
    await env.DATA.put("announce", JSON.stringify({ id: now, text: clean(it.text, 200), until: hours ? now + hours * 3_600_000 : 0 }));
    await logEntry(env, "", "announce", "", "по расписанию: " + it.text, "tg");
    if (admin && env.ADMIN_TG_TOKEN) await atg(env, "sendMessage", { chat_id: admin, text: `📢 Объявление опубликовано по расписанию: «${clean(it.text, 200)}»` });
  }
  if (!admin || !env.ADMIN_TG_TOKEN) return;
  const win = now - 1_800_000;
  const lim = (v, d) => (Number.isInteger(Number(v)) && Number(v) > 0 ? Number(v) : d);
  const reps = (await listAll(env, "rep:")).filter((k) => Number(k.metadata?.t) > win).length;
  const fresh = (await listAll(env, "newu:")).filter((k) => Number(k.name.split(":")[1]) > win).length;
  for (const [kind, n, limit, label] of [["reports", reps, lim(env.SPIKE_REPORTS, 10), "жалоб"], ["users", fresh, lim(env.SPIKE_USERS, 50), "новых пользователей"]]) {
    if (n < limit || (await env.DATA.get(`spike:${kind}`))) continue;
    await env.DATA.put(`spike:${kind}`, "1", { expirationTtl: 10_800 });
    await atg(env, "sendMessage", { chat_id: admin, text: `🚨 Всплеск: ${n} ${label} за последние 30 минут (порог ${limit}).` });
  }
}

const getTpls = async (env) => { const l = await env.DATA.get("tpls", "json"); return Array.isArray(l) ? l.filter((t) => t && typeof t.name === "string" && typeof t.text === "string").slice(0, 10) : []; };

const HELP_TEXT = `Команды администратора:
/menu — быстрые кнопки
/stats — статистика
/reports — жалобы с кнопками
/bans — блокировки с кнопками «Разблокировать»
/log — журнал действий
/find <ссылка или короткое имя профиля> — найти человека (поиска по нику у Steam нет)
/note <SteamID64> [текст] — заметка о человеке (пустой текст удаляет)
/trust и /untrust <SteamID64> — белый список (жалобы не замедляют публикацию)
/who <SteamID64> — всё о человеке: оформление, значок, баллы, блокировка, жалобы
/digest — сводка за сутки (приходит и сама утром); /digest_off и /digest_on — выключить и включить
/ban <SteamID64> [7d|12h] [причина] [+ip] [-dev] — заблокировать (срок необязателен; без причины бот предложит кнопки; по умолчанию и по устройству; +ip добавляет IP на 30 дней)
Вместо SteamID64 везде можно дать ссылку на профиль или короткое имя
/unban <SteamID64> — разблокировать
/wipe <SteamID64> — убрать оформление с сервера
/dismiss <SteamID64> — отклонить жалобы
/grant <SteamID64> [star|clover|owner] — выдать значок (по умолчанию star)
/revoke <SteamID64> — снять значок
/points <SteamID64> <число> — начислить или списать баллы
/announce <часы, 0 — без срока> <текст> — объявление над страницами Steam
/announce_off — убрать объявление
/announce_at <ГГГГ-ММ-ДД> <ЧЧ:ММ> <часы> <текст> — объявление по расписанию (время московское, публикуется в течение 15 минут), /scheduled — список
/tpl — шаблоны текстов с кнопками, /tpl_add Название | текст, /tpl_del <номер>
/poll Вопрос | вариант | вариант | … — создать опрос
/poll_close, /poll_clear — закрыть или убрать опрос
/news Заголовок | текст — новость в лаунчере
/release <версия> <https-ссылка> [заметки] — объявить новую версию`;

const MENU_KB = { inline_keyboard: [
  [{ text: "📊 Статистика", callback_data: "m:stats" }, { text: "⚠️ Жалобы", callback_data: "m:reports" }],
  [{ text: "🚫 Блокировки", callback_data: "m:bans" }, { text: "📜 Журнал", callback_data: "m:log" }],
  [{ text: "📢 Объявление", callback_data: "m:ann" }, { text: "🗳 Опрос", callback_data: "m:poll" }],
] };

const fmtTime = (t) => new Date(t).toLocaleString("ru-RU", { timeZone: "Europe/Moscow", day: "2-digit", month: "2-digit", hour: "2-digit", minute: "2-digit" });

async function tgView(env, origin, chat, what) {
  const say = (text, extra = {}) => atg(env, "sendMessage", { chat_id: chat, text, disable_web_page_preview: true, ...extra });
  if (what === "stats") {
    const r = await tgAdmin(env, origin, "GET", "stats");
    if (!tgOk(r)) return say(tgErr(r));
    const d = r.data;
    return say(`📊 Пользователей: ${d.users} (новых за 7 дней: ${d.newUsers7d})\nОпубликовали оформление: ${d.published}\nПоддержавших: ${d.supporters}\nЗначки: ★ ${d.badges?.star || 0}, 🍀 ${d.badges?.clover || 0}, 👑 ${d.badges?.owner || 0}`);
  }
  if (what === "reports") {
    const r = await tgAdmin(env, origin, "GET", "reports");
    if (!tgOk(r)) return say(tgErr(r));
    const list = (r.data.reports || []).slice(0, 8);
    if (!list.length) return say("Жалоб нет.");
    for (const g of list) await say(await reportText(env, origin, g.id, Object.keys(g.reasons || {})[0], (g.notes || [])[0]), { reply_markup: REPORT_KB(g.id) });
    return;
  }
  if (what === "bans") {
    const r = await tgAdmin(env, origin, "GET", "bans");
    if (!tgOk(r)) return say(tgErr(r));
    const list = (r.data.bans || []).slice(0, 15);
    if (!list.length) return say("Заблокированных нет.");
    return say("🚫 Блокировки (нажмите, чтобы снять):\n" + list.map((b) => `${b.id}${b.reason ? " · " + b.reason : ""}${b.dev ? " · устройство" : ""}${b.ip ? " · IP" : ""}${b.until ? " · до " + fmtTime(b.until) : ""}`).join("\n"),
      { reply_markup: { inline_keyboard: list.map((b) => [{ text: "Разблокировать " + b.id, callback_data: `ub:${b.id}` }]) } });
  }
  if (what === "log") {
    const r = await tgAdmin(env, origin, "GET", "log");
    if (!tgOk(r)) return say(tgErr(r));
    const list = (r.data.log || []).slice(0, 20);
    return say(list.length ? "📜 Последние действия:\n" + list.map((e) => `${fmtTime(e.t)} · ${e.act}${e.target ? " " + e.target : ""}${e.note ? " · " + e.note : ""}${e.via === "tg" ? " · бот" : ""}`).join("\n") : "Журнал пуст.");
  }
  if (what === "ann") {
    const r = await tgAdmin(env, origin, "GET", "announce");
    const a = r.data?.announce;
    return say(a ? `📢 Сейчас: «${a.text}»\n👍 ${a.up}, 👎 ${a.down}\nУбрать: /announce_off` : "Объявления нет. Создать: /announce 24 текст");
  }
  if (what === "poll") {
    const p = await env.DATA.get("poll", "json");
    if (!p) return say("Опроса нет. Создать: /poll Вопрос | вариант | вариант");
    const keys = await listAll(env, `vote:${p.id}:`);
    const counts = p.options.map((_, i) => keys.filter((k) => k.metadata?.o === i).length);
    return say(`🗳 ${p.q}${p.closed ? " (закрыт)" : ""}\n` + p.options.map((o, i) => `${o}: ${counts[i]}`).join("\n"));
  }
}

const banLabel = (b) => `заблокировать ${b.id}${b.hours ? " на " + (b.hours % 24 === 0 ? b.hours / 24 + " дн." : b.hours + " ч.") : ""}${b.reason ? " («" + b.reason + "»)" : ""}${b.device ? " + устройство" : ""}${b.ip ? " + IP" : ""}`;

// Подтверждение опасных действий кнопкой.
async function tgAsk(env, chat, label, action, body) {
  const key = Math.random().toString(36).slice(2, 10);
  await env.DATA.put(`tgpend:${key}`, JSON.stringify({ action, body, label }), { expirationTtl: 300 });
  return atg(env, "sendMessage", { chat_id: chat, text: `Подтвердите: ${label}`, reply_markup: { inline_keyboard: [[{ text: "Да", callback_data: `y:${key}` }, { text: "Нет", callback_data: `n:${key}` }]] } });
}

async function tgCallback(env, origin, cb) {
  const admin = Number(env.TG_ADMIN) || 0;
  const answer = (text) => atg(env, "answerCallbackQuery", { callback_query_id: cb.id, text: text ? clean(text, 190) : undefined });
  if (!admin || cb.from?.id !== admin || !cb.message?.chat || cb.message.chat.id !== admin) { await answer(); return; }
  const chat = admin, mid = cb.message.message_id, isPhoto = Array.isArray(cb.message.photo);
  const old = typeof (isPhoto ? cb.message.caption : cb.message.text) === "string" ? (isPhoto ? cb.message.caption : cb.message.text) : "";
  const finish = (line) => (isPhoto
    ? atg(env, "editMessageCaption", { chat_id: chat, message_id: mid, caption: clean(old + "\n\n" + line, 1000) })
    : atg(env, "editMessageText", { chat_id: chat, message_id: mid, text: clean(old + "\n\n" + line, 3800), disable_web_page_preview: true }));
  const data = String(cb.data || "");
  let m;
  if ((m = /^m:(stats|reports|bans|log|ann|poll)$/.exec(data))) { await answer(); await tgView(env, origin, chat, m[1]); return; }
  if ((m = /^rp:([abd]):(7656119\d{10})$/.exec(data))) {
    const [, k, id] = m;
    await env.DATA.delete(`repmsg:${id}`);
    let line;
    if (k === "d") {
      const r = await tgAdmin(env, origin, "POST", "dismiss", { id });
      line = tgOk(r) ? "❌ Жалобы отклонены" : tgErr(r);
    } else {
      const w = await tgAdmin(env, origin, "POST", "wipe", { id });
      if (!tgOk(w)) line = tgErr(w);
      else if (k === "a") line = "✅ Принято: оформление убрано";
      else {
        const b = await tgAdmin(env, origin, "POST", "ban", { id, reason: "нарушение правил оформления", device: true });
        line = tgOk(b) ? "🚫 Принято: оформление убрано, аккаунт заблокирован" : "Оформление убрано. " + tgErr(b);
      }
    }
    await answer(); await finish(line); return;
  }
  if ((m = /^wh:(7656119\d{10})$/.exec(data))) { await answer(); await tgWho(env, (t, extra) => atg(env, "sendMessage", { chat_id: chat, text: t, disable_web_page_preview: true, ...extra }), m[1]); return; }
  if ((m = /^ap:([yn]):(7656119\d{10})$/.exec(data))) {
    const [, k, id] = m;
    if (k === "y") {
      const r = await tgAdmin(env, origin, "POST", "unban", { id });
      await answer(); await finish(tgOk(r) ? "✅ Апелляция принята, человек разблокирован" : tgErr(r));
    } else {
      await env.DATA.put(`appeal:${id}`, JSON.stringify({ state: "denied", t: Date.now() }), { expirationTtl: 7 * 86400 });
      await answer(); await finish("❌ Апелляция отклонена (повторно написать можно через 7 дней)");
    }
    return;
  }
  if ((m = /^br:([a-z0-9]{8}):(\d)$/.exec(data))) {
    const p = await env.DATA.get(`tgpend:${m[1]}`, "json");
    await env.DATA.delete(`tgpend:${m[1]}`);
    if (!p?.body?.id) { await answer("Время вышло, повторите команду"); return; }
    const reason = REASONS[Number(m[2])] || "";
    const b = { ...p.body, reason };
    await answer();
    await finish(reason ? "Причина: " + reason : "Без причины");
    await tgAsk(env, chat, banLabel(b), "ban", b);
    return;
  }
  if ((m = /^sc:(sched:\d{10,13}:[a-z0-9]{1,6})$/.exec(data))) {
    await env.DATA.delete(m[1]); await answer("Отменено"); await finish("✅ Отменено"); return;
  }
  if ((m = /^tp:([an]):(\d)$/.exec(data))) {
    const t = (await getTpls(env))[Number(m[2])];
    if (!t) { await answer("Шаблон не найден"); return; }
    await answer();
    if (m[1] === "a") await tgAsk(env, chat, `показать объявление на сутки: «${t.text}»`, "announce", { text: t.text, hours: 24 });
    else await tgAsk(env, chat, `опубликовать новость «${t.name}»`, "news", { title: t.name, text: t.text });
    return;
  }
  if ((m = /^bn:(7656119\d{10})$/.exec(data))) { await answer(); await tgAsk(env, chat, `заблокировать ${m[1]} + устройство`, "ban", { id: m[1], reason: "", device: true }); return; }
  if ((m = /^ub:(7656119\d{10})$/.exec(data))) {
    const r = await tgAdmin(env, origin, "POST", "unban", { id: m[1] });
    await answer(tgOk(r) ? "Разблокирован" : tgErr(r)); if (tgOk(r)) await finish("✅ Разблокирован: " + m[1]); return;
  }
  if ((m = /^([yn]):([a-z0-9]{8})$/.exec(data))) {
    const p = await env.DATA.get(`tgpend:${m[2]}`, "json");
    await env.DATA.delete(`tgpend:${m[2]}`);
    if (!p) { await answer("Время вышло, повторите команду"); return; }
    if (m[1] === "n") { await answer(); await finish("Отменено"); return; }
    const r = await tgAdmin(env, origin, "POST", p.action, p.body);
    await answer(); await finish(tgOk(r) ? "✅ Готово" : tgErr(r)); return;
  }
  await answer();
}

const ID_CMDS = new Set(["ban", "unban", "wipe", "dismiss", "grant", "revoke", "points", "who", "find", "note", "trust", "untrust"]);

// Команды администратора. Возвращает true, если команда обработана.
async function tgCommand(env, origin, chat, text) {
  const say = (t, extra = {}) => atg(env, "sendMessage", { chat_id: chat, text: t, disable_web_page_preview: true, ...extra });
  const m = /^\/(\w+)(?:@\w+)?\s*([\s\S]*)$/.exec(text);
  if (!m) return false;
  const name = m[1], rest = m[2].trim(), args = rest.split(/\s+/).filter(Boolean);
  if (ID_CMDS.has(name) && args[0] && !ID.test(args[0])) { const r = await resolveSteam(args[0]); if (r) args[0] = r; }
  const id = args[0] || "";
  const needId = async () => (ID.test(id) ? true : (await say("Укажите SteamID64: 17 цифр, начинается с 7656119"), false));
  const doIt = async (action, body, okText) => { const r = await tgAdmin(env, origin, "POST", action, body); await say(tgOk(r) ? okText : tgErr(r)); return true; };
  switch (name) {
    case "start": await ensureCommands(env); await say("Админ-бот SteamSkin. Меню команд обновлено. /menu — кнопки, /help — список команд.", { reply_markup: MENU_KB }); return true;
    case "who": return (await needId()) ? (await tgWho(env, say, id), true) : true;
    case "digest": await digest(env); return true;
    case "digest_off": await env.DATA.put("digest:off", "1"); await say("Утренняя сводка выключена. /digest_on включит."); return true;
    case "digest_on": await env.DATA.delete("digest:off"); await say("Утренняя сводка включена (около 9:00 по Москве)."); return true;
    case "help": case "menu":
      await ensureCommands(env);
      await say(name === "menu" ? "Меню администратора:" : HELP_TEXT, name === "menu" ? { reply_markup: MENU_KB } : {}); return true;
    case "stats": case "reports": case "bans": case "log": await tgView(env, origin, chat, name); return true;
    case "ban": {
      if (!(await needId())) return true;
      const ip = args.includes("+ip"), dev = !args.includes("-dev");
      let words = args.slice(1).filter((w) => w !== "+ip" && w !== "-dev"), hours = 0;
      const dm = /^(\d{1,4})([hdчд])$/i.exec(words[0] || "");
      if (dm) { hours = Number(dm[1]) * (/^[dд]$/i.test(dm[2]) ? 24 : 1); words = words.slice(1); if (hours < 1 || hours > 8760) { await say("Срок от 1 часа до 365 дней, например 12h или 7d."); return true; } }
      const reason = words.join(" ").slice(0, 100);
      const body = { id, reason, device: dev, ip, ...(hours ? { hours } : {}) };
      if (!reason) {
        const key = Math.random().toString(36).slice(2, 10);
        await env.DATA.put(`tgpend:${key}`, JSON.stringify({ action: "ban", body }), { expirationTtl: 300 });
        const rows = REASONS.map((r, n) => [{ text: r, callback_data: `br:${key}:${n}` }]);
        rows.push([{ text: "Без причины", callback_data: `br:${key}:9` }]);
        await say(`Причина блокировки ${id}?`, { reply_markup: { inline_keyboard: rows } });
        return true;
      }
      await tgAsk(env, chat, banLabel(body), "ban", body);
      return true;
    }
    case "note": {
      if (!(await needId())) return true;
      const text = rest.replace(/^\S+\s*/, "").trim().slice(0, 200);
      if (!text) { await env.DATA.delete(`note:${id}`); await say("Заметка удалена: " + id); }
      else { await env.DATA.put(`note:${id}`, text); await say("📝 Заметка сохранена: " + id); }
      await logEntry(env, "", "note", id, text || "удалена", "tg");
      return true;
    }
    case "trust": case "untrust": {
      if (!(await needId())) return true;
      if (name === "trust") await env.DATA.put(`trusted:${id}`, "1"); else await env.DATA.delete(`trusted:${id}`);
      await logEntry(env, "", name, id, "", "tg");
      await say(name === "trust" ? "✅ В белом списке: " + id : "Убран из белого списка: " + id);
      return true;
    }
    case "find": {
      if (!args[0]) { await say("Формат: /find <ссылка на профиль или короткое имя из адреса steamcommunity.com/id/…>. Искать по отображаемому нику Steam не умеет: у него нет такого поиска."); return true; }
      if (!ID.test(id)) { await say("Не нашёл такой профиль. Нужна ссылка вида steamcommunity.com/id/имя или /profiles/7656…, либо короткое имя из неё."); return true; }
      await tgWho(env, say, id); return true;
    }
    case "announce_at": {
      const m2 = /^(\d{4})-(\d{2})-(\d{2})\s+(\d{1,2}):(\d{2})\s+(\d{1,3})\s+([\s\S]+)$/.exec(rest);
      if (!m2) { await say("Формат: /announce_at 2026-12-31 20:00 24 Текст\nВремя московское, затем число часов показа (0 — без срока) и текст."); return true; }
      const at = Date.UTC(+m2[1], +m2[2] - 1, +m2[3], +m2[4] - 3, +m2[5]);
      const text = clean(m2[7], 200).trim(), hours = Number(m2[6]);
      if (!Number.isFinite(at) || at < Date.now() || at > Date.now() + 366 * 86_400_000) { await say("Время должно быть в будущем, не дальше чем через год."); return true; }
      if (hours > 720 || !text) { await say("Часов показа от 0 до 720, текст не пустой."); return true; }
      if ((await listAll(env, "sched:")).length >= 10) { await say("Уже 10 объявлений в очереди. Отмените лишние: /scheduled"); return true; }
      await env.DATA.put(`sched:${at}:${Math.random().toString(36).slice(2, 6)}`, JSON.stringify({ text, hours }), { metadata: { at }, expirationTtl: Math.max(60, Math.ceil((at - Date.now()) / 1000) + 86400) });
      await say(`🗓 Объявление запланировано на ${fmtTime(at)} по Москве (публикуется в течение 15 минут после этого времени): «${text}»`);
      return true;
    }
    case "scheduled": {
      const list = (await listAll(env, "sched:")).sort((a, b) => (Number(a.metadata?.at) - Number(b.metadata?.at)));
      if (!list.length) { await say("Запланированных объявлений нет."); return true; }
      for (const k of list) { const it = await env.DATA.get(k.name, "json"); await say(`🗓 ${fmtTime(Number(k.metadata?.at))}: «${clean(it?.text, 200)}»${it?.hours ? ", " + it.hours + " ч." : ""}`, { reply_markup: { inline_keyboard: [[{ text: "Отменить", callback_data: `sc:${k.name}` }]] } }); }
      return true;
    }
    case "tpl": {
      const list = await getTpls(env);
      if (!list.length) { await say("Шаблонов нет. Добавить: /tpl_add Название | текст"); return true; }
      for (let n = 0; n < list.length; n++) await say(`${n + 1}. ${list[n].name}\n${list[n].text}`, { reply_markup: { inline_keyboard: [[{ text: "📢 Объявление на сутки", callback_data: `tp:a:${n}` }, { text: "📰 Новостью", callback_data: `tp:n:${n}` }]] } });
      return true;
    }
    case "tpl_add": {
      const parts = rest.split("|").map((x) => x.trim());
      if (!parts[0] || !parts[1]) { await say("Формат: /tpl_add Название | текст (текст до 200 знаков)"); return true; }
      const list = await getTpls(env);
      if (list.length >= 10) { await say("Уже 10 шаблонов. Удалите лишний: /tpl_del <номер>"); return true; }
      list.push({ name: clean(parts[0], 60), text: clean(parts.slice(1).join(" | "), 200) });
      await env.DATA.put("tpls", JSON.stringify(list));
      await say("Шаблон добавлен. /tpl покажет список.");
      return true;
    }
    case "tpl_del": {
      const list = await getTpls(env), n = Number(args[0]) - 1;
      if (!Number.isInteger(n) || !list[n]) { await say("Укажите номер из /tpl."); return true; }
      list.splice(n, 1);
      await env.DATA.put("tpls", JSON.stringify(list));
      await say("Шаблон удалён.");
      return true;
    }
    case "unban": return (await needId()) ? doIt("unban", { id }, "✅ Разблокирован: " + id) : true;
    case "wipe": if (!(await needId())) return true; await tgAsk(env, chat, `убрать оформление ${id} с сервера`, "wipe", { id }); return true;
    case "dismiss": return (await needId()) ? doIt("dismiss", { id }, "❌ Жалобы отклонены: " + id) : true;
    case "revoke": return (await needId()) ? doIt("revoke", { id }, "Значок снят: " + id) : true;
    case "grant": {
      if (!(await needId())) return true;
      const badge = ["star", "clover", "owner"].includes(args[1]) ? args[1] : "star";
      return doIt("grant", { id, badge }, `Значок ${badge} выдан: ${id}`);
    }
    case "points": {
      const n = Number(args[1]);
      if (!(await needId())) return true;
      if (!Number.isInteger(n)) { await say("Формат: /points <SteamID64> <число, минус списывает>"); return true; }
      return doIt("points", { id, amount: n }, `Баллы изменены на ${n}: ${id}`);
    }
    case "announce": {
      const h = Number(args[0]);
      const t = rest.replace(/^\S+\s*/, "");
      if (!Number.isInteger(h) || !t) { await say("Формат: /announce <часы, 0 — без срока> <текст>"); return true; }
      return doIt("announce", { text: t, hours: h }, "📢 Объявление показано");
    }
    case "announce_off": return doIt("announce", { text: "", hours: 0 }, "Объявление убрано");
    case "poll": {
      const parts = rest.split("|").map((x) => x.trim()).filter(Boolean);
      if (parts.length < 3) { await say("Формат: /poll Вопрос | вариант | вариант (до 5 вариантов)"); return true; }
      return doIt("poll", { q: parts[0], options: parts.slice(1) }, "🗳 Опрос создан");
    }
    case "poll_close": return doIt("poll", { close: true }, "Опрос закрыт");
    case "poll_clear": return doIt("poll", { clear: true }, "Опрос убран");
    case "news": {
      const parts = rest.split("|").map((x) => x.trim());
      if (!parts[0]) { await say("Формат: /news Заголовок | текст"); return true; }
      return doIt("news", { title: parts[0], text: parts.slice(1).join(" | ") }, "📰 Новость опубликована");
    }
    case "release": {
      if (!args[0]) return doIt("release", { version: "" }, "Объявление о версии убрано");
      return doIt("release", { version: args[0], url: args[1] || "", notes: args.slice(2).join(" ") }, "Версия объявлена: " + args[0]);
    }
  }
  return false;
}


// Вебхук админ-бота: отдельный бот, отвечает только вашему аккаунту (TG_ADMIN).
async function adminBot(request, env) {
  if (!env.ADMIN_TG_TOKEN || !env.ADMIN_TG_SECRET) return fail(404, "not found");
  if (!same(request.headers.get("x-telegram-bot-api-secret-token") || "", env.ADMIN_TG_SECRET)) return fail(403, "forbidden");
  const raw = await readLimited(request, 65536);
  let u;
  try { u = JSON.parse(new TextDecoder().decode(raw)); } catch { return fail(400, "bad json"); }
  const admin = Number(env.TG_ADMIN) || 0;
  const origin = new URL(request.url).origin;
  if (u?.callback_query) { await tgCallback(env, origin, u.callback_query); return json({ ok: true }); }
  const msg = u?.message;
  if (!admin || !msg || msg.chat?.type !== "private" || msg.from?.id !== admin || typeof msg.text !== "string") return json({ ok: true });
  if (!(await tgCommand(env, origin, msg.chat.id, msg.text))) await atg(env, "sendMessage", { chat_id: msg.chat.id, text: "Не понял команду. /help — список, /menu — кнопки." });
  return json({ ok: true });
}

const STATUS_VIEW = { play: ["🎮", "Играю"], sleep: ["🌙", "Не беспокоить"], work: ["🛠", "Занят"], music: ["🎧", "Слушаю музыку"], afk: ["💤", "Отошёл"], food: ["🍕", "Перекусываю"], fire: ["🔥", "В ударе"], love: ["❤️", "Хорошее настроение"], focus: ["🎯", "Сосредоточен"], study: ["📚", "Учусь"] };
const BADGE_VIEW = { star: "★ Поддержал разработку", clover: "🍀 Розовый клевер", owner: "👑 Владелец SteamSkin" };

async function cardPage(env, id) {
  if (await banned(env, id)) return fail(404, "not found");
  const [p, s] = await Promise.all([env.DATA.get(`profile:${id}`, "json"), env.DATA.get(`sup:${id}`, "json")]);
  if (!p && !s) return fail(404, "not found");
  const img = (kind) => (version(p?.[kind]) ? `url(/v1/image/${id}/${kind}?v=${version(p[kind])})` : "");
  const color = COLOR.test(p?.nameColor) ? p.nameColor : "#ffffff";
  const st = STATUS_VIEW[p?.status];
  const dl = /^https:\/\/[^\s"'<>]+$/.test(env.DOWNLOAD_URL || "") ? env.DOWNLOAD_URL : "";
  const bg = (u) => (u ? `background-image:${u};` : "");
  const html = `<!doctype html><html lang="ru"><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>Визитка SteamSkin</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;background:#0e1420;color:#dbe6f5;font:15px/1.5 "Segoe UI",system-ui,sans-serif}
.card{width:min(560px,94vw);background:#161f31;border-radius:16px;overflow:hidden;box-shadow:0 20px 60px #000a}
.banner{height:130px;background:#223250 center/cover no-repeat}
.stage{position:relative;min-height:170px;background:#1b2838 center/cover no-repeat;display:flex;align-items:center;gap:20px;padding:20px 24px}
.ava{position:relative;width:84px;height:84px;background:#3b4b62;flex:none}
.frame{position:absolute;inset:-11%;width:122%;height:122%;background:center/100% 100% no-repeat}
.nick{font-size:26px;font-weight:600;text-shadow:0 1px 4px #000}
.tag{display:inline-block;margin:2px 8px 0 0;padding:2px 9px;border-radius:99px;background:#0008;font-size:13px;color:#fff}
.body{padding:16px 24px 22px}.id{color:#8fa3c0;font-size:13px;word-break:break-all}
a{color:#6fb6ff}.btn{display:inline-block;margin-top:12px;padding:9px 18px;border-radius:10px;background:#2b6dff;color:#fff;text-decoration:none;font-weight:600}
.how{color:#a9b9d0;font-size:14px}</style>
<main class="card"><div class="banner" style="${bg(img("banner"))}"></div>
<div class="stage" style="${bg(img("background"))}"><div class="ava"><div class="frame" style="${bg(img("frame"))}"></div></div>
<div><div class="nick" style="color:${color}">Профиль SteamSkin</div>${s ? `<span class="tag">${BADGE_VIEW[kindOf(s)]}</span>` : ""}${st ? `<span class="tag">${st[0]} ${st[1]}</span>` : ""}</div></div>
<div class="body"><div class="id">SteamID64: ${id} · <a href="https://steamcommunity.com/profiles/${id}" rel="noopener noreferrer">открыть профиль в Steam</a></div>
<p class="how">Хотите такое же оформление? Установите SteamSkin, откройте вкладку «Наборы», вставьте адрес этой страницы в поле «Визитка профиля» и нажмите «Взять оформление».</p>${dl ? `<a class="btn" href="${dl}" rel="noopener noreferrer">Скачать SteamSkin</a>` : ""}</div></main></html>`;
  return new Response(html, { headers: { "content-type": "text/html; charset=utf-8", "x-content-type-options": "nosniff", "content-security-policy": "default-src 'none'; img-src 'self'; style-src 'unsafe-inline'", "cache-control": "public, max-age=60" } });
}

async function route(request, env) {
  const url = new URL(request.url);
  const path = url.pathname;
  const method = request.method;
  if (!env.SECRET || env.SECRET.length < 32) return fail(500, "SECRET is not configured (32+ characters)");

  if (method === "GET" && path === "/auth/login") return login(url);
  if (method === "GET" && path === "/auth/callback") return callback(env, url, request);

  // Каталог плагинов: владелец кладёт массив в ключ "catalog" (см. make_catalog.py).
  if (method === "GET" && path === "/v1/catalog") {
    const list = await env.DATA.get("catalog", "json");
    return json({
      plugins: (Array.isArray(list) ? list : []).filter((p) => /^[A-Za-z0-9_-]{1,64}$/.test(p?.id)).slice(0, 100).map((p) => ({
        id: p.id, name: clean(p.name, 48), version: clean(p.version, 16), author: clean(p.author, 48), description: clean(p.description, 200),
        matches: (Array.isArray(p.matches) ? p.matches : []).slice(0, 10).map((x) => clean(x, 200)),
      })),
    });
  }
  const pkg = /^\/v1\/catalog\/([A-Za-z0-9_-]{1,64})$/.exec(path);
  if (method === "GET" && pkg) {
    const list = await env.DATA.get("catalog", "json");
    const item = (Array.isArray(list) ? list : []).find((p) => p?.id === pkg[1]);
    if (!item) return fail(404, "not found");
    const files = {};
    for (const [name, body] of Object.entries(item.files || {})) if (typeof body === "string") files[name] = body;
    return json({ files });
  }

  // Данные для кнопки «Поддержать» в приложении.
  if (method === "GET" && path === "/v1/support") {
    const on = !!(env.TG_TOKEN && env.TG_SECRET && /^[A-Za-z0-9_]{3,64}$/.test(env.TG_BOT || ""));
    return json({ bot: on ? env.TG_BOT : "", price: price(env) });
  }
  if (method === "POST" && path === "/tg/webhook") return telegram(request, env);
  if (method === "POST" && path === "/tg/admin") return adminBot(request, env);

  // Новости проекта: владелец кладёт массив в ключ "news".
  if (method === "GET" && path === "/v1/news") {
    const list = await env.DATA.get("news", "json");
    return json({
      news: (Array.isArray(list) ? list : []).slice(0, 20)
        .map((n) => ({ id: Number.isSafeInteger(n?.id) ? n.id : 0, date: clean(n?.date, 20), title: clean(n?.title, 100), text: typeof n?.text === "string" ? n.text.slice(0, 1000) : "", pinned: n?.pinned === true }))
        .filter((n) => n.title),
    });
  }

  if (method === "GET" && path === "/v1/profiles") {
    const ids = [...new Set((url.searchParams.get("ids") || "").split(","))].filter((i) => ID.test(i)).slice(0, 50);
    const profiles = {};
    await Promise.all(ids.map(async (id) => {
      if (await banned(env, id)) return;
      const [p, s] = await Promise.all([env.DATA.get(`profile:${id}`, "json"), env.DATA.get(`sup:${id}`, "json")]);
      // Наружу уходит только факт поддержки, без Telegram-данных.
      if (p || s) profiles[id] = { ...(p || {}), supporter: !!s, badge: s ? kindOf(s) : "" };
    }));
    return json({ profiles });
  }

  let m = /^\/v1\/image\/(7656119\d{10})\/(background|frame|banner)$/.exec(path);
  if (method === "GET" && m) {
    if (await banned(env, m[1])) return fail(404, "not found");
    const data = await env.DATA.get(`img:${m[1]}:${m[2]}`, "arrayBuffer");
    const type = data && imageType(new Uint8Array(data, 0, Math.min(data.byteLength, 16)));
    if (!type) return fail(404, "not found");
    return new Response(data, { headers: { "content-type": type, "x-content-type-options": "nosniff", "content-security-policy": "default-src 'none'", "cache-control": "public, max-age=60" } });
  }

  // Объявление администратора: плашка вверху страниц Steam у всех, у кого стоит мод.
  if (method === "GET" && path === "/v1/announce") {
    const a = await env.DATA.get("announce", "json");
    if (!a || (a.until && a.until < Date.now())) return json({ id: 0, text: "" });
    return json({ id: Number.isSafeInteger(a.id) ? a.id : 0, text: clean(a.text, 200) });
  }

  // Проверка блокировки: лаунчер спрашивает, можно ли этому аккаунту Steam пользоваться модом.
  const ban = /^\/v1\/ban\/(7656119\d{10})$/.exec(path);
  if (method === "GET" && ban) {
    const entry = await env.DATA.get(`ban:${ban[1]}`, "json");
    let yes = !!entry || bannedByVar(env, ban[1]), reason = clean(entry?.reason, 100);
    if (!yes) {
      const hit = await blockedBy(env, request);
      if (hit && !(await isAdmin(env, ban[1]))) { yes = true; reason = hit.reason; }
    }
    const ap = yes ? await env.DATA.get(`appeal:${ban[1]}`, "json") : null;
    return json({ banned: yes, reason: yes ? reason : "", until: yes ? Number(entry?.until) || 0 : 0, appeal: ap?.state === "denied" ? "denied" : ap ? "pending" : "" });
  }
  // Последняя версия мода: её объявляет администратор, лаунчер показывает кнопку обновления.
  if (method === "GET" && path === "/v1/release") {
    const r = await env.DATA.get("release", "json");
    return json({ version: clean(r?.version, 20), url: clean(r?.url, 300), notes: clean(r?.notes, 300) });
  }

  // Страница-визитка: оформление человека на одной странице, со ссылкой для друзей.
  const card = /^\/card\/(7656119\d{10})$/.exec(path);
  if (method === "GET" && card) return cardPage(env, card[1]);

  if (path !== "/v1/me" && !path.startsWith("/v1/me/")) return fail(404, "not found");
  const id = await userOf(env, request);
  if (!id) return fail(401, "login required");
  {
    const hit = await blockedBy(env, request);
    if (hit && path !== "/v1/me/appeal" && !(await isAdmin(env, id))) return fail(403, "banned");
  }
  await touchUser(env, id, request);

  // Результаты жалоб: автор узнаёт, что жалоба рассмотрена (без подробностей).
  if (path === "/v1/me/reports/result" && method === "GET") {
    const list = (await env.DATA.get(`rres:${id}`, "json")) || [];
    if (list.length) await env.DATA.delete(`rres:${id}`);
    return json({ results: list.map((x) => ({ o: x?.o === "accepted" ? "accepted" : "declined", t: Number(x?.t) || 0 })) });
  }
  // Апелляция: заблокированный пишет одно сообщение, оно приходит администратору с кнопками.
  if (path === "/v1/me/appeal" && method === "POST") {
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 2048))); } catch { return fail(400, "bad json"); }
    const text = clean(body?.text, 300).trim();
    if (!text) return fail(400, "напишите, почему блокировку стоит снять");
    const entry = await env.DATA.get(`ban:${id}`, "json");
    const hit = entry ? null : await blockedBy(env, request);
    if (!entry && !hit && !bannedByVar(env, id)) return fail(400, "вы не заблокированы");
    if (await env.DATA.get(`appeal:${id}`)) return fail(429, "обращение уже отправлено, дождитесь ответа");
    await env.DATA.put(`appeal:${id}`, JSON.stringify({ state: "pending", t: Date.now() }), { expirationTtl: 3 * 86400 });
    await notifyAppeal(env, id, entry?.reason || hit?.reason || "", text);
    return json({ ok: true });
  }

  // Удалить свои данные можно всегда.
  if (method === "DELETE" && path === "/v1/me") {
    await Promise.all(["profile:" + id, ...Object.keys(LIMITS).map((k) => `img:${id}:${k}`)].map((k) => env.DATA.delete(k)));
    return json({ ok: true });
  }
  // Баллы, задания и магазин.
  if (path === "/v1/me/quests" && method === "GET") return json(questView(await loadPts(env, id)));
  if (path === "/v1/me/quests" && method === "POST") {
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 512))); } catch { return fail(400, "bad json"); }
    const out = await questClaim(env, id, typeof body?.task === "string" ? body.task : "", body?.year);
    return out instanceof Response ? out : json(out);
  }
  // Опрос от администратора: один голос с аккаунта. Итоги видны проголосовавшим, администратору и после закрытия.
  const pollView = async (poll, me, isAdm) => {
    if (!poll) return json({ poll: null });
    const mine = await env.DATA.get(`vote:${poll.id}:${me}`, "json");
    const voted = Number.isInteger(mine?.o);
    let counts = null, total = 0;
    if (voted || poll.closed || isAdm) {
      counts = poll.options.map(() => 0);
      for (const k of await listAll(env, `vote:${poll.id}:`)) { const o = k.metadata?.o; if (Number.isInteger(o) && o >= 0 && o < counts.length) { counts[o]++; total++; } }
    }
    return json({ poll: { id: poll.id, q: poll.q, options: poll.options, closed: poll.closed === true }, mine: voted ? mine.o : -1, counts, total });
  };
  if (path === "/v1/me/announce/vote" && method === "POST") {
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 256))); } catch { return fail(400, "bad json"); }
    const ann = await env.DATA.get("announce", "json");
    if (!ann || (ann.until && ann.until < Date.now()) || Number(body?.id) !== ann.id) return fail(409, "объявление уже сменилось");
    if (body?.v !== 1 && body?.v !== -1) return fail(400, "голос: 1 или -1");
    await env.DATA.put(`av:${ann.id}:${id}`, "1", { metadata: { v: body.v }, expirationTtl: 30 * 86400 });
    return json({ ok: true });
  }
  if (path === "/v1/me/poll" && method === "GET") return pollView(await env.DATA.get("poll", "json"), id, await isAdmin(env, id));
  if (path === "/v1/me/vote" && method === "POST") {
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 256))); } catch { return fail(400, "bad json"); }
    const poll = await env.DATA.get("poll", "json");
    if (!poll || poll.id !== body?.poll) return fail(404, "опрос уже закончился");
    if (poll.closed) return fail(409, "опрос закрыт");
    if (!Number.isInteger(body?.option) || body.option < 0 || body.option >= poll.options.length) return fail(400, "выберите вариант");
    if (await env.DATA.get(`vote:${poll.id}:${id}`)) return fail(409, "вы уже голосовали");
    await env.DATA.put(`vote:${poll.id}:${id}`, JSON.stringify({ o: body.option }), { metadata: { o: body.option }, expirationTtl: 90 * 86400 });
    return pollView(poll, id, await isAdmin(env, id));
  }
  // Недельный сундук: открывается, когда в одной неделе (пн-вс по Москве) три задания выполнены в 5 днях.
  if (path === "/v1/me/chest" && method === "POST") {
    const r = await loadPts(env, id);
    if (r.chest) return fail(409, "сундук на этой неделе уже открыт");
    if (r.wdays.length < CHEST_DAYS) return fail(400, `нужно выполнить все три задания в ${CHEST_DAYS} днях недели, сейчас ${r.wdays.length}`);
    const rnd = (n) => crypto.getRandomValues(new Uint32Array(1))[0] % n;
    const free = SHOP.filter((i) => !r.owned.includes(i.id));
    let drop;
    if (free.length && rnd(100) < 35) {
      const it = free[rnd(free.length)];
      r.owned.push(it.id);
      drop = { kind: "item", item: it.id, name: it.name };
    } else {
      const n = [60, 80, 100, 150][rnd(4)];
      r.pts += n;
      drop = { kind: "points", points: n };
    }
    r.chest = true;
    await savePts(env, id, r);
    return json({ ...questView(r), chest: drop });
  }
  if (path === "/v1/me/shop/buy" && method === "POST") {
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 512))); } catch { return fail(400, "bad json"); }
    const item = SHOP_BY[body?.item];
    if (!item) return fail(400, "такого предмета нет");
    const r = await loadPts(env, id);
    if (r.owned.includes(item.id)) return fail(409, "уже куплено");
    if (r.pts < item.price) return fail(402, `не хватает баллов: нужно ${item.price}, у вас ${r.pts}`);
    r.pts -= item.price; r.owned.push(item.id);
    await savePts(env, id, r);
    return json(questView(r));
  }
  // Жалоба на оформление другого человека. Одна жалоба от одного человека на одного человека.
  if (method === "POST" && path === "/v1/me/report") {
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 2048))); } catch { return fail(400, "bad json"); }
    const target = body?.id;
    if (!ID.test(target)) return fail(400, "нужен SteamID64");
    if (target === id) return fail(400, "нельзя пожаловаться на себя");
    if (!REPORT_REASONS.includes(body?.reason)) return fail(400, "выберите причину");
    if (await env.DATA.get(`repcd:${id}`)) return fail(429, "подождите минуту перед следующей жалобой");
    if (!(await env.DATA.get(`profile:${target}`))) return fail(404, "у этого человека нет опубликованного оформления");
    await env.DATA.put(`repcd:${id}`, "1", { expirationTtl: 60 });
    await env.DATA.put(`rep:${target}:${id}`, "1", { metadata: { r: body.reason, n: clean(body?.note, 150), t: Date.now() }, expirationTtl: 30 * 86400 });
    const day = Date.now() - 86_400_000;
    if ((await listAll(env, `rep:${target}:`)).filter((k) => Number(k.metadata?.t) > day).length >= SLOW_REPORTS && !(await env.DATA.get(`trusted:${target}`))) await env.DATA.put(`slow:${target}`, "1", { expirationTtl: 86400 });
    await notifyReport(env, new URL(request.url).origin, target, body.reason, clean(body?.note, 150));
    return json({ ok: true });
  }
  // Панель администратора: выдача и снятие значков. Личность подтверждает вход через Steam.
  const adm = /^\/v1\/me\/admin(?:\/(grant|revoke|claim|stats|news|ban|unban|bans|reports|dismiss|wipe|release|points|announce|poll|log))?$/.exec(path);
  if (adm) {
    if (method === "POST" && adm[1] === "claim") {
      if (!(await claimable(env))) return fail(403, "администратор уже назначен");
      await env.DATA.put("owner", id);
      return json({ ok: true });
    }
    const ok = await isAdmin(env, id);
    if (method === "GET" && !adm[1]) {
      if (!ok) return json({ admin: false, claimable: await claimable(env), list: [] });
      const keys = (await env.DATA.list({ prefix: "sup:", limit: 200 })).keys;
      const list = (await Promise.all(keys.map(async (k) => {
        const v = await env.DATA.get(k.name, "json");
        return v && ID.test(k.name.slice(4)) ? { id: k.name.slice(4), badge: kindOf(v), since: v.since || 0, manual: !!v.manual } : null;
      }))).filter(Boolean);
      return json({ admin: true, claimable: false, list });
    }
    if (!ok) return fail(403, "forbidden");
    if (method === "GET" && adm[1] === "stats") {
      const [users, profs, sups] = await Promise.all([listAll(env, "user:"), listAll(env, "profile:"), listAll(env, "sup:")]);
      const badges = { star: 0, clover: 0, owner: 0 };
      for (const k of sups) {
        let b = k.metadata?.badge;
        if (!BADGES.includes(b)) b = kindOf(await env.DATA.get(k.name, "json"));
        badges[b]++;
      }
      const week = Date.now() - 7 * 86_400_000;
      return json({ users: users.length, newUsers7d: users.filter((k) => k.metadata?.first > week).length, published: profs.length, supporters: sups.length, badges });
    }
    if (method === "GET" && adm[1] === "bans") {
      const keys = await listAll(env, "ban:");
      return json({ bans: keys.filter((k) => ID.test(k.name.slice(4))).map((k) => ({ id: k.name.slice(4), reason: clean(k.metadata?.reason, 100), t: Number(k.metadata?.t) || 0, until: Number(k.metadata?.until) || 0, dev: k.metadata?.dev === true, ip: k.metadata?.ip === true })) });
    }
    if (method === "GET" && adm[1] === "reports") {
      const keys = await listAll(env, "rep:");
      const slow = new Set((await listAll(env, "slow:")).map((k) => k.name.slice(5)));
      const by = {};
      for (const k of keys) {
        const m = /^rep:(7656119\d{10}):(7656119\d{10})$/.exec(k.name);
        if (!m) continue;
        const g = (by[m[1]] ||= { id: m[1], count: 0, reasons: {}, notes: [], t: 0 });
        g.count++;
        const r = clean(k.metadata?.r, 30);
        g.reasons[r] = (g.reasons[r] || 0) + 1;
        const n = clean(k.metadata?.n, 150);
        if (n && g.notes.length < 3) g.notes.push(n);
        g.t = Math.max(g.t, Number(k.metadata?.t) || 0);
        g.slow = slow.has(m[1]);
      }
      return json({ reports: Object.values(by).sort((a, b) => b.count - a.count || b.t - a.t).slice(0, 50) });
    }
    if (method === "GET" && adm[1] === "log") {
      const keys = (await listAll(env, "log:")).sort((a, b) => (a.name < b.name ? 1 : -1)).slice(0, 100);
      return json({ log: keys.map((k) => ({ t: Number(k.metadata?.t) || 0, by: clean(k.metadata?.by, 20), act: clean(k.metadata?.act, 20), target: clean(k.metadata?.tgt, 20), note: clean(k.metadata?.note, 80), via: k.metadata?.via === "tg" ? "tg" : "app" })) });
    }
    if (method === "GET" && adm[1] === "announce") {
      const ann = await env.DATA.get("announce", "json");
      if (!ann || (ann.until && ann.until < Date.now())) return json({ announce: null });
      const keys = await listAll(env, `av:${ann.id}:`);
      return json({ announce: { id: ann.id, text: ann.text, until: ann.until || 0, up: keys.filter((k) => k.metadata?.v === 1).length, down: keys.filter((k) => k.metadata?.v === -1).length } });
    }
    if (method === "POST" && adm[1] === "announce") {
      let body;
      try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 1024))); } catch { return fail(400, "bad json"); }
      const text = clean(body?.text, 200).trim();
      if (!text) { await env.DATA.delete("announce"); return json({ ok: true }); }
      const hours = Number(body?.hours);
      if (!Number.isInteger(hours) || hours < 0 || hours > 720) return fail(400, "срок от 1 до 720 часов или 0 (без срока)");
      await env.DATA.put("announce", JSON.stringify({ id: Date.now(), text, until: hours ? Date.now() + hours * 3_600_000 : 0 }));
      return json({ ok: true });
    }
    if (method === "POST" && adm[1] === "poll") {
      let body;
      try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 2048))); } catch { return fail(400, "bad json"); }
      const cur = await env.DATA.get("poll", "json");
      if (body?.clear === true) { await env.DATA.delete("poll"); return json({ ok: true }); }
      if (body?.close === true) {
        if (!cur) return fail(404, "опроса нет");
        await env.DATA.put("poll", JSON.stringify({ ...cur, closed: true }));
        return json({ ok: true });
      }
      const q = clean(body?.q, 120).trim();
      const options = (Array.isArray(body?.options) ? body.options : []).map((o) => clean(o, 60).trim()).filter(Boolean);
      if (!q) return fail(400, "напишите вопрос");
      if (options.length < 2 || options.length > 5) return fail(400, "вариантов ответа от 2 до 5");
      await env.DATA.put("poll", JSON.stringify({ id: Date.now(), q, options, closed: false }));
      return json({ ok: true });
    }
    if (method === "POST" && adm[1] === "points") {
      let body;
      try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 512))); } catch { return fail(400, "bad json"); }
      if (!ID.test(body?.id)) return fail(400, "нужен SteamID64: 17 цифр, начинается с 7656119");
      const n = Number(body?.amount);
      if (!Number.isSafeInteger(n) || n === 0 || Math.abs(n) > 5000) return fail(400, "число баллов от -5000 до 5000, не ноль");
      const r = await loadPts(env, body.id);
      r.pts = Math.max(0, r.pts + n);
      await savePts(env, body.id, r);
      return json({ ok: true, points: r.pts });
    }
    if (method === "POST" && ["ban", "unban", "dismiss", "wipe", "release"].includes(adm[1])) {
      let body;
      try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 2048))); } catch { return fail(400, "bad json"); }
      if (adm[1] === "release") {
        const version = clean(body?.version, 20).trim();
        if (!version) { await env.DATA.delete("release"); return json({ ok: true }); }
        const url = clean(body?.url, 300).trim();
        if (!/^\d{1,3}\.\d{1,3}\.\d{1,3}$/.test(version)) return fail(400, "версия в виде 0.8.0");
        if (!/^https:\/\/[^\s"'<>]+$/.test(url)) return fail(400, "нужна ссылка на скачивание, начинающаяся с https://");
        await env.DATA.put("release", JSON.stringify({ version, url, notes: clean(body?.notes, 300) }));
        return json({ ok: true });
      }
      const target = body?.id;
      if (!ID.test(target)) return fail(400, "нужен SteamID64: 17 цифр, начинается с 7656119");
      const dropReports = async (outcome = "declined") => {
        const keys = await listAll(env, `rep:${target}:`);
        await Promise.all(keys.map((k) => pushResult(env, k.name.split(":")[2], outcome)));
        await Promise.all(keys.map((k) => env.DATA.delete(k.name)));
        await env.DATA.delete(`slow:${target}`); await env.DATA.delete(`slowlast:${target}`);
      };
      if (adm[1] === "ban") {
        if (await isAdmin(env, target)) return fail(400, "администратора заблокировать нельзя");
        const wantDev = body?.device === true || body?.device === "1", wantIp = body?.ip === true || body?.ip === "1";
        const reason = clean(body?.reason, 100);
        const u = await env.DATA.get(`user:${target}`, "json");
        const t = Date.now();
        let dev = false, net = false;
        // Временный бан: «hours» часов, дальше запись исчезает сама.
        const hours = Number(body?.hours);
        const ttl = Number.isInteger(hours) && hours >= 1 && hours <= 8760 ? hours * 3600 : 0;
        const until = ttl ? t + ttl * 1000 : 0;
        if (wantDev && u?.dev) { await env.DATA.put(`bandev:${u.dev}`, JSON.stringify({ reason, t, from: target }), ttl ? { expirationTtl: ttl } : undefined); dev = true; }
        if (wantIp && u?.ip) { await env.DATA.put(`banip:${u.ip}`, JSON.stringify({ reason, t, from: target }), { expirationTtl: ttl ? Math.min(ttl, 30 * 86400) : 30 * 86400 }); net = true; }
        await env.DATA.put(`ban:${target}`, JSON.stringify({ reason, t, dev, ip: net, until }), { metadata: { reason, t, dev, ip: net, until }, ...(ttl ? { expirationTtl: ttl } : {}) });
        await dropReports("accepted");
      } else if (adm[1] === "unban") {
        await env.DATA.delete(`ban:${target}`);
        await env.DATA.delete(`appeal:${target}`);
        // Вместе с человеком снимаются и блокировки его устройства и сети, если их делали из-за него.
        const u = await env.DATA.get(`user:${target}`, "json");
        for (const [pre, h] of [["bandev", u?.dev], ["banip", u?.ip]]) {
          if (!h) continue;
          const e = await env.DATA.get(`${pre}:${h}`, "json");
          if (e && e.from === target) await env.DATA.delete(`${pre}:${h}`);
        }
      } else if (adm[1] === "wipe") {
        await Promise.all([`profile:${target}`, ...Object.keys(LIMITS).map((k) => `img:${target}:${k}`)].map((k) => env.DATA.delete(k)));
        await dropReports("accepted");
      } else {
        await dropReports();
      }
      return json({ ok: true });
    }
    if (adm[1] === "news" && (method === "POST" || method === "DELETE")) {
      let body;
      try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 4096))); } catch { return fail(400, "bad json"); }
      let list = await env.DATA.get("news", "json");
      list = Array.isArray(list) ? list : [];
      if (method === "POST" && body?.pin !== undefined) {
        if (!list.some((n) => n?.id === body.pin)) return fail(404, "новость не найдена");
        list = list.map((n) => (n?.id === body.pin ? { ...n, pinned: body.value === true } : n));
      } else if (method === "POST") {
        const strip = (s, n) => (typeof s === "string" ? s.replace(/[\u0000-\u0008\u000b\u000c\u000e-\u001f\u007f\u202a-\u202e\u2066-\u2069]/g, "").trim().slice(0, n) : "");
        const title = strip(body?.title, 100), text = strip(body?.text, 1000);
        if (!title) return fail(400, "нужен заголовок");
        const date = new Date().toLocaleDateString("ru-RU", { timeZone: "Europe/Moscow" });
        list = [{ id: Date.now(), date, title, text }, ...list].slice(0, 20);
      } else {
        list = list.filter((n) => n?.id !== body?.id);
      }
      list = [...list.filter((n) => n?.pinned), ...list.filter((n) => !n?.pinned)];
      await env.DATA.put("news", JSON.stringify(list));
      return json({ ok: true });
    }
    if (method !== "POST" || !["grant", "revoke"].includes(adm[1])) return fail(405, "method not allowed");
    let body;
    try { body = JSON.parse(new TextDecoder().decode(await readLimited(request, 1024))); } catch { return fail(400, "bad json"); }
    if (!ID.test(body?.id)) return fail(400, "нужен SteamID64: 17 цифр, начинается с 7656119");
    if (adm[1] === "grant") {
      const badge = BADGES.includes(body.badge) ? body.badge : "star";
      const cur = await env.DATA.get(`sup:${body.id}`, "json");
      await env.DATA.put(`sup:${body.id}`, JSON.stringify({ ...(cur || { since: Date.now(), tg: 0, charge: "", amount: 0, manual: true }), badge }), { metadata: { badge } });
    } else await env.DATA.delete(`sup:${body.id}`);
    return json({ ok: true });
  }
  if (await banned(env, id)) return fail(403, "banned");
  if (method !== "PUT") return fail(405, "method not allowed");

  // Пауза между публикациями бережёт дневной лимит записей бесплатного тарифа.
  const old = await env.DATA.get(`profile:${id}`, "json");
  if (old && Date.now() - old.updatedAt < Number(env.COOLDOWN_MS ?? COOLDOWN_MS)) return fail(429, "подождите 30 секунд перед следующей публикацией");

  if (path === "/v1/me") return saveProfile(env, id, request);
  m = /^\/v1\/me\/image\/(background|frame|banner)$/.exec(path);
  if (m) {
    const data = await readLimited(request, LIMITS[m[1]]);
    if (!data) return fail(413, "image is too large");
    if (!imageType(data)) return fail(415, "only PNG, JPG, GIF, WEBP");
    await env.DATA.put(`img:${id}:${m[1]}`, data);
    return json({ v: Date.now() });
  }
  return fail(404, "not found");
}

export default {
  async scheduled(event, env) {
    try {
      if (event?.cron === "0 6 * * *") { if (!(await env.DATA.get("digest:off"))) await digest(env); }
      else await periodic(env);
    } catch (e) { console.error("scheduled", e); }
  },
  async fetch(request, env) {
    try {
      return await routeLogged(request, env);
    } catch (e) {
      console.error(e);
      return fail(500, "server error");
    }
  },
};
