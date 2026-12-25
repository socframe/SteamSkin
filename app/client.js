// Личный фон Steam (магазин, библиотека, настройки) и кнопка мода в окнах клиента.
// image === null — только спросить состояние, строка — применить фон.
(function (expected, client, sig, image, opacity) {
  if (location.href !== expected || !document.body) return null;
  let role = "web";
  if (client) {
    // Остальные окна (вход, уведомления, меню) не изменяются.
    if (document.title === "Steam") role = "main";
    else if (/^(steam settings|settings|настройки( steam)?|налаштування( steam)?)$/i.test(document.title.trim())) role = "settings";
    else return { skip: true };
  }

  if (typeof image === "string") {
    let style = document.getElementById("steamskin-backdrop");
    if (!style) {
      style = document.createElement("style");
      style.id = "steamskin-backdrop";
      document.head.appendChild(style);
    }
    // Слой поверх окна в режиме lighten: картинка видна на тёмных местах, клики проходят сквозь него.
    style.textContent = /^data:image\/(png|jpeg|gif|webp);base64,[A-Za-z0-9+/=]+$/.test(image)
      ? `html::after { content: ""; position: fixed; inset: 0; pointer-events: none; z-index: 2147483645; background: url("${image}") center / cover no-repeat; opacity: ${Number(opacity) / 100}; mix-blend-mode: lighten; }`
      : "";
    style.dataset.sig = sig;
  }

  let clicked = false;
  if (role !== "web") {
    let b = document.getElementById("steamskin-button");
    if (!b) {
      b = document.createElement("button");
      b.id = "steamskin-button";
      b.type = "button";
      b.textContent = "SteamSkin";
      const place = role === "main" ? "top:5px;left:50%;transform:translateX(-50%)" : "left:12px;bottom:12px";
      b.style.cssText = "position:fixed;" + place + ";z-index:2147483646;-webkit-app-region:no-drag;padding:4px 14px;border:0;border-radius:4px;background:#4cb4ff;color:#06121d;font:600 12px sans-serif;cursor:pointer";
      b.addEventListener("click", (e) => { if (e.isTrusted) b.dataset.open = "1"; });
      document.body.appendChild(b);
    }
    clicked = b.dataset.open === "1";
    delete b.dataset.open;
  }
  const style = document.getElementById("steamskin-backdrop");
  return { skip: false, sig: style ? style.dataset.sig : "off", clicked };
})
