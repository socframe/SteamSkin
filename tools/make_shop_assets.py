# Рисует фоны и рамки магазина. Запуск: python3 tools/make_shop_assets.py (нужен Pillow)
import math, random, colorsys
from PIL import Image, ImageDraw, ImageFilter
OUT = "app/shop/"
W, H = 1280, 720
random.seed(7)

def vgrad(stops, w=W, h=H):
    img = Image.new("RGB", (w, h)); px = img.load()
    for y in range(h):
        t = y / (h - 1)
        for i in range(len(stops) - 1):
            a, ca = stops[i]; b, cb = stops[i + 1]
            if a <= t <= b:
                k = (t - a) / (b - a)
                c = tuple(int(ca[j] + (cb[j] - ca[j]) * k) for j in range(3)); break
        for x in range(w): px[x, y] = c
    return img

def glow(img, items, blur):
    layer = Image.new("RGB", img.size, (0, 0, 0)); d = ImageDraw.Draw(layer)
    for kind, xy, col in items:
        (d.ellipse if kind == "o" else d.rectangle)(xy, fill=col)
    layer = layer.filter(ImageFilter.GaussianBlur(blur))
    from PIL import ImageChops
    return ImageChops.screen(img, layer)

def save(name, img):
    img.save(OUT + name + ".jpg", quality=80, optimize=True)
    img.resize((320, 180), Image.LANCZOS).save(OUT + name + "_t.jpg", quality=80, optimize=True)

# закат
im = vgrad([(0, (28, 24, 74)), (0.45, (178, 66, 110)), (0.7, (250, 140, 60)), (1, (40, 20, 40))])
im = glow(im, [("o", (480, 330, 800, 650), (255, 200, 90))], 50)
d = ImageDraw.Draw(im)
for base, col, amp in [(560, (60, 30, 60), 70), (630, (30, 15, 36), 50)]:
    pts = [(0, H)]; ph = random.random() * 6
    for x in range(0, W + 20, 20): pts.append((x, base - amp * (0.5 + 0.5 * math.sin(x / 140 + ph)) - amp * 0.3 * math.sin(x / 47)))
    pts.append((W, H)); d.polygon(pts, fill=col)
save("bg_sunset", im)

# неоновый город
im = vgrad([(0, (8, 6, 30)), (0.6, (40, 10, 70)), (1, (10, 6, 30))])
d = ImageDraw.Draw(im); x = 0; items = []
while x < W:
    w = random.randint(50, 120); h = random.randint(180, 520); col = random.choice([(255, 40, 200), (40, 220, 255), (160, 80, 255)])
    d.rectangle((x, H - h, x + w, H), fill=(14, 10, 38))
    for yy in range(H - h + 14, H - 10, 28):
        for xx in range(x + 8, x + w - 10, 20):
            if random.random() < 0.45: d.rectangle((xx, yy, xx + 8, yy + 12), fill=col)
    items.append(("r", (x, H - h, x + w, H - h + 6), col)); x += w + random.randint(4, 14)
im = glow(im, items, 10)
save("bg_neon", im)

# космос
im = Image.new("RGB", (W, H), (3, 3, 12))
for cx, cy, r, col in [(350, 250, 330, (90, 40, 160)), (900, 450, 380, (30, 90, 170)), (650, 120, 240, (160, 40, 110))]:
    im = glow(im, [("o", (cx - r, cy - r, cx + r, cy + r), tuple(int(c * 0.55) for c in col))], 120)
d = ImageDraw.Draw(im)
for _ in range(420):
    x, y = random.randint(0, W), random.randint(0, H); b = random.randint(120, 255); r = random.choice([0, 0, 0, 1])
    d.ellipse((x - r, y - r, x + r, y + r), fill=(b, b, min(255, b + 20)))
save("bg_space", im)

# лес
im = vgrad([(0, (190, 225, 200)), (0.5, (70, 140, 100)), (1, (16, 48, 40))])
d = ImageDraw.Draw(im)
for layer, (col, size, y0) in enumerate([((70, 130, 96), 90, 470), ((40, 96, 70), 120, 540), ((18, 56, 44), 160, 640)]):
    x = -40
    while x < W + 60:
        h = size * random.uniform(1.0, 1.7); w = h * 0.45
        d.polygon([(x, y0), (x + w / 2, y0 - h), (x + w, y0)], fill=col); d.rectangle((x + w * 0.45, y0, x + w * 0.55, y0 + 40), fill=col)
        x += w * random.uniform(0.5, 0.9)
    d.rectangle((0, y0 + 20, W, H), fill=col)
im = im.filter(ImageFilter.GaussianBlur(1.2))
save("bg_forest", im)

# сакура
im = vgrad([(0, (255, 226, 236)), (1, (236, 150, 186))])
layer = Image.new("RGBA", (W, H), (0, 0, 0, 0)); d = ImageDraw.Draw(layer)
for _ in range(90):
    r = random.randint(8, 46); x, y = random.randint(0, W), random.randint(0, H)
    d.ellipse((x - r, y - r, x + r, y + r), fill=(255, 255, 255, random.randint(40, 120)))
