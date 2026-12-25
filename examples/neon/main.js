// Неон: цвет свечения хранится в одной переменной CSS, которая плавно меняется сама.
// После смены настроек обновите страницу (F5).
const CONFIG = { mode: "радужный", color1: "#00e5ff", color2: "#ff2bd6", speed: 6, power: 100, avatar: true, blocks: true, buttons: true, nick: false, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const num = (v, lo, hi, d) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : d; };
const hex = (v, d) => (/^#[0-9a-fA-F]{6}$/.test(String(v).trim()) ? String(v).trim() : d);
const speed = num(CONFIG.speed, 2, 30, 6);
const k = num(CONFIG.power, 20, 200, 100) / 100;
const MODE = ["радужный", "один цвет", "два цвета"].includes(CONFIG.mode) ? CONFIG.mode : "радужный";
const c1 = hex(CONFIG.color1, "#00e5ff"), c2 = hex(CONFIG.color2, "#ff2bd6");

// Свойство --neon объявляем как цвет, чтобы браузер плавно перетекал между значениями.
let anim, base;
if (MODE === "радужный") {
  base = "hsl(0 100% 60%)";
  anim = `@keyframes steamskin-neon { 0%{--neon:hsl(0 100% 60%)} 17%{--neon:hsl(60 100% 55%)} 33%{--neon:hsl(120 100% 50%)} 50%{--neon:hsl(180 100% 50%)} 67%{--neon:hsl(240 100% 65%)} 83%{--neon:hsl(300 100% 60%)} 100%{--neon:hsl(360 100% 60%)} }`;
} else if (MODE === "два цвета") {
  base = c1;
  anim = `@keyframes steamskin-neon { 0%,100%{--neon:${c1}} 50%{--neon:${c2}} }`;
} else {
  base = c1; anim = "";
}

const px = (n) => `${Math.round(n * k)}px`;
const glow = (a, b) => `0 0 ${px(a)} var(--neon), 0 0 ${px(b)} var(--neon)`;
const parts = [];
if (CONFIG.avatar !== false) parts.push(`.playerAvatar.profile_header_size, .profile_header .playerAvatar { box-shadow: ${glow(8, 22)} !important; border-radius: 4px; }`);
if (CONFIG.blocks !== false) parts.push(`.profile_customization, .profile_comment_area, .profile_rightcol .profile_item_links, .profile_header_bg { border: 1px solid var(--neon) !important; box-shadow: ${glow(6, 16)} !important; border-radius: 6px; }`);
if (CONFIG.buttons !== false) parts.push(`.btn_green_white_innerfade:hover, .btn_blue_steamui:hover, .btn_medium:hover, .btn_profile_action:hover, .btn_green_steamui:hover, .btnv6_blue_hoverfade:hover { box-shadow: ${glow(6, 14)} !important; }`);
if (CONFIG.nick === true) parts.push(`.profile_header .actual_persona_name { text-shadow: 0 0 ${px(6)} var(--neon), 0 0 ${px(14)} var(--neon) !important; }`);

const css = `@property --neon { syntax: "<color>"; inherits: true; initial-value: ${base}; }
${anim}
:root { --neon: ${base}; ${anim ? `animation: steamskin-neon ${speed}s linear infinite;` : ""} }
${parts.join("\n")}`;

const style = document.createElement("style");
style.id = "steamskin-neon";
style.textContent = css;
(document.head || document.documentElement).append(style);
