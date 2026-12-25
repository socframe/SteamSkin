#!/usr/bin/env python3
"""Собирает catalog.json из папок плагинов.

Использование: python make_catalog.py папка_с_плагинами catalog.json
Внутри папки — по одной папке на плагин, в каждой plugin.json и файлы плагина (только текст).
"""
import json, os, sys

def build(root):
    items = []
    for name in sorted(os.listdir(root)):
        d = os.path.join(root, name)
        meta = os.path.join(d, "plugin.json")
        if not os.path.isfile(meta):
            continue
        with open(meta, encoding="utf-8-sig") as f:
            m = json.load(f)
        files = {}
        for fn in sorted(os.listdir(d)):
            p = os.path.join(d, fn)
            if os.path.isfile(p):
                with open(p, encoding="utf-8-sig") as f:
                    files[fn] = f.read()
        items.append({"id": name, "name": m.get("name", name), "version": m.get("version", ""),
                      "author": m.get("author", ""), "description": m.get("description", ""),
                      "matches": m.get("matches", []), "files": files})
    return items

if __name__ == "__main__":
    if len(sys.argv) != 3:
        sys.exit(__doc__)
    items = build(sys.argv[1])
    with open(sys.argv[2], "w", encoding="utf-8") as f:
        json.dump(items, f, ensure_ascii=False, indent=1)
    print("плагинов в каталоге:", len(items))
