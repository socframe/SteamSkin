import io, json, os, shutil, ssl, subprocess, sys, tempfile, threading, time, urllib.request, urllib.error, urllib.parse
from datetime import datetime, timezone
from http.server import BaseHTTPRequestHandler, ThreadingHTTPServer
from PIL import Image, ImageDraw
from playwright.sync_api import sync_playwright

root = os.path.dirname(os.path.dirname(os.path.abspath(__file__)))
tmp = tempfile.mkdtemp()
A, B = "76561198000000001", "76561198000000002"
API = "http://127.0.0.1:8787"
for k in ("http_proxy", "https_proxy", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "all_proxy"): os.environ.pop(k, None)
fails = []
def check(name, ok):
    print(("OK   " if ok else "FAIL ") + name)
    if not ok: fails.append(name)

shutil.copy(f"{root}/server/worker.js", f"{tmp}/worker.mjs"); shutil.copy(f"{root}/test/serve.mjs", f"{tmp}/serve.mjs")
subprocess.run(["go", "build", "-o", f"{tmp}/steamskin", "."], cwd=f"{root}/app", check=True)
subprocess.run(["openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "1", "-subj", "/CN=steamcommunity.com",
                "-keyout", f"{tmp}/k.pem", "-out", f"{tmp}/c.pem"], check=True, capture_output=True)

def page(pid, me):
    return f"""<!doctype html><meta charset=utf-8><body class="profile_page" style="background:#1b2838;color:#ccc;font-family:sans-serif">
<script>window.g_steamID="{me}";window.g_rgProfileData={{steamid:"{pid}"}};</script>
<div class="no_header profile_page" style="width:900px;height:420px;padding:30px">
<div class="profile_header_bg"><div class="profile_header"><div class="profile_header_content">
<div class="playerAvatar" style="width:164px;height:164px;margin:20px"><div class="playerAvatarAutoSizeInner" style="width:164px;height:164px"><div class="profile_avatar_frame"></div><img style="width:164px;height:164px;background:#567"></div></div>
<div class="persona_name" style="overflow:hidden;height:40px"><span class="actual_persona_name" style="font-size:28px">Alice</span></div></div></div>
<a class="commentthread_author_link" data-miniprofile="{int(A)-76561197960265728}"><bdi>Alice в комментарии</bdi></a></div></div>"""

class H(BaseHTTPRequestHandler):
    def log_message(self, *a): pass
    def do_GET(self):
        self.send_response(200)
        self.send_header("Content-Type", "text/html")
        self.send_header("Content-Security-Policy", "default-src blob: data: https: 'unsafe-inline' 'unsafe-eval'; object-src 'none'")
        self.end_headers(); self.wfile.write(page(A, B).encode())
srv = ThreadingHTTPServer(("127.0.0.1", 8443), H)
ctx = ssl.SSLContext(ssl.PROTOCOL_TLS_SERVER); ctx.load_cert_chain(f"{tmp}/c.pem", f"{tmp}/k.pem")
srv.socket = ctx.wrap_socket(srv.socket, server_side=True)
threading.Thread(target=srv.serve_forever, daemon=True).start()

procs = [subprocess.Popen(["node", f"{tmp}/serve.mjs"])]
time.sleep(1)
def http(method, url, body=None, headers={}):
    class NoRedirect(urllib.request.HTTPRedirectHandler):
        def redirect_request(self, *a): return None
    try:
        r = urllib.request.build_opener(NoRedirect).open(urllib.request.Request(url, data=body, method=method, headers=headers), timeout=10)
        return r.status, r.read(), r.headers
    except urllib.error.HTTPError as e:
        return e.code, e.read(), e.headers

def start_app(name, me, extra):
    d = f"{tmp}/{name}"; os.makedirs(d + "/plugins")
    shutil.copytree(f"{root}/examples/rounded-avatars", d + "/plugins/rounded-avatars")
    shutil.copytree(f"{root}/examples/visual-hours", d + "/plugins/visual-hours")
    shutil.copytree(f"{root}/examples/price-convert", d + "/plugins/price-convert")
    shutil.copytree(f"{root}/examples/hotkeys", d + "/plugins/hotkeys")
    token = http("GET", f"{API}/test/token/{me}")[1].decode()
    cfg = {"apiUrl": API, "token": token, "steamId": me, "debugPort": 9333, "showOthers": True, "enabledPlugins": [], "hidden": [], **extra}
    json.dump(cfg, open(d + "/config.json", "w"))
    p = subprocess.Popen([f"{tmp}/steamskin"], env={**os.environ, "STEAMSKIN_DIR": d, "STEAMSKIN_NO_WINDOW": "1", "STEAMSKIN_COMMUNITY": API}, stdout=open(d + "/out.txt", "w")); procs.append(p)
    for _ in range(50):
        if os.path.exists(d + "/instance.json"): break
        time.sleep(0.1)
    inst = json.load(open(d + "/instance.json"))
    def call(method, path, body=None):
        s, b, _ = http(method, f"http://127.0.0.1:{inst['port']}{path}", body, {"X-Key": inst["key"]})
        return s, json.loads(b)
    return p, call, inst, d, token

