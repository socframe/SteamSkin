// Жидкое стекло: блоки профиля становятся полупрозрачными, фон профиля виден почти целиком.
// Меняется только то, как профиль выглядит у вас на экране. После смены настроек обновите страницу (F5).
const CONFIG = { opacity: 8, blur: 10, tint: "светлое", radius: 16, shadow: true, ...(typeof steamskin !== "undefined" ? steamskin.settings : {}) };
const num = (v, lo, hi, d) => { v = Number(v); return Number.isFinite(v) ? Math.min(hi, Math.max(lo, v)) : d; };

const alpha = num(CONFIG.opacity, 0, 60, 8) / 100;
const blur = num(CONFIG.blur, 0, 40, 10);
const radius = num(CONFIG.radius, 0, 40, 16);
const rgb = CONFIG.tint === "тёмное" ? "0,0,0" : "255,255,255";
const fill = CONFIG.tint === "без оттенка" ? "transparent" : `rgba(${rgb},${alpha})`;
const edge = CONFIG.tint === "без оттенка" ? "rgba(255,255,255,.12)" : `rgba(255,255,255,${Math.min(0.45, 0.12 + alpha)})`;
const filter = blur > 0 ? `blur(${blur}px) saturate(1.4)` : "none";

// Основные блоки профиля: шапка, колонки, витрины, комментарии, блок «в игре».
const GLASS = [
  ".profile_header_bg", ".profile_customization", ".profile_rightcol .profile_item_links",
  ".profile_rightcol .profile_group_links", ".profile_comment_area", ".profile_in_game",
  ".profile_leftcol .profile_recentgame_header", ".profile_badges", ".profile_xp_block",
  ".responsive_count_link_area", ".profile_friend_links", ".profile_topfriends", ".profile_awards",
].join(", ");
// Внутренние слои Steam, у которых свои тёмные фоны: делаем их прозрачными, чтобы не затемняли фон дважды.
const CLEAR = [
  ".profile_content", ".profile_content_inner", ".profile_header_bg_texture", ".profile_customization_area",
  ".profile_leftcol", ".profile_rightcol", ".profile_header", ".profile_header_content", ".profile_customization_header",
  ".profile_summary", ".commentthread_comment_container", ".commentthread_entry_quotebox", ".commentthread_header",
].join(", ");

const css = `
${CLEAR} { background: transparent !important; box-shadow: none !important; }
.profile_page .profile_content::before, .profile_page .profile_content::after { display: none !important; }
${GLASS} {
  background: ${fill} !important;
  -webkit-backdrop-filter: ${filter};
  backdrop-filter: ${filter};
  border: 1px solid ${edge} !important;
  border-radius: ${radius}px !important;
  box-shadow: 0 8px 32px rgba(0,0,0,.18), inset 0 1px 0 rgba(255,255,255,.25) !important;
}
.profile_customization { margin-bottom: 14px !important; padding: 10px 12px !important; }
.profile_header_bg { margin-bottom: 14px !important; overflow: hidden; }
${CONFIG.shadow === false ? "" : `.profile_page .profile_content, .profile_page .profile_header, .profile_page .profile_customization {
  text-shadow: 0 1px 3px rgba(0,0,0,.65);
}`}
`;

const style = document.createElement("style");
style.id = "steamskin-liquid-glass";
style.textContent = css;
(document.head || document.documentElement).append(style);