layer = layer.filter(ImageFilter.GaussianBlur(3)); im = Image.alpha_composite(im.convert("RGBA"), layer).convert("RGB")
d = ImageDraw.Draw(im)
for _ in range(60):
    x, y = random.randint(0, W), random.randint(0, H); s = random.randint(8, 16); a = random.random() * 3
    d.ellipse((x, y, x + s, y + s * 0.6), fill=(255, 150, 180))
save("bg_sakura", im)

# лёд
im = vgrad([(0, (225, 244, 255)), (0.6, (150, 200, 235)), (1, (60, 110, 170))])
layer = Image.new("RGBA", (W, H), (0, 0, 0, 0)); d = ImageDraw.Draw(layer)
for _ in range(34):
    cx, cy = random.randint(0, W), random.randint(0, H); r = random.randint(60, 220)
    pts = [(cx + r * math.cos(a) * random.uniform(0.5, 1), cy + r * math.sin(a) * random.uniform(0.5, 1)) for a in [i * 2 * math.pi / 6 for i in range(6)]]
    d.polygon(pts, fill=(255, 255, 255, random.randint(20, 70)), outline=(255, 255, 255, 120))
im = Image.alpha_composite(im.convert("RGBA"), layer.filter(ImageFilter.GaussianBlur(1))).convert("RGB")
save("bg_ice", im)

# ---- рамки 256x256: кайма вокруг центра, который занимает аватар
S, T = 256, 24  # размер и толщина каймы
def frame(name, painter):
    base = Image.new("RGBA", (S, S), (0, 0, 0, 0)); painter(base)
    mask = Image.new("L", (S, S), 0); md = ImageDraw.Draw(mask)
    md.rounded_rectangle((0, 0, S - 1, S - 1), 18, fill=255); md.rectangle((T, T, S - 1 - T, S - 1 - T), fill=0)
    out = Image.new("RGBA", (S, S), (0, 0, 0, 0)); out.paste(base, (0, 0), mask); out.save(OUT + name + ".png", optimize=True)

def diag(img, c1, c2):
    px = img.load()
    for y in range(S):
        for x in range(S):
            k = (x + y) / (2 * S); px[x, y] = tuple(int(c1[i] + (c2[i] - c1[i]) * k) for i in range(3)) + (255,)

def gold(im):
    diag(im, (255, 226, 120), (176, 120, 20)); d = ImageDraw.Draw(im)
    d.rounded_rectangle((4, 4, S - 5, S - 5), 16, outline=(255, 250, 210, 255), width=3); d.rectangle((T - 3, T - 3, S - T + 2, S - T + 2), outline=(110, 70, 10, 255), width=3)
    for cx, cy in [(12, 12), (S - 12, 12), (12, S - 12), (S - 12, S - 12)]: d.ellipse((cx - 7, cy - 7, cx + 7, cy + 7), fill=(255, 245, 190, 255), outline=(120, 80, 10, 255), width=2)
def neon(im):
    diag(im, (0, 230, 255), (255, 40, 210)); d = ImageDraw.Draw(im); d.rectangle((T - 2, T - 2, S - T + 1, S - T + 1), outline=(255, 255, 255, 255), width=2)
def pixel(im):
    d = ImageDraw.Draw(im); b = 16
    for y in range(0, S, b):
        for x in range(0, S, b): d.rectangle((x, y, x + b - 1, y + b - 1), fill=random.choice([(60, 200, 90, 255), (30, 130, 60, 255), (20, 70, 40, 255), (120, 240, 140, 255)]))
def rainbow(im):
    px = im.load(); c = S / 2
    for y in range(S):
        for x in range(S):
            h = (math.atan2(y - c, x - c) / (2 * math.pi)) % 1; r, g, b = colorsys.hsv_to_rgb(h, 0.85, 1); px[x, y] = (int(r * 255), int(g * 255), int(b * 255), 255)
def ice(im):
    diag(im, (235, 250, 255), (110, 170, 230)); d = ImageDraw.Draw(im)
    for i in range(0, S, 22):
        d.polygon([(i, 0), (i + 11, 12), (i + 22, 0)], fill=(255, 255, 255, 255)); d.polygon([(i, S), (i + 11, S - 12), (i + 22, S)], fill=(255, 255, 255, 255))
        d.polygon([(0, i), (12, i + 11), (0, i + 22)], fill=(255, 255, 255, 255)); d.polygon([(S, i), (S - 12, i + 11), (S, i + 22)], fill=(255, 255, 255, 255))
for n, f in [("fr_gold", gold), ("fr_neon", neon), ("fr_pixel", pixel), ("fr_rainbow", rainbow), ("fr_ice", ice)]: frame(n, f)
print("готово")
