#!/usr/bin/env python3
"""Met les liens de téléchargement de la vitrine à la version donnée.

  scripts/vitrine-version.py 0.28.2

Chaque fichier est d'abord essayé. Windows, Linux et Android doivent être en ligne, sinon rien ne change. Le paquet macOS
peut arriver plus tard (runner GitHub) : ses boutons gardent alors leur version, affichée sur la carte ; relancer la
commande quand il est là.
"""
import pathlib
import re
import sys
import urllib.error
import urllib.request

ROOT = pathlib.Path(__file__).resolve().parent.parent
PAGES = {"vitrine/index.html": "Version {} pour l'instant.", "vitrine/en/index.html": "Version {} for now."}
VERSION = r"\d+\.\d+\.\d+"
LINK = re.compile(r'https://github\.com/[^"]*/releases/download/v[^"]*')
NOTE = re.compile(r' <span class="macv">[^<]*</span>')


def online(url):
    """Vrai si le début du fichier se télécharge (une requête HEAD est parfois refusée)."""
    try:
        with urllib.request.urlopen(urllib.request.Request(url, headers={"Range": "bytes=0-0"}), timeout=30) as r:
            return r.status in (200, 206)
    except urllib.error.HTTPError as e:
        if e.code == 404:
            return False
        raise


def update(page, note, new, is_online):
    """Page à jour, et vrai si macOS y est aussi. Lève SystemExit si un autre paquet manque."""
    old = re.search(r'class="kicker">[^<]*v(' + VERSION + ")", page).group(1)
    lines = NOTE.sub("", page).split("\n")
    mac = [i for i, l in enumerate(lines) if LINK.search(l) and "-macos-" in l]
    for i, l in enumerate(lines):
        if i not in mac:
            lines[i] = l.replace(old, new)
    missing = [u for i, l in enumerate(lines) if i not in mac for u in LINK.findall(l) if not is_online(u)]
    if missing:
        raise SystemExit("pas encore en ligne, rien n'est changé :\n  " + "\n  ".join(missing))
    new_mac = [re.sub(VERSION, new, lines[i]) for i in mac]
    ready = all(is_online(u) for l in new_mac for u in LINK.findall(l))
    if ready:
        for i, l in zip(mac, new_mac):
            lines[i] = l
    else:
        kept = re.search(VERSION, lines[mac[0]]).group()
        i = mac[0] - 1  # la phrase de la carte, juste au-dessus des boutons
        lines[i] = lines[i].replace("</p>", f' <span class="macv">{note.format(kept)}</span></p>')
    return "\n".join(lines), ready


def main():
    if len(sys.argv) != 2 or not re.fullmatch(VERSION, sys.argv[1]):
        raise SystemExit("usage : scripts/vitrine-version.py <version, sans v>")
    new, seen = sys.argv[1], {}

    def cached(url):
        if url not in seen:
            seen[url] = online(url)
        return seen[url]

    out = {p: update((ROOT / p).read_text(encoding="utf-8"), note, new, cached) for p, note in PAGES.items()}
    for p, (text, _) in out.items():
        (ROOT / p).write_text(text, encoding="utf-8")
    ready = all(r for _, r in out.values())
    print(f"vitrine : {new}" + ("" if ready else " ; macOS pas encore en ligne, ses boutons gardent leur version"))


if __name__ == "__main__":
    main()
