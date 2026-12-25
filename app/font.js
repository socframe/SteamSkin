// Шрифт для страниц Steam. css === "" — убрать шрифт.
(function (expected, client, css) {
  if (location.href !== expected || !document.head) return;
  if (client && !(document.title === "Steam" || /^(steam settings|settings|настройки( steam)?|налаштування( steam)?)$/i.test(document.title.trim()))) return;
  let style = document.getElementById("steamskin-font");
  if (!css) { if (style) style.remove(); return; }
  if (!style) {
    style = document.createElement("style");
    style.id = "steamskin-font";
    document.head.appendChild(style);
  }
  if (style.textContent !== css) style.textContent = css;
})