try:
    # Пользователь A оформляет профиль и публикует.
    bg = Image.new("RGB", (900, 480)); dr = ImageDraw.Draw(bg)
    for y in range(480): dr.line([(0, y), (900, y)], fill=(40 + y // 4, 20, 110))
    b1 = io.BytesIO(); bg.save(b1, "PNG")
    fr = Image.new("RGBA", (224, 224)); ImageDraw.Draw(fr).ellipse([4, 4, 219, 219], outline=(255, 190, 40, 255), width=14)
    b2 = io.BytesIO(); fr.save(b2, "PNG")
    pa, a, _, _, tokenA = start_app("a", A, {"nameColor": "#ff3366", "publishPlugins": True, "enabledPlugins": ["rounded-avatars"], "debugPort": 9999})
    check("загрузка фона", a("PUT", "/api/image/background", b1.getvalue())[0] == 200)
    check("загрузка рамки", a("PUT", "/api/image/frame", b2.getvalue())[0] == 200)
    bn = Image.new("RGB", (948, 200), (20, 150, 140)); ImageDraw.Draw(bn).text((40, 90), "BANNER", fill="white")
    b3 = io.BytesIO(); bn.save(b3, "PNG")
    check("загрузка баннера", a("PUT", "/api/image/banner", b3.getvalue())[0] == 200)
    wall = Image.new("RGB", (900, 600), (10, 10, 20)); dw = ImageDraw.Draw(wall)
    for x in range(0, 900, 90): dw.ellipse([x, 100 + x % 270, x + 130, 230 + x % 270], fill=(200, 60, 180))
    b4 = io.BytesIO(); wall.save(b4, "PNG")
    check("загрузка фона Steam", a("PUT", "/api/image/client", b4.getvalue())[0] == 200)
    check("не-картинка отклонена", a("PUT", "/api/image/frame", b"<svg/>")[0] == 400)
    check("неизвестный статус отклонён", a("POST", "/api/settings", json.dumps({"status": "hack"}).encode())[0] == 400)
    check("статус выбран", a("POST", "/api/settings", json.dumps({"status": "play"}).encode())[0] == 200)
    r = a("POST", "/api/publish"); check(f"публикация {r}", r[0] == 200)
    r = a("POST", "/api/publish"); check("повтор раньше 30 с отклонён", r[0] == 400 and "429" in r[1]["error"])
    a("POST", "/api/quit"); pa.wait(timeout=5); check("выключение мода", pa.returncode == 0)

    # Сервер.
    prof = json.loads(http("GET", f"{API}/v1/profiles?ids={A},{B},junk")[1])["profiles"]
    check("профиль на сервере", list(prof) == [A] and prof[A]["nameColor"] == "#ff3366" and prof[A]["background"] > 0 and prof[A]["banner"] > 0)
    check("личный фон Steam не публикуется", "client" not in prof[A] and http("GET", f"{API}/v1/image/{A}/client")[0] == 404)
    check("без токена нельзя", http("PUT", f"{API}/v1/me", b"{}")[0] == 401)
    check("подделанный токен", http("PUT", f"{API}/v1/me", b"{}", {"Authorization": "Bearer " + tokenA.replace(A, B)})[0] == 401)
    bad = http("GET", f"{API}/test/token/76561198000000666")[1].decode()
    check("бан", http("PUT", f"{API}/v1/me", b"{}", {"Authorization": "Bearer " + bad})[0] == 403)
    tB = http("GET", f"{API}/test/token/{B}")[1].decode()
    check("большой файл отклонён", http("PUT", f"{API}/v1/me/image/frame", b"\x89PNG\r\n\x1a\n" + b"0" * (1 << 20), {"Authorization": "Bearer " + tB})[0] == 413)

    gif = lambda n: b"GIF89a" + b"0" * (n - 6)
    check("гифка 6 МБ принимается как фон профиля", http("PUT", f"{API}/v1/me/image/background", gif(6 << 20), {"Authorization": "Bearer " + tB})[0] == 200)
    check("файл больше 7 МБ отклонён", http("PUT", f"{API}/v1/me/image/background", gif(7 * (1 << 20) + 1), {"Authorization": "Bearer " + tB})[0] == 413)

    # Значок поддержки: оплата Telegram Stars (Telegram подменён).
    hook = lambda u, secret="hook-secret": http("POST", f"{API}/tg/webhook", json.dumps(u).encode(), {"X-Telegram-Bot-Api-Secret-Token": secret, "Content-Type": "application/json"})
    calls = lambda: json.loads(http("GET", f"{API}/test/tgcalls")[1])
    check("бот: Stars включены в /v1/support", json.loads(http("GET", f"{API}/v1/support")[1]) == {"bot": "SteamSkinTestBot", "price": 150})
    check("вебхук без секрета отклонён", hook({"message": {}}, "wrong")[0] == 403 and http("POST", f"{API}/tg/webhook", b"{}")[0] == 403)
    user = lambda text=None, **kw: {"message": {"chat": {"id": 777, "type": "private"}, "from": {"id": 777, "username": "buyer"}, **({"text": text} if text else {}), **kw}}
    hook(user("/start s" + A)); c1 = calls()
    check("/start выдаёт счёт на 150 Stars", len(c1) == 1 and c1[0]["method"] == "sendInvoice" and c1[0]["body"]["currency"] == "XTR" and c1[0]["body"]["prices"][0]["amount"] == 150 and c1[0]["body"]["payload"] == "sup:" + A)
    hook(user("/start sevil")); check("чужой формат /start не даёт счёт", [x["method"] for x in calls()] == ["sendMessage"])
    pre = lambda **kw: {"pre_checkout_query": {"id": "q1", "from": {"id": 777}, "currency": "XTR", "total_amount": 150, "invoice_payload": "sup:" + A, **kw}}
    hook(pre()); check("pre_checkout принят", calls()[0]["body"]["ok"] is True)
    hook(pre(total_amount=1)); check("неверная сумма отклонена", calls()[0]["body"]["ok"] is False)
    hook(pre(invoice_payload="sup:76561198000000666")); check("забаненный профиль отклонён", calls()[0]["body"]["ok"] is False)
    paid = lambda **kw: user(successful_payment={"currency": "XTR", "total_amount": 150, "invoice_payload": "sup:" + A, "telegram_payment_charge_id": "ch1", **kw})
    hook(paid(total_amount=5)); calls()
    check("неверная сумма не даёт значок", json.loads(http("GET", f"{API}/v1/profiles?ids={A}")[1])["profiles"].get(A, {}).get("supporter") is not True)
    hook(paid()); calls()
    pr = json.loads(http("GET", f"{API}/v1/profiles?ids={A}")[1])["profiles"][A]
    check("после оплаты supporter=true без лишних данных", pr["supporter"] is True and "tg" not in pr and "charge" not in pr and pr["nameColor"] == "#ff3366")
    hook(paid()); hook(user("/start s" + A)); check("повтор оплаты и /start не ломают, второй счёт не выдаётся", "sendInvoice" not in [x["method"] for x in calls()])
    admin = lambda text: hook({"message": {"chat": {"id": 555, "type": "private"}, "from": {"id": 555}, "text": text}})
    admin("/grant " + B); calls()
    check("админ выдал значок вручную", json.loads(http("GET", f"{API}/v1/profiles?ids={B}")[1])["profiles"][B]["supporter"] is True)
    admin("/revoke " + B); calls()
    check("админ снял значок", B not in json.loads(http("GET", f"{API}/v1/profiles?ids={B}")[1])["profiles"])
    hook(user("/grant " + B)); calls()
    check("чужой не может выдавать значки", B not in json.loads(http("GET", f"{API}/v1/profiles?ids={B}")[1])["profiles"])
    admin("/refund " + A); rc = calls()
    check("возврат Stars снимает значок", any(x["method"] == "refundStarPayment" and x["body"]["telegram_payment_charge_id"] == "ch1" and x["body"]["user_id"] == 777 for x in rc)
          and json.loads(http("GET", f"{API}/v1/profiles?ids={A}")[1])["profiles"][A]["supporter"] is False)
    hook(paid()); calls()
    check("A снова с значком для проверки вида", json.loads(http("GET", f"{API}/v1/profiles?ids={A}")[1])["profiles"][A]["supporter"] is True)

    C = "76561198000000003"
    tC = http("GET", f"{API}/test/token/{C}")[1].decode()
    adm = lambda act, i, badge="star", tok=None: http("POST", f"{API}/v1/me/admin/{act}", json.dumps({"id": i, "badge": badge}).encode(), {"Authorization": "Bearer " + (tok or tokenA)})
    prof1 = lambda i: json.loads(http("GET", f"{API}/v1/profiles?ids={i}")[1])["profiles"].get(i)
    check("не администратор не может выдать значок", adm("grant", B, tok=tC)[0] == 403 and http("POST", f"{API}/v1/me/admin/grant", b"{}")[0] == 401)
    check("не администратор не видит панель", json.loads(http("GET", f"{API}/v1/me/admin", None, {"Authorization": "Bearer " + tC})[1]) == {"admin": False, "claimable": False, "list": []})
    check("неверный SteamID отклонён", adm("grant", "123")[0] == 400)
    check("администратор выдаёт клевер", adm("grant", C, "clover")[0] == 200 and prof1(C)["badge"] == "clover" and prof1(C)["supporter"] is True)
    check("список значков у администратора", any(x["id"] == C and x["badge"] == "clover" for x in json.loads(http("GET", f"{API}/v1/me/admin", None, {"Authorization": "Bearer " + tokenA})[1])["list"]))
    check("неизвестный вид значка становится звездой", adm("grant", C, "evil")[0] == 200 and prof1(C)["badge"] == "star")
    check("администратор выдаёт значок владельца", adm("grant", C, "owner")[0] == 200 and prof1(C)["badge"] == "owner")
    check("администратор снимает значок", adm("revoke", C)[0] == 200 and prof1(C) is None)
    adm("grant", A, "clover")  # A покажется B с клевером
    # Первый нажавший «Стать администратором» становится владельцем, если ADMINS не задан.
    http("GET", f"{API}/test/env?admins=&resetOwner=1")
    ginfo = lambda tok: json.loads(http("GET", f"{API}/v1/me/admin", None, {"Authorization": "Bearer " + tok})[1])
    claim = lambda tok: http("POST", f"{API}/v1/me/admin/claim", b"", {"Authorization": "Bearer " + tok})[0]
    check("без администратора можно стать владельцем", ginfo(tC)["claimable"] is True and ginfo(tC)["admin"] is False)
    check("захват без входа невозможен", http("POST", f"{API}/v1/me/admin/claim")[0] == 401)
    check("первый становится администратором", claim(tC) == 200 and ginfo(tC)["admin"] is True and ginfo(tC)["claimable"] is False)
    check("второй уже не может", claim(tokenA) == 403 and ginfo(tokenA)["admin"] is False and adm("grant", B, "star", tokenA)[0] == 403)
    check("владелец выдаёт значки", adm("grant", B, "clover", tC)[0] == 200); adm("revoke", B, "star", tC)
    http("GET", f"{API}/test/env?admins={A},{B}&resetOwner=1")
    check("при заданном ADMINS захват отключён", ginfo(tC)["claimable"] is False and ginfo(tC)["admin"] is False and claim(tC) == 403)
    # Статус, визитка, статистика и рассылка на сервере.
    D = "76561198000000004"; tD = http("GET", f"{API}/test/token/{D}")[1].decode()
    check("сервер выбрасывает неизвестный статус", http("PUT", f"{API}/v1/me", json.dumps({"nameColor": "#112233", "status": "evil"}).encode(), {"Authorization": "Bearer " + tD})[0] == 200 and prof1(D)["status"] == "")
    check("статус A опубликован", prof1(A)["status"] == "play")
    cs, cb, ch = http("GET", f"{API}/card/{A}")
    ctext = cb.decode()
    check("визитка: страница есть, внутри ID, баннер и статус", cs == 200 and A in ctext and f"/v1/image/{A}/banner?v=" in ctext and "Играю" in ctext and "Скачать" not in ctext)
    check("визитка: строгая политика безопасности", "default-src 'none'" in ch["content-security-policy"] and ch["x-content-type-options"] == "nosniff" and "<script" not in ctext)
    check("визитка: нет страницы для чужого и неверного", http("GET", f"{API}/card/76561198000000099")[0] == 404 and http("GET", f"{API}/card/junk")[0] == 404 and http("GET", f"{API}/card/76561198000000666")[0] == 404)
    st = lambda tok: http("GET", f"{API}/v1/me/admin/stats", None, {"Authorization": "Bearer " + tok})
    check("статистика только администратору", st(tC)[0] == 403 and st(tokenA)[0] == 200)
    sj = json.loads(st(tokenA)[1])
    check(f"статистика считает {sj}", sj["users"] >= 2 and sj["published"] >= 2 and sj["supporters"] >= 1 and sj["badges"]["clover"] + sj["badges"]["owner"] + sj["badges"]["star"] == sj["supporters"])
    nw = lambda m, body, tok=None: http(m, f"{API}/v1/me/admin/news", json.dumps(body).encode(), {"Authorization": "Bearer " + (tok or tokenA)})
    check("рассылка только администратору", nw("POST", {"title": "x"}, tC)[0] == 403 and nw("POST", {"title": ""})[0] == 400)
    check("рассылка публикуется", nw("POST", {"title": "Привет всем", "text": "Текст\nновости"})[0] == 200)
    pub = [n for n in json.loads(http("GET", f"{API}/v1/news")[1])["news"] if n["title"] == "Привет всем"]
    check("новость видна всем с id и датой", len(pub) == 1 and pub[0]["id"] > 0 and len(pub[0]["date"]) == 10 and "\n" in pub[0]["text"])
    check("новость удаляется", nw("DELETE", {"id": pub[0]["id"]})[0] == 200 and not [n for n in json.loads(http("GET", f"{API}/v1/news")[1])["news"] if n["title"] == "Привет всем"])

    # Жалобы, блокировка и объявление версии на сервере.
    tok = lambda i: http("GET", f"{API}/test/token/{i}")[1].decode()
    E, F, G, I, J = [f"7656119800000000{n}" for n in (5, 6, 7, 8, 9)]; tE, tF, tG, tI, tJ = map(tok, (E, F, G, I, J))
    H = lambda t_: {"Authorization": "Bearer " + t_}
    rep = lambda who, body: http("POST", f"{API}/v1/me/report", json.dumps(body).encode(), H(who))
    adm2 = lambda m, path, body=None, who=None: http(m, f"{API}/v1/me/admin/{path}", json.dumps(body).encode() if body is not None else None, H(who or tokenA))
    check("жалоба без входа отклонена", http("POST", f"{API}/v1/me/report", b"{}")[0] == 401)
    check("жалоба: неверная причина, на себя, без оформления", rep(tG, {"id": D, "reason": "ха"})[0] == 400 and rep(tD, {"id": D, "reason": "спам или реклама"})[0] == 400 and rep(tG, {"id": "76561198000000099", "reason": "другое"})[0] == 404)
    check("жалоба принята", rep(tG, {"id": D, "reason": "спам или реклама", "note": "реклама в баннере"})[0] == 200)
    check("вторая жалоба сразу отклонена", rep(tG, {"id": D, "reason": "другое"})[0] == 429)
    check("ещё две жалобы от других", rep(tE, {"id": D, "reason": "для взрослых"})[0] == 200 and rep(tF, {"id": D, "reason": "для взрослых"})[0] == 200)
    check("жалобы видны только администратору", adm2("GET", "reports", None, tC)[0] == 403)
    rl = json.loads(adm2("GET", "reports")[1])["reports"]
    check(f"жалобы сгруппированы {rl}", len(rl) == 1 and rl[0]["id"] == D and rl[0]["count"] == 3 and rl[0]["reasons"]["для взрослых"] == 2 and rl[0]["notes"] == ["реклама в баннере"])
    check("отклонить жалобы", adm2("POST", "dismiss", {"id": D})[0] == 200 and json.loads(adm2("GET", "reports")[1])["reports"] == [])
    check("профиль D после отклонения на месте", prof1(D) is not None)
    check("убрать оформление", rep(tC, {"id": D, "reason": "другое"})[0] == 200 and adm2("POST", "wipe", {"id": D})[0] == 200 and prof1(D) is None and json.loads(adm2("GET", "reports")[1])["reports"] == [])
    http("PUT", f"{API}/v1/me", json.dumps({"nameColor": "#112233"}).encode(), H(tD))
    check("D снова опубликовал, профиль есть", prof1(D) is not None)
    check("блокировать может только администратор", adm2("POST", "ban", {"id": D}, tC)[0] == 403)
    check("администратора заблокировать нельзя", adm2("POST", "ban", {"id": A})[0] == 400)
    check("блокировка с причиной", adm2("POST", "ban", {"id": D, "reason": "реклама"})[0] == 200)
    bj = json.loads(http("GET", f"{API}/v1/ban/{D}")[1])
    check(f"сервер сообщает о блокировке {bj}", bj["banned"] is True and bj["reason"] == "реклама" and json.loads(http("GET", f"{API}/v1/ban/{C}")[1])["banned"] is False)
    check("заблокированный не публикует и скрыт", http("PUT", f"{API}/v1/me", b"{}", H(tD))[0] == 403 and prof1(D) is None and http("GET", f"{API}/card/{D}")[0] == 404 and http("GET", f"{API}/v1/image/{D}/banner")[0] == 404)
    check("список блокировок", [x["id"] for x in json.loads(adm2("GET", "bans")[1])["bans"]] == [D] and adm2("GET", "bans", None, tC)[0] == 403)
    check("разблокировка", adm2("POST", "unban", {"id": D})[0] == 200 and json.loads(http("GET", f"{API}/v1/ban/{D}")[1])["banned"] is False and adm2("GET", "bans")[1] == b'{"bans":[]}')
    # объявление, опрос, блокировка по устройству и IP
    DEV1, DEV2 = "a"*32, "b"*32
    def hx(t, dev=None, ip=None):
        h = dict(H(t));
        if dev: h["X-Device"] = dev
        if ip: h["CF-Connecting-IP"] = ip
        return h
    check("объявление: пусто по умолчанию", json.loads(http("GET", f"{API}/v1/announce")[1]).get("text", "") == "")
    check("объявление: только администратор", adm2("POST", "announce", {"text": "привет", "hours": 1}, tC)[0] == 403)
    check("объявление: опубликовано", adm2("POST", "announce", {"text": "Завтра обновление", "hours": 1})[0] == 200 and json.loads(http("GET", f"{API}/v1/announce")[1])["text"] == "Завтра обновление")
    check("объявление: убрано", adm2("POST", "announce", {"text": "", "hours": 0})[0] == 200 and json.loads(http("GET", f"{API}/v1/announce")[1]).get("text", "") == "")
    check("опрос: нужно 2+ варианта", adm2("POST", "poll", {"q": "Что добавить?", "options": ["один"]})[0] == 400)
    check("опрос: создан", adm2("POST", "poll", {"q": "Что добавить?", "options": ["Темы", "Плагины", "Игры"]})[0] == 200)
    pv = json.loads(http("GET", f"{API}/v1/me/poll", None, H(tC))[1])
    check(f"опрос: до голоса нет счётчиков {pv}", pv["poll"]["q"] == "Что добавить?" and pv["mine"] == -1 and not pv.get("counts"))
    pid = pv["poll"]["id"]
    check("опрос: голос принят", http("POST", f"{API}/v1/me/vote", json.dumps({"poll": pid, "option": 1}).encode(), H(tC))[0] == 200)
    check("опрос: повторный голос 409", http("POST", f"{API}/v1/me/vote", json.dumps({"poll": pid, "option": 0}).encode(), H(tC))[0] == 409)
    check("опрос: неверный вариант", http("POST", f"{API}/v1/me/vote", json.dumps({"poll": pid, "option": 9}).encode(), H(tE))[0] == 400)
    pv = json.loads(http("GET", f"{API}/v1/me/poll", None, H(tC))[1])
    check(f"опрос: после голоса результаты {pv}", pv["mine"] == 1 and pv["counts"] == [0, 1, 0])
    pa = json.loads(http("GET", f"{API}/v1/me/poll", None, H(tA))[1]) if "tA" in dir() else pv
    check("опрос: закрыт, голосовать нельзя", adm2("POST", "poll", {"close": True})[0] == 200 and http("POST", f"{API}/v1/me/vote", json.dumps({"poll": pid, "option": 0}).encode(), H(tE))[0] == 409)
    check("опрос: убран", adm2("POST", "poll", {"clear": True})[0] == 200 and json.loads(http("GET", f"{API}/v1/me/poll", None, H(tC))[1])["poll"] is None)
    http("GET", f"{API}/v1/me/quests", None, hx(tD, DEV1, "203.0.113.7"))
    check("бан по устройству: пока всё чисто", json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"X-Device": DEV1})[1])["banned"] is False)
    check("бан по устройству: выдан", adm2("POST", "ban", {"id": D, "reason": "обход", "device": True})[0] == 200)
    check("бан по устройству: другой аккаунт с этого устройства заблокирован", json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"X-Device": DEV1})[1])["banned"] is True)
    check("бан по устройству: другое устройство свободно", json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"X-Device": DEV2})[1])["banned"] is False)
    bl = json.loads(adm2("GET", "bans")[1])["bans"]
    check(f"бан по устройству: в списке пометка {bl}", bl and bl[0].get("dev") is True)
    check("бан по устройству: снят вместе с разблокировкой", adm2("POST", "unban", {"id": D})[0] == 200 and json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"X-Device": DEV1})[1])["banned"] is False)
    check("бан по IP: выдан", adm2("POST", "ban", {"id": D, "reason": "обход", "ip": True})[0] == 200 and json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"CF-Connecting-IP": "203.0.113.7"})[1])["banned"] is True and json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"CF-Connecting-IP": "203.0.113.8"})[1])["banned"] is False)
    check("бан по IP: снят", adm2("POST", "unban", {"id": D})[0] == 200 and json.loads(http("GET", f"{API}/v1/ban/{E}", None, {"CF-Connecting-IP": "203.0.113.7"})[1])["banned"] is False)
    http("GET", f"{API}/test/env?cooldown=0")
    # 0.14.0: погода, отзывы об объявлении, замедление
    check("погода сохраняется, лишнее отбрасывается", http("PUT", f"{API}/v1/me", json.dumps({"weather": "snow"}).encode(), H(tC))[0] == 200 and prof1(C).get("weather") == "snow" and (http("PUT", f"{API}/v1/me", json.dumps({"weather": "fire"}).encode(), H(tC))[0] == 200) and prof1(C).get("weather") == "")
    adm2("POST", "announce", {"text": "Отзыв?", "hours": 1})
    aid = json.loads(http("GET", f"{API}/v1/announce")[1])["id"]
    check("отзыв: вход обязателен и верный номер", http("POST", f"{API}/v1/me/announce/vote", json.dumps({"id": aid, "v": 1}).encode())[0] == 401 and http("POST", f"{API}/v1/me/announce/vote", json.dumps({"id": 1, "v": 1}).encode(), H(tC))[0] == 409 and http("POST", f"{API}/v1/me/announce/vote", json.dumps({"id": aid, "v": 5}).encode(), H(tC))[0] == 400)
    check("отзывы: подсчёт", http("POST", f"{API}/v1/me/announce/vote", json.dumps({"id": aid, "v": 1}).encode(), H(tC))[0] == 200 and http("POST", f"{API}/v1/me/announce/vote", json.dumps({"id": aid, "v": -1}).encode(), H(tE))[0] == 200 and http("POST", f"{API}/v1/me/announce/vote", json.dumps({"id": aid, "v": -1}).encode(), H(tC))[0] == 200
          and json.loads(adm2("GET", "announce")[1])["announce"]["up"] == 0 and json.loads(adm2("GET", "announce")[1])["announce"]["down"] == 2 and adm2("GET", "announce", None, tC)[0] == 403)
    adm2("POST", "announce", {"text": "", "hours": 0})
    check("объявления нет, отзывов нет", json.loads(adm2("GET", "announce")[1])["announce"] is None)
    # замедление после 5 жалоб: нужны 5 разных жалобщиков
    SL = "76561198000000077"; tSL = http("GET", f"{API}/test/token/{SL}")[1].decode()
    http("PUT", f"{API}/v1/me", b"{}", H(tSL))
    reporters = [http("GET", f"{API}/test/token/7656119800000010{i}")[1].decode() for i in range(5)]
    for t in reporters: http("POST", f"{API}/v1/me/report", json.dumps({"id": SL, "reason": "другое"}).encode(), H(t))
    check("замедление: первая публикация ещё разрешена? нет, вторая раньше часа отклонена", http("PUT", f"{API}/v1/me", b"{}", H(tSL))[0] == 200 and http("PUT", f"{API}/v1/me", b"{}", H(tSL))[0] == 429)
    check("замедление: помечено в жалобах", [g.get("slow") for g in json.loads(adm2("GET", "reports")[1])["reports"] if g["id"] == SL] == [True])
    check("замедление снимается отклонением жалоб", adm2("POST", "dismiss", {"id": SL})[0] == 200 and http("PUT", f"{API}/v1/me", b"{}", H(tSL))[0] == 200)
    http("GET", f"{API}/test/env?cooldown=")
    # 0.15.0: админ-бот в Telegram и журнал
    http("GET", f"{API}/test/env?cooldown=0"); calls()
    ahook = lambda u, secret="admin-secret": http("POST", f"{API}/tg/admin", json.dumps(u).encode(), {"X-Telegram-Bot-Api-Secret-Token": secret, "Content-Type": "application/json"})
    tmsg = lambda text, frm=555: ahook({"message": {"chat": {"id": frm, "type": "private"}, "from": {"id": frm}, "text": text}})
    tcb = lambda data, frm=555, mid=7: ahook({"callback_query": {"id": "cb", "from": {"id": frm}, "message": {"message_id": mid, "chat": {"id": frm}, "text": "жалоба"}, "data": data}})
    sent = lambda: [c for c in calls() if c["method"] in ("sendMessage", "editMessageText") and c["bot"] == "bot456:ADMIN"]
    X1, X2 = "76561198000000301", "76561198000000302"
    tX1 = http("GET", f"{API}/test/token/{X1}")[1].decode(); tX2 = http("GET", f"{API}/test/token/{X2}")[1].decode()
    http("PUT", f"{API}/v1/me", json.dumps({"nameColor": "#112233"}).encode(), H(tX1)); http("PUT", f"{API}/v1/me", json.dumps({"nameColor": "#112233"}).encode(), H(tX2))
    calls()
    R = [http("GET", f"{API}/test/token/7656119800000040{i}")[1].decode() for i in range(1, 4)]
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X1, "reason": "спам или реклама", "note": "тест"}).encode(), H(R[0]))
    sm = [c for c in calls() if c["method"] == "sendMessage" and c["body"]["chat_id"] == 555 and c["bot"] == "bot456:ADMIN"]
    kb = json.dumps(sm[0]["body"].get("reply_markup", {})) if sm else ""
    check(f"жалоба приходит в Telegram с кнопками {kb[:80]}", bool(sm) and X1 in sm[0]["body"]["text"] and f"rp:a:{X1}" in kb and f"rp:b:{X1}" in kb and f"rp:d:{X1}" in kb)
    tcb(f"rp:d:{X1}", 999)
    check("кнопки не от администратора не действуют", len(json.loads(adm2("GET", "reports")[1])["reports"]) == 1 and not sent())
    tcb(f"rp:d:{X1}")
    ed = sent()
    check("отклонить кнопкой", json.loads(adm2("GET", "reports")[1])["reports"] == [] and any(c["method"] == "editMessageText" and "отклонены" in c["body"]["text"] for c in ed))
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X1, "reason": "другое"}).encode(), H(R[1])); calls()
    tcb(f"rp:a:{X1}")
    check("принять кнопкой: оформление убрано", prof1(X1) is None and json.loads(http("GET", f"{API}/v1/ban/{X1}")[1])["banned"] is False)
    http("PUT", f"{API}/v1/me", json.dumps({"nameColor": "#112233"}).encode(), H(tX1))
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X1, "reason": "другое"}).encode(), H(R[2])); calls()
    tcb(f"rp:b:{X1}")
    check("принять и забанить кнопкой", json.loads(http("GET", f"{API}/v1/ban/{X1}")[1])["banned"] is True and prof1(X1) is None)
    tmsg("/bans"); bsent = sent()
    check("список блокировок с кнопкой разблокировки", any(f"ub:{X1}" in json.dumps(c["body"].get("reply_markup", {})) for c in bsent))
    tcb(f"ub:{X1}")
    check("разблокировка кнопкой", json.loads(http("GET", f"{API}/v1/ban/{X1}")[1])["banned"] is False); calls()
    check("админ-бот: неверный секрет и чужой чат", ahook({"message": {"chat": {"id": 555, "type": "private"}, "from": {"id": 555}, "text": "/stats"}}, "bad")[0] == 403 and hook({"message": {"chat": {"id": 555, "type": "private"}, "from": {"id": 555}, "text": "/stats"}}) and not sent())
    tmsg(f"/ban {X2} реклама +ip", 777)
    check("команды не от администратора игнорируются", not sent() and json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["banned"] is False)
    tmsg(f"/ban {X2} реклама"); conf = sent()
    key = ""
    for c in conf:
        for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []):
            for bt in row:
                if bt["callback_data"].startswith("y:"): key = bt["callback_data"]
    check("бан командой просит подтверждения и пока не выполнен", bool(key) and json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["banned"] is False)
    tcb(key)
    check("бан после подтверждения", (lambda j: j["banned"] is True and j["reason"] == "реклама")(json.loads(http("GET", f"{API}/v1/ban/{X2}")[1]))); calls()
    tmsg(f"/unban {X2}")
    check("разблокировка командой", json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["banned"] is False); calls()
    tmsg("/stats"); st = sent()
    check("статистика в боте", any("Пользователей" in c["body"]["text"] for c in st))
    tmsg("/announce 1 Привет из бота"); calls()
    check("объявление из бота", json.loads(http("GET", f"{API}/v1/announce")[1])["text"] == "Привет из бота")
    tmsg("/announce_off"); tmsg("/poll Как дела? | хорошо | плохо"); calls()
    check("опрос из бота", json.loads(http("GET", f"{API}/v1/me/poll", None, H(tC))[1])["poll"]["q"] == "Как дела?")
    tmsg("/poll_clear"); tmsg(f"/grant {X2} clover"); calls()
    check("значок с видом из бота", prof1(X2)["badge"] == "clover")
    tmsg(f"/revoke {X2}"); tmsg(f"/points {X2} 40"); calls()
    check("значок снят из бота", prof1(X2)["supporter"] is False)
    lg = json.loads(adm2("GET", "log")[1])["log"]
    acts = [e["act"] for e in lg]
    check(f"журнал действий {acts[:6]}", "ban" in acts and "unban" in acts and "wipe" in acts and "dismiss" in acts and "announce" in acts and any(e["via"] == "tg" for e in lg) and any(e["via"] == "app" for e in lg) and adm2("GET", "log", None, tC)[0] == 403)
    # группировка жалоб, фото, /who, сводка, меню команд
    X3 = "76561198000000303"; tX3 = http("GET", f"{API}/test/token/{X3}")[1].decode()
    http("PUT", f"{API}/v1/me", json.dumps({"nameColor": "#112233", "banner": 5}).encode(), H(tX3)); calls()
    R2 = [http("GET", f"{API}/test/token/7656119800000050{i}")[1].decode() for i in range(1, 4)]
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X3, "reason": "другое"}).encode(), H(R2[0]))
    c1 = [c for c in calls() if c["bot"] == "bot456:ADMIN"]
    check(f"жалоба с превью баннера {[c['method'] for c in c1]}", [c["method"] for c in c1] == ["sendPhoto"] and f"/v1/image/{X3}/banner?v=5" in c1[0]["body"]["photo"] and "Всего жалоб: 1" in c1[0]["body"]["caption"])
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X3, "reason": "для взрослых"}).encode(), H(R2[1]))
    c2 = [c for c in calls() if c["bot"] == "bot456:ADMIN"]
    check(f"вторая жалоба обновляет сообщение {[c['method'] for c in c2]}", [c["method"] for c in c2] == ["editMessageCaption"] and "Всего жалоб: 2" in c2[0]["body"]["caption"])
    ahook({"callback_query": {"id": "cb", "from": {"id": 555}, "message": {"message_id": 101, "chat": {"id": 555}, "photo": [{}], "caption": "жалоба"}, "data": f"rp:d:{X3}"}})
    c3 = [c for c in calls() if c["bot"] == "bot456:ADMIN" and c["method"] == "editMessageCaption"]
    check("итог дописан в подпись фото", bool(c3) and "отклонены" in c3[0]["body"]["caption"])
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X3, "reason": "другое"}).encode(), H(R2[2])); c4 = [c for c in calls() if c["bot"] == "bot456:ADMIN"]
    check("после обработки приходит новое сообщение", [c["method"] for c in c4] == ["sendPhoto"])
    adm2("POST", "dismiss", {"id": X3})
    tmsg(f"/who {X3}"); wh = sent()
    check("/who показывает оформление и кнопку", any(X3 in c["body"]["text"] and "banner" in c["body"]["text"] and "Не заблокирован" in c["body"]["text"] for c in wh))
    tmsg("/who 123"); check("/who без SteamID", any("SteamID64" in c["body"]["text"] for c in sent()))
    tmsg("/menu"); cm = [c for c in calls() if c["bot"] == "bot456:ADMIN"]
    check("меню команд задано", any(c["method"] == "setMyCommands" and any(x["command"] == "who" for x in c["body"]["commands"]) for c in cm))
    http("GET", f"{API}/test/cron"); dg = sent()
    check("утренняя сводка", any("Сводка за сутки" in c["body"]["text"] and "Новых пользователей" in c["body"]["text"] for c in dg))
    tmsg("/digest_off"); calls(); http("GET", f"{API}/test/cron")
    check("сводка выключается", not sent())
    tmsg("/digest_on"); calls()
    # 0.17.0: заметки, белый список, поиск, временный бан, причины, апелляции, итоги жалоб, расписание, шаблоны, всплески
    tmsg(f"/note {X3} проверен, свой"); calls()
    tmsg(f"/who {X3}"); w3 = sent()
    check("заметка и ник в /who", any("Заметка: проверен, свой" in c["body"]["text"] and "Ник 303" in c["body"]["text"] for c in w3))
    Rn = [http("GET", f"{API}/test/token/7656119800000060{i}")[1].decode() for i in range(1, 7)]
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X3, "reason": "другое"}).encode(), H(Rn[0]))
    nm = [c for c in calls() if c["bot"] == "bot456:ADMIN" and c["method"] in ("sendPhoto", "sendMessage", "editMessageCaption", "editMessageText")]
    check("заметка видна в жалобе", any("Заметка: проверен, свой" in (c["body"].get("caption") or c["body"].get("text", "")) for c in nm))
    tmsg(f"/note {X3}"); tmsg(f"/trust {X3}"); calls()
    for r in Rn[1:5]: http("POST", f"{API}/v1/me/report", json.dumps({"id": X3, "reason": "другое"}).encode(), H(r))
    calls()
    check("белый список: пять жалоб не замедляют", [g.get("slow") for g in json.loads(adm2("GET", "reports")[1])["reports"] if g["id"] == X3] == [False])
    tmsg(f"/untrust {X3}"); adm2("POST", "dismiss", {"id": X3}); calls()
    res = json.loads(http("GET", f"{API}/v1/me/reports/result", None, H(Rn[0]))[1])["results"]
    check(f"автор жалобы узнаёт итог {res}", len(res) == 1 and res[0]["o"] == "declined" and json.loads(http("GET", f"{API}/v1/me/reports/result", None, H(Rn[0]))[1])["results"] == [])
    tmsg("/find testvanity"); check("поиск по короткому имени", any(X3 in c["body"]["text"] for c in sent()))
    tmsg("/find https://steamcommunity.com/id/testvanity"); check("поиск по ссылке", any(X3 in c["body"]["text"] for c in sent()))
    tmsg("/find nobodyxx"); check("поиск: не найдено", any("Не нашёл" in c["body"]["text"] for c in sent()))
    tmsg(f"/ban https://steamcommunity.com/profiles/{X2} 1d оскорбления"); cf = sent()
    ky = [bt["callback_data"] for c in cf for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []) for bt in row if bt["callback_data"].startswith("y:")]
    check("бан по ссылке и сроку просит подтверждения", len(ky) == 1 and any("1 дн." in c["body"]["text"] for c in cf))
    tcb(ky[0]); calls()
    bn = [b for b in json.loads(adm2("GET", "bans")[1])["bans"] if b["id"] == X2]
    check(f"временный бан: срок в записи {bn}", bn and 0 < bn[0]["until"] - int(time.time() * 1000) <= 86400000 + 5000 and json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["until"] > 0)
    check("апелляция: нужен текст", http("POST", f"{API}/v1/me/appeal", json.dumps({"text": " "}).encode(), H(tX2))[0] == 400)
    check("апелляция: не заблокированный не может", http("POST", f"{API}/v1/me/appeal", json.dumps({"text": "привет"}).encode(), H(tX3))[0] == 400)
    check("апелляция отправлена", http("POST", f"{API}/v1/me/appeal", json.dumps({"text": "Это ошибка"}).encode(), H(tX2))[0] == 200)
    ap = [c for c in calls() if c["bot"] == "bot456:ADMIN" and "Апелляция" in c["body"].get("text", "")]
    check("апелляция приходит в бота с кнопками", bool(ap) and f"ap:y:{X2}" in json.dumps(ap[0]["body"]["reply_markup"]) and "Это ошибка" in ap[0]["body"]["text"])
    check("апелляция: повтор 429, статус виден", http("POST", f"{API}/v1/me/appeal", json.dumps({"text": "ещё"}).encode(), H(tX2))[0] == 429 and json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["appeal"] == "pending")
    tcb(f"ap:n:{X2}")
    check("апелляция отклонена", json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["appeal"] == "denied" and json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["banned"] is True)
    tcb(f"ap:y:{X2}")
    check("апелляция принята: разблокирован", json.loads(http("GET", f"{API}/v1/ban/{X2}")[1])["banned"] is False); calls()
    tmsg(f"/ban {X2}"); pk = sent()
    br = [bt["callback_data"] for c in pk for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []) for bt in row if bt["callback_data"].startswith("br:")]
    check("без причины бот предлагает кнопки", len(br) == 6)
    tcb(br[0]); pk2 = sent()
    ky = [bt["callback_data"] for c in pk2 for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []) for bt in row if bt["callback_data"].startswith("y:")]
    tcb(ky[0]); calls()
    check("бан с выбранной причиной", json.loads(http("GET", f"{API}/v1/ban/{X2}")[1]) == {"banned": True, "reason": "спам или реклама", "until": 0, "appeal": ""})
    tmsg(f"/unban {X2}"); calls()
    tmsg("/announce_at 2020-01-01 10:00 1 Прошлое"); check("расписание: прошлое время отклонено", any("в будущем" in c["body"]["text"] for c in sent()))
    tmsg("/announce_at " + datetime.fromtimestamp(time.time() + 90 * 86400).strftime("%Y-%m-%d") + " 20:00 24 Новый год"); check("расписание: принято", any("запланировано" in c["body"]["text"] for c in sent()))
    tmsg("/scheduled"); sch = sent()
    kc = [bt["callback_data"] for c in sch for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []) for bt in row]
    check("расписание: список с кнопкой отмены", len(kc) == 1 and kc[0].startswith("sc:sched:"))
    tcb(kc[0]); calls(); tmsg("/scheduled"); check("расписание: отменено", any("нет" in c["body"]["text"] for c in sent()))
    http("GET", f"{API}/test/sched?at=1&text=" + urllib.parse.quote("По расписанию") + "&hours=2"); http("GET", f"{API}/test/cron?p=1")
    check("отложенное объявление опубликовано", json.loads(http("GET", f"{API}/v1/announce")[1])["text"] == "По расписанию" and any("по расписанию" in c["body"]["text"] for c in sent()))
    adm2("POST", "announce", {"text": "", "hours": 0})
    tmsg("/tpl_add Тест | Привет всем"); calls(); tmsg("/tpl"); tp = sent()
    kt = [bt["callback_data"] for c in tp for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []) for bt in row]
    check("шаблон добавлен и виден с кнопками", kt == ["tp:a:0", "tp:n:0"])
    tcb("tp:a:0"); cy = sent()
    ky = [bt["callback_data"] for c in cy for row in c["body"].get("reply_markup", {}).get("inline_keyboard", []) for bt in row if bt["callback_data"].startswith("y:")]
    tcb(ky[0]); calls()
    check("шаблон: объявление опубликовано", json.loads(http("GET", f"{API}/v1/announce")[1])["text"] == "Привет всем")
    adm2("POST", "announce", {"text": "", "hours": 0}); tmsg("/tpl_del 1"); tmsg("/tpl"); check("шаблон удалён", any("Шаблонов нет" in c["body"]["text"] for c in sent()))
    Rs = http("GET", f"{API}/test/token/76561198000000071")[1].decode()
    http("POST", f"{API}/v1/me/report", json.dumps({"id": X3, "reason": "другое"}).encode(), H(Rs)); calls()
    http("GET", f"{API}/test/env?spike=1"); http("GET", f"{API}/test/cron?p=1"); sp = sent()
    check("оповещение о всплеске", any("Всплеск" in c["body"]["text"] for c in sp))
    http("GET", f"{API}/test/cron?p=1"); check("всплеск не повторяется", not any("Всплеск" in c["body"]["text"] for c in sent()))
    http("GET", f"{API}/test/env?spike="); adm2("POST", "dismiss", {"id": X3})
    lg2 = [e["act"] for e in json.loads(adm2("GET", "log")[1])["log"]]
    check(f"в журнале заметка и белый список {lg2[:8]}", "note" in lg2 and "trust" in lg2)
    tmsg("/log"); lgm = sent()
    check("журнал в боте", any("Последние действия" in c["body"]["text"] and "бот" in c["body"]["text"] for c in lgm))
    http("GET", f"{API}/test/env?cooldown=")
    check("объявление версии: только администратор, проверка ссылки и номера", adm2("POST", "release", {"version": "9.9.9", "url": "https://x.test/a"}, tC)[0] == 403 and adm2("POST", "release", {"version": "9.9.9", "url": "javascript:alert(1)"})[0] == 400 and adm2("POST", "release", {"version": "v9", "url": "https://x.test/a"})[0] == 400)
    check("версия объявлена и видна всем", adm2("POST", "release", {"version": "9.9.9", "url": "https://x.test/a", "notes": "Много нового"})[0] == 200 and json.loads(http("GET", f"{API}/v1/release")[1]) == {"version": "9.9.9", "url": "https://x.test/a", "notes": "Много нового"})
    check("объявление убирается", adm2("POST", "release", {"version": ""})[0] == 200 and json.loads(http("GET", f"{API}/v1/release")[1])["version"] == "")

    # Заблокированный аккаунт в лаунчере: мод ничего не меняет и Steam с модом не запускает.
    Z, Y = "76561198000000010", "76561198000000011"
    adm2("POST", "ban", {"id": Z, "reason": "нарушение правил"}); adm2("POST", "ban", {"id": Y, "reason": "по аккаунту клиента"})
    pz, z, _, _, _ = start_app("z", Z, {"debugPort": 9444}); time.sleep(1.5)
    zs = z("GET", "/api/state")[1]
    check(f"лаунчер знает о блокировке: {zs['banned']}", zs["banned"] is True and zs["banReason"] == "нарушение правил" and "закрыт" in zs["status"])
    r = z("POST", "/api/steam"); check("заблокированному Steam с модом не запускается", r[0] == 400 and "закрыт" in r[1]["error"])
    z("POST", "/api/quit"); pz.wait(timeout=5)
    py_, y, _, _, _ = start_app("y", "", {"debugPort": 9445, "token": "", "seenId": Y}); time.sleep(1.5)
    ys = y("GET", "/api/state")[1]
    check("блокировка по аккаунту клиента Steam без входа в мод", ys["banned"] is True and ys["banReason"] == "по аккаунту клиента")
    y("POST", "/api/quit"); py_.wait(timeout=5)
    adm2("POST", "unban", {"id": Z}); adm2("POST", "unban", {"id": Y})

    # Вход через Steam (ответ Steam подменён).
    s, _, h = http("GET", f"{API}/auth/login?port=5555&state={'a'*48}")
    check("редирект на Steam", s == 302 and h["location"].startswith("https://steamcommunity.com/openid/login?"))
    back = urllib.parse.parse_qs(urllib.parse.urlparse(h["location"]).query)["openid.return_to"][0]
    def cb(**over):
        q = {"openid.mode": "id_res", "openid.op_endpoint": "https://steamcommunity.com/openid/login", "openid.return_to": back,
             "openid.claimed_id": f"https://steamcommunity.com/openid/id/{A}", "openid.signed": "signed,op_endpoint,claimed_id,identity,return_to,response_nonce",
             "openid.response_nonce": datetime.now(timezone.utc).strftime("%Y-%m-%dT%H:%M:%SZ") + "x", "openid.sig": "good", **over}
        return http("GET", back + "&" + urllib.parse.urlencode(q))
    s, _, h = cb(); check("успешный вход", s == 302 and h["location"].startswith("http://127.0.0.1:5555/auth/callback?token=v1." + A))
    check("плохая подпись", cb(**{"openid.sig": "bad"})[0] == 403)
    check("старый ответ", cb(**{"openid.response_nonce": "2020-01-01T00:00:00Zx"})[0] == 400)
    check("неподписанный ID", cb(**{"openid.signed": "return_to"})[0] == 400)

    # Пользователь B смотрит профиль A в настоящем Chromium.
    with sync_playwright() as p:
        br = p.chromium.launch(args=["--remote-debugging-port=9333", "--ignore-certificate-errors", "--no-proxy-server",
                                     "--host-resolver-rules=MAP steamcommunity.com 127.0.0.1:8443"])
        c = br.new_context(ignore_https_errors=True, viewport={"width": 980, "height": 520})
        # Страницы открываются в контексте по умолчанию, чтобы их видел порт отладки.
        cdp = br.new_browser_cdp_session()
        br.close()
        udd = f"{tmp}/chrome"
        c = p.chromium.launch_persistent_context(udd, ignore_https_errors=True, viewport={"width": 980, "height": 520},
              args=["--remote-debugging-port=9333", "--ignore-certificate-errors", "--no-proxy-server",
                    "--host-resolver-rules=MAP steamcommunity.com 127.0.0.1:8443"])
        pg = c.pages[0]; pg.goto("https://steamcommunity.com/profiles/" + A)
        market = c.new_page(); market.goto("https://steamcommunity.com/market/")
        color = lambda pg, sel: pg.eval_on_selector(sel, "e => getComputedStyle(e).color")
        check("без мода обычный вид", color(pg, ".actual_persona_name") != "rgb(255, 51, 102)")
        pb, b, inst, bdir, _ = start_app("b", B, {})
        def wait(js, sec=10):
            try: pg.wait_for_function(js, timeout=sec * 1000); return True
            except Exception: return False
        pink = "getComputedStyle(document.querySelector('.actual_persona_name')).color === 'rgb(255, 51, 102)'"
        check("цвет ника A виден B", wait(pink))
        check("цвет в комментарии", color(pg, "a.commentthread_author_link bdi") == "rgb(255, 51, 102)")
        check("фон", pg.eval_on_selector("div.profile_page", "e => getComputedStyle(e).backgroundImage").startswith('url("data:image/png'))
        check("рамка", pg.eval_on_selector(".playerAvatarAutoSizeInner", "e => getComputedStyle(e,'::after').backgroundImage").startswith('url("data:image/png'))
        check("список плагинов", "Круглые аватарки" in pg.inner_text("#steamskin-card"))
        check("чужой плагин НЕ запущен", pg.evaluate("document.documentElement.dataset.roundedAvatars") is None)
        check("рынок не тронут", market.evaluate("!window.__steamskin && !document.getElementById('steamskin-style')"))
        check("значок-клевер у ника на профиле", wait("!!document.getElementById('steamskin-supporter') && document.getElementById('steamskin-supporter').dataset.kind === 'clover'"))
        check("клевер в комментарии", pg.evaluate("(() => { const b = document.querySelector('a.commentthread_author_link .steamskin-badge'); return !!b && b.dataset.kind === 'clover' && getComputedStyle(b).backgroundImage.startsWith('url(\"data:image/svg+xml'); })()"))
        adm("grant", A, "owner"); b("POST", "/api/settings", b"{}"); pg.reload()
        check("значок владельца и подпись над ним", wait("document.getElementById('steamskin-supporter')?.dataset.kind === 'owner'"))
        pg.hover("#steamskin-supporter"); time.sleep(0.3)
        check("при наведении видна подпись «Значок владельца»", pg.evaluate("(() => { const t = document.getElementById('steamskin-tip'); if (!t || getComputedStyle(t).display === 'none') return false; const r = t.getBoundingClientRect(), b = document.getElementById('steamskin-supporter').getBoundingClientRect(); return t.textContent === 'Значок владельца SteamSkin' && r.bottom <= b.top + 1 && r.width > 50 && document.elementFromPoint(r.left + r.width / 2, r.top + r.height / 2) !== null; })()"))
        pg.mouse.move(5, 5); time.sleep(0.2)
        check("подпись исчезает, когда курсор ушёл", pg.evaluate("getComputedStyle(document.getElementById('steamskin-tip')).display") == "none")
        pg.hover("#steamskin-supporter"); time.sleep(0.2)
        pg.screenshot(path=f"{root}/test/owner_badge.png", clip={"x": 0, "y": 380, "width": 600, "height": 140})
        check("подпись есть и у значка в комментарии", pg.evaluate("document.querySelector('a.commentthread_author_link .steamskin-badge').dataset.tip") == "Значок владельца SteamSkin")
        check("статус у ника: значок идёт после клевера/короны", wait("document.getElementById('steamskin-status')?.dataset.tip === 'Играю'") and pg.evaluate("document.getElementById('steamskin-supporter').nextElementSibling === document.getElementById('steamskin-status')"))
        check("статус в комментарии", pg.evaluate("document.querySelector('a.commentthread_author_link .steamskin-badge[data-kind=status]')?.dataset.tip") == "Играю")
        check("значок не на рынке", market.evaluate("!document.getElementById('steamskin-supporter')"))
        check("вкладка поддержки у B: бот и кнопка", (lambda r: r[0] == 200 and r[1]["bot"] == "SteamSkinTestBot" and r[1]["price"] == 150 and r[1]["supporter"] is False)(b("GET", "/api/support")))
        pg.reload(); check("после перезагрузки применяется снова", wait(pink))
        b("POST", "/api/settings", json.dumps({"hidden": [A]}).encode()); check("скрытие пользователя", wait("!(" + pink + ")"))
        b("POST", "/api/settings", json.dumps({"hidden": [], "showOthers": False}).encode()); time.sleep(3)
        check("отключение чужого оформления", not pg.evaluate(pink))
        b("POST", "/api/settings", json.dumps({"showOthers": True}).encode()); check("включение обратно", wait(pink))
        b("POST", "/api/settings", json.dumps({"enabledPlugins": ["rounded-avatars"]}).encode())
        check("свой плагин работает", wait("document.documentElement.dataset.roundedAvatars === 'on' && !!document.querySelector('style[data-steamskin-plugin]')"))
        check("плагин не на рынке", market.evaluate("!document.documentElement.dataset.roundedAvatars"))
        b("POST", "/api/settings", json.dumps({"enabledPlugins": []}).encode())
        check("выключение стилей плагина", wait("!document.querySelector('style[data-steamskin-plugin]')"))
        # Новые плагины: типографика и анимация загрузки
        for pid in ("typography", "loading-animation"): shutil.copytree(f"{root}/examples/{pid}", f"{bdir}/plugins/{pid}")
        time.sleep(1)
        b("POST", "/api/settings", json.dumps({"enabledPlugins": ["typography", "loading-animation"]}).encode())
        check("типографика и анимация загрузки подключились", wait("!!document.getElementById('steamskin-typography') && !!document.getElementById('steamskin-loading-style') && !!document.getElementById('steamskin-loadbar')"))
        check("в анимации загрузки есть свой SVG для индикаторов", "data:image/svg+xml" in pg.evaluate("document.getElementById('steamskin-loading-style').textContent"))
        b("POST", "/api/settings", json.dumps({"enabledPlugins": []}).encode())
        for pid in ("typography", "loading-animation"): shutil.rmtree(f"{bdir}/plugins/{pid}")
        # Админ-функции в Steam: метка пользователей мода и кнопки на чужом профиле (не плагины)
        check("метка мода у ника A", wait("!!document.querySelector('.steamskin-modmark')"))
        check("у метки есть подсказка", pg.evaluate("document.querySelector('.steamskin-modmark').title") == "Пользуется SteamSkin")
        check("кнопки на профиле: значок, снять, бан, разбан", wait("document.querySelectorAll('#steamskin-actions a').length === 4"))
        acts = pg.locator("#steamskin-actions a")
        acts.nth(0).click(); pg.wait_for_selector(".steamskin-dlg", state="visible")
        order = pg.evaluate("[...document.querySelectorAll('.steamskin-dlg .steamskin-b')].map(e => e.textContent)")
        check(f"окно на странице: «Да» слева {order}", order == ["Да", "Нет"])
        pg.locator(".steamskin-dlg .steamskin-b.no").click(); time.sleep(1.5)
        check("«Нет» ничего не отправляет", pg.locator("#steamskin-toast").count() == 0 and pg.locator(".steamskin-dlg").count() == 0)
        acts.nth(0).click(); pg.wait_for_selector(".steamskin-dlg", state="visible"); pg.locator(".steamskin-dlg .steamskin-b.yes").click()
        check("значок выдан прямо со страницы Steam", wait("document.getElementById('steamskin-toast') && document.getElementById('steamskin-toast').textContent === 'Значок выдан'", 15))
        pg.evaluate("document.getElementById('steamskin-toast')?.remove()")
        acts.nth(2).click(); pg.wait_for_selector(".steamskin-dlg input", state="visible"); pg.keyboard.press("Escape"); time.sleep(0.3)
        check("окно блокировки с причиной закрывается по Esc", pg.locator(".steamskin-dlg").count() == 0)
        adm("grant", A, "owner")
        b("POST", "/api/settings", json.dumps({"adminButtons": False}).encode())
        check("кнопки отключаются в админ-настройках", wait("!document.getElementById('steamskin-actions')") and b("GET", "/api/state")[1]["config"]["noAdminButtons"] is True)
        b("POST", "/api/settings", json.dumps({"adminMarks": False}).encode())
        check("метки отключаются в админ-настройках", wait("!document.querySelector('.steamskin-modmark')"))
        b("POST", "/api/settings", json.dumps({"adminMarks": True, "adminButtons": True}).encode())
        check("и включаются обратно", wait("!!document.querySelector('.steamskin-modmark') && !!document.getElementById('steamskin-actions')"))
        b("POST", "/api/settings", json.dumps({"enabledPlugins": []}).encode())
        os.makedirs(bdir + "/plugins/cfgtest")
        json.dump({"name": "Cfg", "matches": ["https://steamcommunity.com/*"], "js": "m.js", "settings": [
            {"key": "n", "label": "N", "type": "number", "default": 5, "min": 0, "max": 10},
            {"key": "s", "label": "S", "type": "select", "default": "a", "options": ["a", "b"]}]}, open(bdir + "/plugins/cfgtest/plugin.json", "w"))
        open(bdir + "/plugins/cfgtest/m.js", "w").write("document.documentElement.dataset.cfg = JSON.stringify(steamskin.settings);")
        b("POST", "/api/settings", json.dumps({"enabledPlugins": ["cfgtest"]}).encode())
        check("настройки плагина по умолчанию", wait("document.documentElement.dataset.cfg === '{\"n\":5,\"s\":\"a\"}'"))
        check("сохранение настроек плагина", b("POST", "/api/plugin/settings?id=cfgtest", json.dumps({"values": {"n": 99, "s": "b", "evil": 1}}).encode())[0] == 200
              and b("GET", "/api/state")[1]["config"]["pluginSettings"]["cfgtest"] == {"n": 10, "s": "b"})
        check("неверные настройки отклоняются", b("POST", "/api/plugin/settings?id=cfgtest", json.dumps({"values": {"s": "zzz"}}).encode())[0] == 400
              and b("POST", "/api/plugin/settings?id=cfgtest", json.dumps({"values": {"n": "x"}}).encode())[0] == 400
              and b("POST", "/api/plugin/settings?id=nope", b'{"values":{}}')[0] == 400)
        pg.reload(); check("плагин получает сохранённые настройки", wait("document.documentElement.dataset.cfg === '{\"n\":10,\"s\":\"b\"}'"))
        b("POST", "/api/settings", json.dumps({"enabledPlugins": []}).encode()); shutil.rmtree(bdir + "/plugins/cfgtest")
        check("баннер", pg.eval_on_selector("#steamskin-banner", "e => getComputedStyle(e).backgroundImage").startswith('url("data:image/png'))
        pg.screenshot(path=f"{root}/test/profile.png")
        # Имитация окон клиента: главное окно, настройки и окно входа.
        def window(title):
            with c.expect_page() as info: pg.evaluate("window.open('about:blank?createflags=1&t=" + str(len(c.pages)) + "'); 0")
            w = info.value
            w.evaluate("([t]) => { document.title = t; document.body.style.cssText = 'margin:0;background:#1b2838;color:#ccc;height:100vh'; document.body.innerHTML = '<h2 style=\"padding:40px\">' + t + '</h2>' }", [title])
            w.set_viewport_size({"width": 900, "height": 600}); return w
        main, sett, login = window("Steam"), window("Настройки Steam"), window("Sign in to Steam")
        b("PUT", "/api/image/client", b4.getvalue())
        def has(w, sel, sec=10):
            try: w.wait_for_selector(sel, state="attached", timeout=sec * 1000); return True
            except Exception: return False
        layer = "getComputedStyle(document.documentElement,'::after').backgroundImage.startsWith('url(\"data:image/png')"
        for name, w in (("библиотека", main), ("настройки", sett), ("магазин и сообщество", pg)):
            try: w.wait_for_function(layer, timeout=10000); ok = True
            except Exception: ok = False
            check("фон: " + name, ok)
        check("кнопка в главном окне и настройках", has(main, "#steamskin-button") and has(sett, "#steamskin-button"))
        check("окно входа и рынок не тронуты", not login.evaluate("!!document.querySelector('[id^=steamskin]')") and not market.evaluate("!!document.querySelector('[id^=steamskin]')"))
        check("на веб-странице нет кнопки", pg.evaluate("!document.getElementById('steamskin-button')"))
        b("POST", "/api/settings", json.dumps({"clientOpacity": 40}).encode())
        try: main.wait_for_function("getComputedStyle(document.documentElement,'::after').opacity === '0.4'", timeout=8000); ok = True
        except Exception: ok = False
        check("яркость меняется", ok)
        main.screenshot(path=f"{root}/test/library.png")
        main.evaluate("document.getElementById('steamskin-button').click()"); time.sleep(2.5)
        check("нажатие скриптом игнорируется", "OPEN" not in open(bdir + "/out.txt").read())
        sett.click("#steamskin-button"); time.sleep(2.5)
        out = open(bdir + "/out.txt").read().split()
        check("кнопка в настройках открывает панель", "OPEN" in out)
        link = out[out.index("OPEN") + 1] if "OPEN" in out else ""
        b("DELETE", "/api/image/client")
        try: main.wait_for_function("getComputedStyle(document.documentElement,'::after').backgroundImage === 'none'", timeout=8000); ok = True
        except Exception: ok = False
        check("фон убирается", ok)
        for w in (main, sett, login): w.close()
        errors = []; ui = c.new_page(); ui.on("pageerror", lambda e: errors.append(str(e))); ui.on("console", lambda m: m.type == "error" and errors.append(m.text))
        ui.goto(link)
        ui.set_viewport_size({"width": 900, "height": 620}); ui.wait_for_selector(".card"); ui.wait_for_selector(".plugin", state="attached")
        check("панель открылась по ссылке", ui.is_visible("#back") and inst["key"] not in ui.url)
        check("ссылка одноразовая", http("GET", link)[0] == 403)
        cards = ui.locator(".card h3").all_inner_texts()
        check(f"новости с сервера и встроенные {cards}", cards[0] == "Новость с сервера" and len(cards) == 36)
        check("HTML в новостях не исполняется", ui.locator("#news img").count() == 0)
        time.sleep(0.5); ui.screenshot(path=f"{root}/test/launcher.png")
        check("кнопка открывает работающий Steam", b("POST", "/api/steam")[0] == 200 and "SHOW" in open(bdir + "/out.txt").read())
        def yes():
            ui.wait_for_selector(".dlg.confirm .cyes", state="visible"); ui.click(".dlg.confirm .cyes")
        ui.click("#play"); time.sleep(0.5); check("кнопка «Запустить» отвечает", ui.is_visible("#msg"))
        ui.click("[data-tab=support]"); ui.wait_for_selector("#supportBox a.btn"); ui.screenshot(path=f"{root}/test/support.png")
        check("кнопка оплаты ведёт в бота с SteamID", ui.get_attribute("#supportBox a.btn", "href") == f"https://t.me/SteamSkinTestBot?start=s{B}" and "150" in ui.inner_text("#supportBox"))
        ui.wait_for_selector("#adminTab", state="visible")
        check("вкладка «Админ» видна администратору", ui.is_visible("#adminTab") and b("GET", "/api/admin")[1]["admin"] is True)
        ui.click("#adminTab"); ui.wait_for_selector("#badgePick label"); ui.fill("#grantId", "https://steamcommunity.com/id/vasya")
        ui.screenshot(path=f"{root}/test/admin.png")
        check("по умолчанию выбран клевер", ui.is_checked("#badgePick input[value=clover]"))
        ui.click("#grant"); time.sleep(1)
        check("панель выдала клевер по короткой ссылке /id/имя", prof1("76561198000000042")["badge"] == "clover" and "76561198000000042" in ui.inner_text("#badgeList"))
        ui.click("#badgePick label:has(input[value=star])"); ui.click("#grant"); time.sleep(1)
        check("панель меняет значок на звезду", prof1("76561198000000042")["badge"] == "star")
        rowC = ui.locator("#badgeList .brow", has_text="76561198000000042").locator("button"); rowC.click(); yes(); time.sleep(1)
        check("кнопка «Снять» в списке", prof1("76561198000000042") is None)
        ui.fill("#grantId", "https://steamcommunity.com/profiles/" + C); ui.click("#grant"); time.sleep(1)
        check("длинная ссылка /profiles/ID тоже работает", prof1(C) is not None); adm("revoke", C)
        ui.fill("#grantId", "https://steamcommunity.com/id/nobody"); ui.click("#grant"); time.sleep(0.6)
        check("несуществующий профиль даёт понятную ошибку", "не найден" in ui.inner_text("#msg"))
        ui.fill("#grantId", "вася"); ui.click("#grant"); time.sleep(0.5)
        check("чужой сайт не принимается", (ui.fill("#grantId", "https://evil.com/id/vasya"), ui.click("#grant"), time.sleep(0.6), "ссылку на профиль Steam" in ui.inner_text("#msg"))[-1])
        check("статус поддержки у B", b("GET", "/api/support")[1]["supporter"] is False)
        ui.click("[data-tab=settings]"); ui.wait_for_selector(".theme")
        check("восемь тем в настройках", ui.locator(".theme").count() == 8)
        bg_of = lambda sel: ui.eval_on_selector(sel, "e => getComputedStyle(e).backgroundColor")
        light = bg_of(".app")
        ui.locator(".theme", has_text="Оранжево-чёрная").click(); time.sleep(1)
        check("тема применяется сразу", ui.evaluate("document.documentElement.dataset.theme") == "orange-black" and bg_of(".app") != light)
        ui.screenshot(path=f"{root}/test/theme_dark.png")
        check("тема сохраняется в настройках", b("GET", "/api/state")[1]["config"]["theme"] == "orange-black")
        dark_text = ui.evaluate("getComputedStyle(document.querySelector('.pane')).color"); dark_bg = bg_of(".app")
        check("тёмная тема: светлый текст на тёмном фоне", dark_bg in ("rgb(22, 19, 17)",) and dark_text != dark_bg)
        ui.reload(); ui.wait_for_selector(".theme", state="attached"); ui.click("[data-tab=settings]"); ui.wait_for_selector(".theme")
        check("после перезапуска тема остаётся и нет вспышки", ui.evaluate("document.documentElement.dataset.theme") == "orange-black")
        check("неизвестная тема отклонена", b("POST", "/api/settings", json.dumps({"theme": "x"}).encode())[0] == 400)
        for tid, label in [("orange", "Оранжево-белая"), ("mono", "Чёрно-белая")]:
            ui.locator(".theme", has_text=label).click(); time.sleep(0.6)
            if tid == "orange": ui.screenshot(path=f"{root}/test/theme_orange.png")
        check("чёрно-белая тема выбрана", ui.evaluate("document.documentElement.dataset.theme") == "mono")
        ui.locator(".theme", has_text="Голубо-белая").click(); time.sleep(0.6)
        check("возврат к голубо-белой", ui.evaluate("document.documentElement.dataset.theme") == "blue" and bg_of(".app") == light)
        # Статус в интерфейсе
        ui.click("[data-tab=profile]"); ui.wait_for_selector("#statusRow .btn"); ui.locator("#statusRow .btn[title=Занят]").click(); time.sleep(0.8)
        check("статус выбирается в интерфейсе", b("GET", "/api/state")[1]["config"]["status"] == "work" and ui.locator("#statusRow .btn.sel").get_attribute("title") == "Занят")
        ui.locator("#statusRow .btn", has_text="Без статуса").click(); time.sleep(0.6)
        check("статус убирается", b("GET", "/api/state")[1]["config"]["status"] == "")
        # Наборы, файл, визитка
        b("POST", "/api/settings", json.dumps({"nameColor": "#112233", "font": "Georgia", "status": "fire"}).encode())
        ui.click("[data-tab=looks]"); ui.wait_for_selector("#presetName")
        ui.fill("#presetName", "Рабочий"); ui.click("#presetSave"); time.sleep(0.8)
        check("набор сохранён и виден в списке", "Рабочий" in ui.inner_text("#presetList") and b("GET", "/api/presets")[1]["presets"][0]["font"] == "Georgia")
        b("POST", "/api/settings", json.dumps({"nameColor": "#445566", "font": "Verdana", "status": ""}).encode())
        pr = ui.locator("#presetList .brow", has_text="Рабочий"); pr.locator(".btn.main").click(); yes(); time.sleep(1)
        cfgb = b("GET", "/api/state")[1]["config"]
        check("применение набора возвращает ник, шрифт и статус", cfgb["nameColor"] == "#112233" and cfgb["font"] == "Georgia" and cfgb["status"] == "fire")
        check("набор с неверным именем отклонён", b("POST", "/api/presets/save", json.dumps({"name": "<b>"}).encode())[0] == 400 and b("POST", "/api/presets/apply", json.dumps({"name": "нет такого"}).encode())[0] == 400)
        exp = b("GET", "/api/export")[1]
        check("экспорт: формат и поля", exp["format"] == "steamskin-look" and exp["version"] == 1 and exp["nameColor"] == "#112233" and exp["font"] == "Georgia")
        b("POST", "/api/settings", json.dumps({"nameColor": "#abcdef", "font": ""}).encode())
        imp = lambda d: b("POST", "/api/import", json.dumps(d).encode())
        check("импорт возвращает оформление", imp(exp)[0] == 200 and b("GET", "/api/state")[1]["config"]["nameColor"] == "#112233")
        import base64 as b64m
        check("импорт: не тот формат", imp({"format": "x", "version": 1})[0] == 400 and imp([1, 2])[0] == 400)
        check("импорт: цвет, шрифт, статус", imp({**exp, "nameColor": "red"})[0] == 400 and imp({**exp, "font": 'a"}'})[0] == 400 and imp({**exp, "status": "zzz"})[0] == 400)
        check("импорт: не картинка и чужой тип отклонены", imp({**exp, "images": {"banner": b64m.b64encode(b"<svg onload=alert(1)>").decode()}})[0] == 400 and imp({**exp, "images": {"evil": "AAAA"}})[0] == 400 and imp({**exp, "images": {"banner": "!!!"}})[0] == 400)
        big = b64m.b64encode(b"\x89PNG\r\n\x1a\n" + b"0" * (11 << 20)).decode()
        check("импорт: слишком большая картинка", imp({**exp, "images": {"frame": big}})[0] == 400)
        ui.locator("#presetList .brow", has_text="Рабочий").locator(".btn", has_text="Удалить").click(); yes(); time.sleep(1)
        check("набор удаляется", b("GET", "/api/presets")[1]["presets"] == [])
        ui.reload(); ui.wait_for_selector("#cardMine", state="attached"); ui.click("[data-tab=looks]"); time.sleep(0.5)
        check("ссылка-визитка своя", ui.input_value("#cardMine") == f"{API}/card/{B}")
        b("POST", "/api/settings", json.dumps({"nameColor": "#000001", "font": "Georgia", "status": ""}).encode())
        ui.fill("#cardLink", f"{API}/card/{A}"); ui.click("#cardTake"); ui.wait_for_selector(".dlg.confirm .cno", state="visible")
        bgs = ui.evaluate("[...document.querySelectorAll('.dlg.confirm .cbtn')].map(e => getComputedStyle(e).backgroundColor)")
        check(f"окно подтверждения: по центру, «Нет» и «Да» разного цвета {bgs}", len(bgs) == 2 and bgs[0] != bgs[1] and "оформлением по ссылке" in ui.inner_text(".dlg.confirm .ctext"))
        order = ui.evaluate("[...document.querySelectorAll('.dlg.confirm .cbtn')].map(e => e.textContent)")
        check(f"«Да» слева, «Нет» справа {order}", order == ["Да", "Нет"])
        ui.hover(".dlg.confirm .cyes"); time.sleep(0.4)
        sy = ui.evaluate("getComputedStyle(document.querySelector('.dlg.confirm .cyes')).transform"); sn = ui.evaluate("getComputedStyle(document.querySelector('.dlg.confirm .cno')).transform")
        ui.hover(".dlg.confirm .cno"); time.sleep(0.4)
        sn2 = ui.evaluate("getComputedStyle(document.querySelector('.dlg.confirm .cno')).transform")
        check(f"при наведении кнопка приближается {sy} {sn} {sn2}", sy.startswith("matrix(1.1") and sn in ("none", "matrix(1, 0, 0, 1, 0, 0)") and sn2.startswith("matrix(1.1"))
        ui.click(".dlg.confirm .cno"); time.sleep(0.4)
        check("«Нет» закрывает окно и ничего не меняет", ui.locator(".dlg.confirm").count() == 0)
        ui.click("#cardTake"); ui.keyboard.press("Escape"); time.sleep(0.3)
        check("Esc тоже отменяет", ui.locator(".dlg.confirm").count() == 0)
        ui.click("#cardTake"); yes(); time.sleep(2)
        cfgb = b("GET", "/api/state")[1]["config"]
        check("взять оформление по визитке: ник, статус и картинки", cfgb["nameColor"] == "#ff3366" and cfgb["status"] == "play" and b("GET", "/api/image/background")[1]["url"].startswith("data:image/png") and b("GET", "/api/image/banner")[1]["url"] != "" and b("GET", "/api/image/frame")[1]["url"] != "")
        check("визитка не трогает шрифт и фон Steam", cfgb["font"] == "Georgia" and b("GET", "/api/image/client")[1]["url"] == "")
        check("визитка без оформления отклонена", b("POST", "/api/card/apply", json.dumps({"link": f"{API}/card/{C}"}).encode())[0] == 400 and b("POST", "/api/card/apply", json.dumps({"link": "https://evil.com/x"}).encode())[0] == 400)
        ui.screenshot(path=f"{root}/test/looks.png")
        # Админ: пакетная выдача, статистика, рассылка
        ui.click("#adminTab"); ui.wait_for_selector("#batchLinks"); time.sleep(1)
        check("статистика на экране", ui.locator("#stats .stat").count() == 7 and "пользователей" in ui.inner_text("#stats"))
        ui.fill("#batchLinks", "https://steamcommunity.com/id/vasya\nhttps://steamcommunity.com/profiles/" + C + "\nhttps://evil.com/x\nhttps://steamcommunity.com/id/vasya")
        ui.click("#batchGrant"); time.sleep(2)
        vasya = "76561198000000042"
        check("пакетная выдача: две выданы, чужой сайт и повтор с ошибкой", prof1(vasya) is not None and prof1(C) is not None and "Выдано: 2 из 4" in ui.inner_text("#batchResult") and ui.locator("#batchResult .err").count() == 2)
        ui.fill("#batchLinks", "vasya\n" + C); ui.click("#batchRevoke"); time.sleep(2)
        check("пакетное снятие", prof1(vasya) is None and (prof1(C) or {}).get("supporter") is not True)
        ui.fill("#newsTitle", "Тестовая рассылка"); ui.fill("#newsText", "Всем привет"); ui.click("#newsSend"); time.sleep(1)
        check("рассылка из интерфейса видна в списке и всем", "Тестовая рассылка" in ui.inner_text("#newsList") and any(n["title"] == "Тестовая рассылка" for n in json.loads(http("GET", f"{API}/v1/news")[1])["news"]))
        check("рассылка попала в «Новости» лаунчера", any(n["title"] == "Тестовая рассылка" for n in b("GET", "/api/news")[1]["news"]))
        check("закрепить новость может только администратор", nw("POST", {"pin": 1, "value": True}, tC)[0] == 403)
        b("POST", "/api/admin/news", json.dumps({"title": "Вторая новость", "text": ""}).encode())
        ui.reload(); ui.wait_for_selector("#news article", state="attached"); time.sleep(1.5)
        top = lambda: ui.locator("#news article h3").first.inner_text()
        check("скрепка у администратора на новостях сервера", ui.locator("#news .pin:not(.del)").count() == 2 and top() == "Вторая новость")
        ui.locator("#news article", has_text="Тестовая рассылка").locator(".pin:not(.del)").click(); time.sleep(1.5)
        check("закреплённая новость наверху с подсветкой", top() == "Тестовая рассылка" and ui.locator("#news .card.pinned").count() == 1)
        ui.locator("#news article", has_text="Тестовая рассылка").locator(".pin:not(.del)").click(); time.sleep(1.5)
        check("закрепление снимается", ui.locator("#news .card.pinned").count() == 0)
        check("неверная новость для закрепления", nw("POST", {"pin": 12345, "value": True})[0] == 404)
        for n in json.loads(http("GET", f"{API}/v1/news")[1])["news"]:
            if n["title"] == "Вторая новость": nw("DELETE", {"id": n["id"]})
        ui.click("[data-tab=admin]"); time.sleep(0.5)
        # Удаление новости прямо из вкладки «Новости»
        b("POST", "/api/admin/news", json.dumps({"title": "Лишняя новость", "text": ""}).encode())
        ui.reload(); ui.wait_for_selector("#news article", state="attached"); time.sleep(1.5)
        dl = ui.locator("#news article", has_text="Лишняя новость").locator(".pin.del"); dl.click(); yes(); time.sleep(1.5)
        check("новость удалена кнопкой в «Новостях»", not any(n["title"] == "Лишняя новость" for n in json.loads(http("GET", f"{API}/v1/news")[1])["news"]) and ui.locator("#news article", has_text="Лишняя новость").count() == 0)
        # Жалоба из лаунчера
        ui.click("[data-tab=looks]"); ui.fill("#repLink", "https://steamcommunity.com/profiles/" + A); ui.select_option("#repReason", "для взрослых"); ui.fill("#repNote", "проверка"); ui.click("#repSend"); time.sleep(1)
        check("жалоба из лаунчера дошла до сервера", [(g["id"], g["count"]) for g in json.loads(adm2("GET", "reports")[1])["reports"]] == [(A, 1)])
        adm2("POST", "dismiss", {"id": A})
        check("жалоба на себя отклонена сервером", "нельзя пожаловаться на себя" in b("POST", "/api/report", json.dumps({"link": f"{API}/card/{B}", "reason": "другое"}).encode())[1]["error"])
        # Друзья с модом
        before = b("GET", "/api/state")[1]["config"]
        ui.click("[data-tab=friends]"); ui.wait_for_selector("#friendList .brow"); time.sleep(1)
        ftxt = ui.inner_text("#friendList")
        check(f"друзья с модом найдены: только с оформлением, без себя", ui.locator("#friendList .brow").count() == 2 and "Друг 01 & Ко" in ftxt and "Друг 04 & Ко" in ftxt and "55" not in ftxt)
        check("у друга цвет ника и ссылка на профиль", ui.locator("#friendList .brow", has_text="Друг 01").locator("b").evaluate("e => getComputedStyle(e).color") == "rgb(255, 51, 102)" and ui.locator("#friendList .brow a.btn").first.get_attribute("href").startswith("https://steamcommunity.com/profiles/7656119"))
        tk = ui.locator("#friendList .brow", has_text="Друг 01").locator(".btn.main"); tk.click(); yes(); time.sleep(2)
        check("оформление друга взято одним нажатием", b("GET", "/api/state")[1]["config"]["nameColor"] == "#ff3366")
        b("POST", "/api/settings", json.dumps({"nameColor": before["nameColor"], "status": before["status"]}).encode())
        ui.click("[data-tab=looks]")
        # Баллы, задания, магазин, цели, годовщина
        C = "76561198000000077"; tC = http("GET", f"{API}/test/token/{C}")[1].decode()
        qc = lambda m, path, body=None, tok=tC: (lambda r: (r[0], json.loads(r[1] or b"{}")))(http(m, f"{API}{path}", json.dumps(body).encode() if body is not None else None, H(tok)))
        q0 = qc("GET", "/v1/me/quests")[1]
        check("новичок: 0 баллов, три задания (1 в Steam, 2 в лаунчере), 16 предметов", q0["points"] == 0 and sorted(t["kind"] for t in q0["tasks"]) == ["launcher", "launcher", "steam"] and len(q0["shop"]) == 16)
        check("вход за день даёт 5 баллов, повтор не даёт", qc("POST", "/v1/me/quests", {"task": "login"})[1]["points"] == 5 and qc("POST", "/v1/me/quests", {"task": "login"})[1]["points"] == 5)
        check("чужого задания сегодня нет", qc("POST", "/v1/me/quests", {"task": "nonsense"})[0] == 400)
        ids = [t["id"] for t in q0["tasks"]]
        pts = [qc("POST", "/v1/me/quests", {"task": i})[1]["points"] for i in ids]
        check(f"задания 10+10+10 и бонус 15 за все три {pts}", pts == [15, 25, 50] and qc("POST", "/v1/me/quests", {"task": ids[0]})[1]["points"] == 50)
        check("покупка без баллов отклонена (402)", qc("POST", "/v1/me/shop/buy", {"item": "gr_aurora"})[0] == 402 and qc("POST", "/v1/me/shop/buy", {"item": "bg_nope"})[0] == 400)
        check("баллы выдаёт только администратор", qc("POST", "/v1/me/admin/points", {"id": C, "amount": 300})[0] == 403)
        check("админ выдаёт баллы", adm2("POST", "points", {"id": C, "amount": 300})[0] == 200 and qc("GET", "/v1/me/quests")[1]["points"] == 350 and adm2("POST", "points", {"id": C, "amount": 0})[0] == 400 and adm2("POST", "points", {"id": C, "amount": 99999})[0] == 400)
        by = qc("POST", "/v1/me/shop/buy", {"item": "gr_aurora"})
        check("покупка списывает баллы и записывает предмет", by[0] == 200 and by[1]["points"] == 250 and [i["owned"] for i in by[1]["shop"] if i["id"] == "gr_aurora"] == [True])
        check("повторная покупка (409)", qc("POST", "/v1/me/shop/buy", {"item": "gr_aurora"})[0] == 409)
        check("в профиль нельзя поставить некупленное", qc("PUT", "/v1/me", {"shop": {"frame": "fr_gold"}})[0] == 400 and qc("PUT", "/v1/me", {"shop": {"frame": "gr_aurora"}})[0] == 400)
        check("купленное градиент ставится и виден всем", qc("PUT", "/v1/me", {"nameColor": "#112233", "shop": {"gradient": "gr_aurora"}})[0] == 200 and json.loads(http("GET", f"{API}/v1/profiles?ids={C}")[1])["profiles"][C]["shop"]["gradient"] == "gr_aurora")
        check("годовщина: награда один раз за год", qc("POST", "/v1/me/quests", {"task": "anniv", "year": 2020})[1]["points"] == 350 and qc("POST", "/v1/me/quests", {"task": "anniv", "year": 2020})[0] == 409 and qc("POST", "/v1/me/quests", {"task": "anniv", "year": 1999})[0] == 400)
        # Лаунчер B
        qb = b("GET", "/api/quests")
        check(f"лаунчер: баллы, три задания, вход засчитан сам {qb[1]}", qb[0] == 200 and len(qb[1]["state"]["tasks"]) == 3 and qb[1]["state"]["points"] >= 5 and qb[1]["state"]["loginDone"])
        check("надеть некупленное нельзя", b("POST", "/api/shop/equip", json.dumps({"kind": "frame", "item": "fr_gold"}).encode())[0] == 400 and b("POST", "/api/shop/equip", json.dumps({"kind": "frame", "item": "gr_fire"}).encode())[0] == 400)
        check("админ выдал B баллы через лаунчер", b("POST", "/api/admin/moderate", json.dumps({"action": "points", "link": B, "amount": 500}).encode())[0] == 200)
        bb = b("POST", "/api/shop/buy", json.dumps({"item": "fr_gold"}).encode())
        check("покупка в лаунчере", bb[0] == 200 and any(i["id"] == "fr_gold" and i["owned"] for i in bb[1]["state"]["shop"]))
        check("надевание купленной рамки", b("POST", "/api/shop/equip", json.dumps({"kind": "frame", "item": "fr_gold"}).encode())[0] == 200 and b("GET", "/api/state")[1]["config"]["shop"]["frame"] == "fr_gold")
        check("публикация с купленным предметом", b("POST", "/api/publish")[0] == 200 and json.loads(http("GET", f"{API}/v1/profiles?ids={B}")[1])["profiles"][B]["shop"]["frame"] == "fr_gold")
        check("превью магазина отдаются", len(b("GET", "/api/shop/thumbs")[1]) == 11)
        ann = b("GET", "/api/anniversary")
        check(f"годовщина: сегодня у B (в моке) {ann}", ann[0] == 200 and ann[1]["today"] is True and ann[1]["years"] >= 13)
        c1 = b("POST", "/api/anniversary/claim"); c2 = b("POST", "/api/anniversary/claim")
        check(f"награду за годовщину можно забрать один раз {c1[0]} {c2}", c1[0] == 200 and c2[0] == 400 and "уже получена" in c2[1]["error"])
        b("POST", "/api/shop/equip", json.dumps({"kind": "frame", "item": ""}).encode()); b("POST", "/api/publish")
        # Цели
        ga = lambda body: b("POST", "/api/goals", json.dumps(body).encode())
        g1 = ga({"action": "add", "text": "Пройти игру", "target": 3})
        check("цель добавлена", g1[0] == 200 and g1[1]["goals"][0]["text"] == "Пройти игру" and g1[1]["goals"][0]["progress"] == 0)
        gid = g1[1]["goals"][0]["id"]
        check("прогресс не выходит за пределы", ga({"action": "progress", "id": gid, "delta": 5})[1]["goals"][0]["progress"] == 3 and ga({"action": "progress", "id": gid, "delta": 5})[1]["goals"][0]["done"] is True)
        check("пустая цель отклонена, лишний шаг отклонён", ga({"action": "add", "text": "  "})[0] == 400 and ga({"action": "add", "text": "x", "target": 10000})[0] == 400)
        check("цель удаляется", ga({"action": "delete", "id": gid})[1]["goals"] == [] and b("GET", "/api/goals")[1]["goals"] == [])
        # Недельный сундук
        wk = qc("GET", "/v1/me/quests")[1]["week"]
        check(f"неделя: нужно 5 дней, у C сегодня 1 {wk}", wk["need"] == 5 and wk["days"] == 1 and wk["claimed"] is False)
        check("сундук раньше времени не открывается", qc("POST", "/v1/me/chest")[0] == 400)
        http("GET", f"{API}/test/pts?id={C}&n=5")
        before = qc("GET", "/v1/me/quests")[1]
        ch = qc("POST", "/v1/me/chest")
        drop = ch[1].get("chest", {})
        after_owned = sum(1 for i in ch[1]["shop"] if i["owned"]); before_owned = sum(1 for i in before["shop"] if i["owned"])
        check(f"сундук открылся и дал награду {drop}", ch[0] == 200 and ((drop["kind"] == "points" and drop["points"] in (60, 80, 100, 150) and ch[1]["points"] == before["points"] + drop["points"]) or (drop["kind"] == "item" and after_owned == before_owned + 1 and ch[1]["points"] == before["points"])) and ch[1]["week"]["claimed"] is True)
        check("второй раз за неделю нельзя (409)", qc("POST", "/v1/me/chest")[0] == 409)
        check("сундук у лаунчера: рано нельзя", b("POST", "/api/chest")[0] == 400)
        # Замок на лаунчер
        check("замок не включён", b("GET", "/api/state")[1]["lockEnabled"] is False)
        check("короткий пароль отклонён", b("POST", "/api/lock/set", json.dumps({"password": "123"}).encode())[0] == 400)
        check("пароль поставлен, окно остаётся открытым", b("POST", "/api/lock/set", json.dumps({"password": "1234"}).encode())[0] == 200 and b("GET", "/api/state")[1]["lockEnabled"] is True and "config" in b("GET", "/api/state")[1])
        check("в папке лежит только хэш, пароля нет", "1234" not in open(bdir + "/lock.json").read() and "hash" in open(bdir + "/lock.json").read())
        check("«заблокировать сейчас»", b("POST", "/api/lock/now")[0] == 200 and b("GET", "/api/state")[1] == {"version": b("GET", "/api/state")[1]["version"], "locked": True, "lockEnabled": True})
        lk = b("GET", "/api/goals"); check(f"пока закрыто, остальные запросы получают 423 {lk[0]}", lk[0] == 423 and b("POST", "/api/settings", json.dumps({"nameColor": "#123456"}).encode())[0] == 423)
        w1 = b("POST", "/api/unlock", json.dumps({"password": "nope"}).encode()); check("неверный пароль", w1[0] == 400 and "неверный пароль" in w1[1]["error"] and b("GET", "/api/goals")[0] == 423)
        check("верный пароль открывает", b("POST", "/api/unlock", json.dumps({"password": "1234"}).encode())[0] == 200 and b("GET", "/api/goals")[0] == 200)
        check("смена пароля с неверным текущим отклонена", b("POST", "/api/lock/set", json.dumps({"current": "zzzz", "password": "abcd"}).encode())[0] == 400)
        check("смена пароля", b("POST", "/api/lock/set", json.dumps({"current": "1234", "password": "abcd"}).encode())[0] == 200)
        b("POST", "/api/lock/now"); check("новый пароль работает, старый нет", b("POST", "/api/unlock", json.dumps({"password": "1234"}).encode())[0] == 400 and b("POST", "/api/unlock", json.dumps({"password": "abcd"}).encode())[0] == 200)
        # Замок в окне
        b("POST", "/api/lock/now"); ui.reload(); ui.wait_for_selector("#lockScreen", state="visible"); time.sleep(0.4)
        check("окно пароля закрывает лаунчер", ui.is_visible("#lockScreen") and "заблокирован" in ui.inner_text("#lockScreen"))
        ui.fill("#lockPw", "xxxx"); ui.click("#lockGo"); time.sleep(0.6)
        check("в окне неверный пароль показывает ошибку", "неверный пароль" in ui.inner_text("#lockErr") and ui.is_visible("#lockScreen"))
        errors[:] = [x for x in errors if "status of 423" not in x]
        i400 = [i for i, x in enumerate(errors) if "status of 400" in x]
        if i400: errors.pop(i400[-1])
        ui.fill("#lockPw", "abcd"); ui.press("#lockPw", "Enter"); time.sleep(1.5); ui.wait_for_selector("#stateBox", state="attached")
        check("верный пароль открывает окно", not ui.is_visible("#lockScreen"))
        # Окошко задания и снятия пароля
        ui.click("[data-tab=settings]"); time.sleep(0.4)
        ui.locator("#lockRow .btn", has_text="Убрать пароль").click(); ui.locator(".dlg input[type=password]").first.fill("abcd"); ui.locator(".dlg .cyes").click(); time.sleep(1.2)
        check("пароль убран через окно", b("GET", "/api/state")[1]["lockEnabled"] is False)
        ui.locator("#lockRow .btn", has_text="Поставить пароль").click(); ins = ui.locator(".dlg input[type=password]")
        ins.nth(0).fill("secret1"); ins.nth(1).fill("other"); ui.locator(".dlg .cyes").click(); time.sleep(0.3)
        check("несовпадающие пароли не принимаются", "не совпадают" in ui.inner_text(".dlg.confirm") and b("GET", "/api/state")[1]["lockEnabled"] is False)
        ins.nth(1).fill("secret1"); ui.locator(".dlg .cyes").click(); ui.wait_for_selector(".dlg.confirm .ctext", state="visible"); time.sleep(0.5)
        rem = ui.inner_text(".dlg.confirm")
        check(f"после пароля напоминание запомнить его {rem[:60]}", "Запомните пароль" in rem and "lock.json" in rem and b("GET", "/api/state")[1]["lockEnabled"] is True)
        ui.locator(".dlg.confirm .cyes").click(); time.sleep(0.4)
        check("напоминание закрывается кнопкой «Понятно»", ui.locator(".dlg.confirm").count() == 0)
        b("POST", "/api/lock/remove", json.dumps({"current": "secret1"}).encode())
        # Режим стримера
        ui.click("[data-tab=settings]"); ui.check("#streamer"); time.sleep(1.2)
        check("режим стримера: сохранён и размывает ID", b("GET", "/api/state")[1]["config"]["streamer"] is True and "blur" in ui.evaluate("getComputedStyle(document.getElementById('who')).filter") and ui.evaluate("document.body.classList.contains('streamer')"))
        ui.click("[data-tab=points]"); time.sleep(0.8)
        check("в режиме стримера баллы и друзья размыты", "blur" in ui.evaluate("getComputedStyle(document.getElementById('ptsBox')).filter") and "blur" in ui.evaluate("getComputedStyle(document.getElementById('friendList')).filter"))
        ui.click("[data-tab=settings]"); ui.uncheck("#streamer"); time.sleep(1.2)
        check("режим стримера выключается", b("GET", "/api/state")[1]["config"]["streamer"] is False and ui.evaluate("getComputedStyle(document.getElementById('who')).filter") == "none")
        # Вид вкладок
        ui.click("[data-tab=points]"); ui.wait_for_selector("#shopBox .shopitem"); time.sleep(1)
        check("в «Баллах» витрина: 16 предметов, годовщина", ui.locator("#shopBox .shopitem").count() == 16 and "Годовщина" in ui.inner_text("#tab-points"))
        check("в «Баллах» видны задания и кнопки", ui.locator("#ptsBox .brow").count() == 3 and ui.locator("#shopBox .shopitem").count() == 16)
        ui.screenshot(path=f"{root}/test/ui_points.png")
        http("GET", f"{API}/test/pts?id={B}&n=5"); ui.click("#ptsRefresh"); time.sleep(1)
        ob = ui.locator("#ptsBox .chest .btn.main")
        check("в «Баллах» сундук готов к открытию", ob.is_enabled() and "5 из 5" in ui.inner_text("#ptsBox .chest"))
        ob.click(); ui.wait_for_selector(".dlg.confirm .ctext", state="visible"); time.sleep(0.3)
        check("окно с наградой из сундука", "В сундуке" in ui.inner_text(".dlg.confirm"))
        ui.locator(".dlg.confirm .cyes").click(); time.sleep(0.8)
        check("после открытия сундук помечен открытым", ui.locator("#ptsBox .chest .btn.main").inner_text() == "Сундук открыт" and ui.locator("#ptsBox .chest .btn.main").is_disabled())
        ui.click("[data-tab=goals]"); ui.fill("#goalText", "Выбить 20 достижений"); ui.fill("#goalTarget", "20"); ui.click("#goalAdd"); ui.wait_for_selector("#goalList .goal"); time.sleep(0.5)
        check("цель из интерфейса", "Выбить 20 достижений" in ui.inner_text("#goalList") and "0 / 20" in ui.inner_text("#goalList"))
        ui.screenshot(path=f"{root}/test/ui_goals.png")
        ga({"action": "delete", "id": b("GET", "/api/goals")[1]["goals"][0]["id"]})
        ui.click("[data-tab=news]")
        # Новая версия
        check("плашки обновления нет", b("GET", "/api/state")[1]["update"] is None)
        b("POST", "/api/admin/moderate", json.dumps({"action": "release", "version": "9.9.9", "url": "https://x.test/new", "notes": "Тест"}).encode())
        ui.reload(); ui.wait_for_selector("#update", state="attached"); time.sleep(1.2)
        check("плашка обновления видна с номером версии", ui.is_visible("#update") and "9.9.9" in ui.inner_text("#updateText") and "Тест" in ui.inner_text("#updateText"))
        check("старая версия не считается новой", b("POST", "/api/admin/moderate", json.dumps({"action": "release", "version": "0.0.1", "url": "https://x.test/old"}).encode())[0] == 200 and b("GET", "/api/state")[1]["update"] is None)
        check("ссылка с чужой схемой не принимается", b("POST", "/api/admin/moderate", json.dumps({"action": "release", "version": "9.9.9", "url": "http://x.test"}).encode())[0] == 400)
        b("POST", "/api/admin/moderate", json.dumps({"action": "release", "version": "", "url": ""}).encode())
        # Админ: жалобы и блокировка из интерфейса
        for who in (tI, tJ): http("POST", f"{API}/v1/me/report", json.dumps({"id": A, "reason": "другое", "note": "из теста"}).encode(), {"Authorization": "Bearer " + who})
        ui.click("[data-tab=admin]"); time.sleep(1.5)
        check("жалобы показаны в «Админе»", ui.locator("#reportList .rep").count() == 1 and A in ui.inner_text("#reportList") and "жалоб: 2" in ui.inner_text("#reportList"))
        rb = ui.locator("#reportList .rep .btn", has_text="Отклонить"); rb.click(); time.sleep(1.2)
        check("жалобы отклоняются из интерфейса", "Жалоб нет" in ui.inner_text("#reportList"))
        ui.fill("#banLink", "https://steamcommunity.com/profiles/" + E); ui.fill("#banReason", "тест"); ui.click("#banGo"); yes(); time.sleep(1.5)
        check("блокировка из интерфейса", E in ui.inner_text("#banList") and json.loads(http("GET", f"{API}/v1/ban/{E}")[1])["banned"] is True)
        ui.locator("#banList .brow", has_text=E).locator(".btn").click(); time.sleep(1.2)
        check("разблокировка из интерфейса", E not in ui.inner_text("#banList") and json.loads(http("GET", f"{API}/v1/ban/{E}")[1])["banned"] is False)
        ui.fill("#annText", "Тест объявления"); ui.fill("#annTplName", "Первая"); ui.click("#annTplSave"); time.sleep(1)
        ui.fill("#annText", ""); ui.select_option("#annTpl", "Первая"); ui.click("#annTplUse")
        check("заготовка объявления подставляется", ui.input_value("#annText") == "Тест объявления")
        ui.click("#annGo"); time.sleep(1.2)
        check("объявление из интерфейса", json.loads(http("GET", f"{API}/v1/announce")[1])["text"] == "Тест объявления")
        ui.click("#annOff"); time.sleep(1)
        ui.click("#annTplDel"); time.sleep(1)
        check("заготовка удалена", ui.locator("#annTpl option").first.inner_text() == "Заготовок нет")
        ui.fill("#pollQ", "Нравится?"); ui.locator(".pollOpt").nth(0).fill("Да"); ui.locator(".pollOpt").nth(1).fill("Нет"); ui.click("#pollNew"); time.sleep(1.5)
        ui.click('[data-tab="news"]'); time.sleep(1.5)
        check("опрос виден в новостях", "Нравится?" in ui.inner_text("#pollBox"))
        ui.locator("#pollBox button", has_text="Да").click(); time.sleep(1.5)
        check("после голоса видны результаты", "100%" in ui.inner_text("#pollBox"))
        ui.click('[data-tab="admin"]'); ui.click("#pollClear"); time.sleep(1)
        ui.evaluate("document.querySelector('details').open = true") if False else ui.locator("summary", has_text="списком").click(); ui.fill("#banMany", "76561198000000201\n76561198000000202\nне-ссылка"); ui.fill("#banReason", "список"); ui.click("#banManyGo"); yes(); time.sleep(2.5)
        check("пакетная блокировка", "Заблокировано: 2" in ui.inner_text("#banManyOut") and json.loads(http("GET", f"{API}/v1/ban/76561198000000201")[1])["banned"] is True)
        for x in ("76561198000000201", "76561198000000202"): adm2("POST", "unban", {"id": x})
        ui.click('[data-tab="profile"]'); ui.locator("#weatherRow button", has_text="Дождь").click(); time.sleep(1)
        check("эффект выбран в интерфейсе", "sel" in (ui.locator("#weatherRow button", has_text="Дождь").get_attribute("class") or ""))
        ui.locator("#weatherRow button", has_text="Без эффекта").click(); time.sleep(0.8)
        ui.click("[data-tab=admin]"); time.sleep(0.5)
        d1 = ui.locator("#newsList .brow", has_text="Тестовая рассылка").locator(".btn"); d1.click(); yes(); time.sleep(1)
        check("новость удаляется из интерфейса", not any(n["title"] == "Тестовая рассылка" for n in json.loads(http("GET", f"{API}/v1/news")[1])["news"]))
        ui.click("[data-tab=profile]")
        cat = b("GET", "/api/catalog")[1]; ids = [x["id"] for x in cat["items"]]
        check(f"каталог: сервер и встроенные {ids}", ids == ["hello", "evil", "click-effects", "copy-buttons", "hotkeys", "liquid-glass", "live-background", "loading-animation", "neon", "price-convert", "rounded-avatars", "seasons", "typography", "visual-hours"])
        check("плагин с вложенным путём не ставится", b("POST", "/api/catalog/install?id=evil")[0] == 400 and not os.path.exists(bdir + "/plugins/escape.js") and not os.path.exists(bdir + "/plugins/evil"))
        check("несуществующий плагин", b("POST", "/api/catalog/install?id=nope")[0] == 400)
        check("установка из каталога", b("POST", "/api/catalog/install?id=hello")[0] == 200 and os.path.exists(bdir + "/plugins/hello/m.js"))
        st = b("GET", "/api/state")[1]
        check("установленный плагин выключен", "hello" in [p["id"] for p in st["plugins"]] and "hello" not in st["config"]["enabledPlugins"])
        ui.click("[data-tab=catalog]"); ui.wait_for_selector("#catalog .card"); time.sleep(0.4); ui.screenshot(path=f"{root}/test/catalog.png")
        check("в интерфейсе четырнадцать плагинов", ui.locator("#catalog .card").count() == 14)
        b("POST", "/api/settings", json.dumps({"enabledPlugins": ["hello"]}).encode())
        check("удаление из каталога", b("POST", "/api/catalog/remove?id=hello")[0] == 200 and not os.path.exists(bdir + "/plugins/hello") and b("GET", "/api/state")[1]["config"]["enabledPlugins"] == [])
        ui.click("[data-tab=profile]")
        ui.set_input_files("#background", files=[{"name": "bg.png", "mimeType": "image/png", "buffer": b1.getvalue()}])
        ui.set_input_files("#frame", files=[{"name": "f.png", "mimeType": "image/png", "buffer": b2.getvalue()}])
        ui.set_input_files("#banner", files=[{"name": "n.png", "mimeType": "image/png", "buffer": b3.getvalue()}])
        time.sleep(1.5)
        time.sleep(0.5); ui.screenshot(path=f"{root}/test/ui_profile.png"); ui.click("[data-tab=addons]")
        ui.locator(".plugin", has_text="Круглые аватарки").locator("input").click(); ui.wait_for_selector(".dlg.confirm .cno", state="visible"); ui.click(".dlg.confirm .cno"); time.sleep(0.6)
        check("«Нет» не включает плагин и снимает галочку", b("GET", "/api/state")[1]["config"]["enabledPlugins"] == [] and not ui.locator(".plugin", has_text="Круглые аватарки").locator("input").is_checked())
        ui.locator(".plugin", has_text="Круглые аватарки").locator("input").click(); yes(); time.sleep(1)
        check("интерфейс: плагин включается", "rounded-avatars" in b("GET", "/api/state")[1]["config"]["enabledPlugins"])
        check("шестерёнка у каждого плагина", ui.locator(".plugin .gear").count() == 4)
        ui.click("[data-tab=fonts]"); ui.wait_for_selector(".fcard")
        check("каталог шрифтов", ui.locator(".fcard").count() >= 20)
        ui.click("[data-kind=mono]"); check("фильтр по виду", 2 <= ui.locator(".fcard").count() <= 5)
        ui.locator(".fcard", has_text="Consolas").click(); time.sleep(1)
        check("шрифт сохранён", b("GET", "/api/state")[1]["config"]["font"] == "Consolas")
        pg.reload(); check("шрифт применён к странице", wait("getComputedStyle(document.body).fontFamily.startsWith('Consolas')"))
        check("свой шрифт с кавычками отклонён", b("POST", "/api/settings", json.dumps({"font": 'x"}body{display:none}'}).encode())[0] == 400)
        b("POST", "/api/settings", json.dumps({"font": ""}).encode()); pg.reload()
        check("шрифт снимается", wait("!document.getElementById('steamskin-font')"))
        ui.click("[data-tab=addons]")
        gear = ui.locator(".plugin", has_text="Визуальные часы").locator(".gear")
        gear.hover(); time.sleep(1.0)
        check("шестерёнка вращается при наведении", gear.locator("svg").evaluate("e => getComputedStyle(e).transform").startswith("matrix(-1"))
        gear.click(); ui.wait_for_selector("#modal .dlg", state="visible")
        ui.fill("#modal input[data-key=addHours]", "777"); time.sleep(0.3); ui.screenshot(path=f"{root}/test/gear_menu.png")
        ui.click("#mSave"); time.sleep(1)
        check("меню сохраняет настройки", b("GET", "/api/state")[1]["config"]["pluginSettings"]["visual-hours"]["addHours"] == 777 and not ui.is_visible("#modal"))
        ui.locator(".plugin", has_text="Круглые аватарки").locator(".gear").click()
        check("у плагина без настроек — пояснение", "нет настроек" in ui.inner_text("#mBody")); ui.keyboard.press("Escape")
        check("Esc закрывает меню", not ui.is_visible("#modal"))
        bad400 = [x for x in errors if "status of 400" in x]
        check("ровно три ожидаемые ошибки 400 (проверка неверных ссылок)", len(bad400) == 3); errors[:] = [x for x in errors if x not in bad400]
        check(f"интерфейс без ошибок {errors}", not errors)
        for tab in ("look", "settings"):
            ui.click(f"[data-tab={tab}]"); time.sleep(0.3); ui.screenshot(path=f"{root}/test/ui_{tab}.png")
        ui.set_viewport_size({"width": 420, "height": 800}); ui.click("[data-tab=news]")
        check("узкое окно без горизонтальной прокрутки", ui.evaluate("document.documentElement.scrollWidth <= innerWidth"))
        a_del = http("DELETE", f"{API}/v1/me", None, {"Authorization": "Bearer " + tokenA})
        check("удаление данных (оплаченный значок остаётся)", a_del[0] == 200 and json.loads(http("GET", f"{API}/v1/profiles?ids={A}")[1])["profiles"] == {A: {"supporter": True, "badge": "owner"}}
              and http("GET", f"{API}/v1/image/{A}/background")[0] == 404)
        c.close(); time.sleep(5)
        check("мод ждёт Steam в фоне после его закрытия", pb.poll() is None)
        b("POST", "/api/quit"); pb.wait(timeout=5)
        log = open(bdir + "/steamskin.log").read()
        if log: print("--- лог приложения ---\n" + log[:3000])
finally:
    for p in procs:
        if p.poll() is None: p.kill()
    srv.shutdown(); shutil.rmtree(tmp, ignore_errors=True)
print("ПРОВАЛЕНО:" if fails else "ВСЁ ПРОШЛО", fails if fails else "")
sys.exit(bool(fails))
