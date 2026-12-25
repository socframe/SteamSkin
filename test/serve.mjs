// Тестовый запуск worker.js в Node с хранилищем в памяти. Steam подменён.
import http from "node:http";
import worker, { makeToken } from "./worker.mjs";
const store = new Map();
const pk = (id, files) => ({ id, name: id, version: "1.0", author: "tester", description: "d", matches: ["https://steamcommunity.com/*"], files });
store.set("catalog", JSON.stringify([
  pk("hello", { "plugin.json": JSON.stringify({ name: "Hello", version: "1.0", matches: ["https://steamcommunity.com/*"], js: "m.js" }), "m.js": "window.helloPlugin = 1;" }),
  pk("evil", { "plugin.json": JSON.stringify({ name: "Evil", matches: ["*"], js: "../escape.js" }), "../escape.js": "x" }),
  pk("../bad", { "plugin.json": "{}" }),
]));
store.set("news", JSON.stringify([{ date: "02.12.2026", title: "Новость с сервера", text: "<img src=x onerror=alert(1)>" }, { text: "без заголовка" }]));
const tgCalls = [];
let tgMid = 100;
const meta = new Map();
const env = { SECRET: "test-secret-0123456789-0123456789-abcdef", BANNED: "76561198000000666", TG_TOKEN: "123:TEST", TG_SECRET: "hook-secret", ADMIN_TG_TOKEN: "456:ADMIN", ADMIN_TG_SECRET: "admin-secret", TG_BOT: "SteamSkinTestBot", TG_ADMIN: "555", TG_PRICE: "150", ADMINS: "76561198000000001, 76561198000000002", DATA: {
  async get(k, type) { const v = store.get(k); if (v === undefined) return null;
    if (type === "json") return JSON.parse(v);
    if (type === "arrayBuffer") return v.buffer.slice(v.byteOffset, v.byteOffset + v.byteLength);
    return v; },
  async put(k, v, o) { store.set(k, typeof v === "string" ? v : new Uint8Array(v)); if (o?.metadata) meta.set(k, o.metadata); else meta.delete(k); },
  async delete(k) { store.delete(k); meta.delete(k); },
  async list({ prefix }) { return { keys: [...store.keys()].filter((k) => k.startsWith(prefix)).map((name) => ({ name, metadata: meta.get(name) })), list_complete: true }; },
}};
globalThis.fetch = async (u, o) => {
  if (String(u).startsWith("https://api.telegram.org/")) { tgCalls.push({ method: String(u).split("/").pop(), bot: String(u).split("/")[3], body: JSON.parse(o.body) }); return new Response(JSON.stringify({ ok: true, result: { message_id: ++tgMid } })); }
  const sc = /^https:\/\/steamcommunity\.com\/(id|profiles)\/([^/]+)\/\?xml=1$/.exec(String(u));
  if (sc) {
    if (sc[1] === "id") return new Response(sc[2] === "testvanity" ? "<profile><steamID64>76561198000000303</steamID64></profile>" : "<response><error><![CDATA[The specified profile could not be found.]]></error></response>");
    return new Response(`<profile><steamID64>${sc[2]}</steamID64><steamID><![CDATA[Ник ${sc[2].slice(-3)}]]></steamID></profile>`);
  }
  return new Response(o.body.includes("openid.sig=good") ? "ns:x\nis_valid:true\n" : "is_valid:false\n");
};
http.createServer(async (req, res) => {
  const fr = /^\/profiles\/(\d{17})\/friends\/$/.exec(req.url);
  if (fr) return res.end(fr[1] === "76561198000000013" ? "<html>Список друзей скрыт</html>" : ["76561198000000001", "76561198000000004", "76561198000000055", fr[1]].map((i) => `<div class="friend_block_v2 persona online" data-steamid="${i}"></div>`).join(""));
  const nm = /^\/profiles\/(\d{17})\/\?xml=1(?:&l=english)?$/.exec(req.url);
  if (nm) return res.end(`<profile><steamID64>${nm[1]}</steamID64><memberSince>${nm[1].endsWith("02") ? new Date(Date.now() + 3 * 3600e3).toLocaleString("en-US", { month: "long", day: "numeric", timeZone: "UTC" }) + ", 2012" : "August 3, 2012"}</memberSince><steamID><![CDATA[Друг ${nm[1].slice(-2)} &amp; Ко]]></steamID></profile>`);
  if (req.url.startsWith("/id/")) return res.end(req.url.startsWith("/id/vasya/") ? "<profile><steamID64>76561198000000042</steamID64></profile>" : "<response><error>no</error></response>");
  if (req.url.startsWith("/test/env?")) { const q = new URL(req.url, "http://x").searchParams; env.ADMINS = q.get("admins") ?? env.ADMINS; if (q.has("spike")) { env.SPIKE_REPORTS = q.get("spike") || undefined; env.SPIKE_USERS = q.get("spike") || undefined; } if (q.has("cooldown")) env.COOLDOWN_MS = q.get("cooldown") === "" ? undefined : Number(q.get("cooldown")); if (q.get("resetOwner")) store.delete("owner"); return res.end("ok"); }
  if (req.url.startsWith("/test/pts?")) {
    const q = new URL(req.url, "http://x").searchParams, t = new Date(Date.now() + 3 * 3600e3);
    const dn = Math.floor(Date.UTC(t.getUTCFullYear(), t.getUTCMonth(), t.getUTCDate()) / 86400000), week = Math.floor((dn + 3) / 7), mon = week * 7 - 3;
    const r = JSON.parse(store.get("pts:" + q.get("id")) || "{}");
    r.week = week; r.chest = false; r.wdays = [...Array(Number(q.get("n"))).keys()].map((i) => new Date((mon + i) * 86400000).toISOString().slice(0, 10));
    store.set("pts:" + q.get("id"), JSON.stringify(r)); return res.end("ok");
  }
  if (req.url.startsWith("/test/sched?")) { const q = new URL(req.url, "http://x").searchParams; await env.DATA.put(`sched:${q.get("at")}:test`, JSON.stringify({ text: q.get("text"), hours: Number(q.get("hours")) }), { metadata: { at: Number(q.get("at")) } }); return res.end("ok"); }
  if (req.url.startsWith("/test/cron")) { await worker.scheduled({ cron: req.url.includes("p=1") ? "*/15 * * * *" : "0 6 * * *" }, env); return res.end("ok"); }
  if (req.url === "/test/tgcalls") return res.end(JSON.stringify(tgCalls.splice(0)));
  if (req.url.startsWith("/test/token/")) return res.end(await makeToken(env, req.url.split("/").pop()));
  const chunks = []; for await (const c of req) chunks.push(c);
  const body = Buffer.concat(chunks);
  const r = await worker.fetch(new Request("http://" + req.headers.host + req.url, { method: req.method, headers: req.headers, body: body.length ? body : undefined }), env);
  res.writeHead(r.status, Object.fromEntries(r.headers)); res.end(Buffer.from(await r.arrayBuffer()));
}).listen(8787, "127.0.0.1");
