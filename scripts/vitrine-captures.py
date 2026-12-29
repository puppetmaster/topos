#!/usr/bin/env python3
"""Captures d'écran pour le site vitrine (vitrine/img), par Chromium headless (protocole DevTools).

Usage : scripts/vitrine-captures.py captures.json dossier-de-sortie (voir vitrine/README.md).
Dépendance : python3-websockets."""
import asyncio, base64, json, subprocess, sys, time, urllib.request, os
import websockets

PORT = 9333

async def main(shots, out):
    prof = os.path.join(out, ".chr")
    p = subprocess.Popen(["chromium", "--headless=new", "--no-sandbox", "--hide-scrollbars", "--accept-lang=fr-FR",
                          f"--remote-debugging-port={PORT}", f"--user-data-dir={prof}", "about:blank"],
                         stdout=subprocess.DEVNULL, stderr=subprocess.DEVNULL)
    try:
        for _ in range(50):
            try:
                tabs = json.load(urllib.request.urlopen(f"http://127.0.0.1:{PORT}/json"))
                ws_url = [t for t in tabs if t["type"] == "page"][0]["webSocketDebuggerUrl"]
                break
            except Exception:
                time.sleep(0.2)
        async with websockets.connect(ws_url, max_size=None) as ws:
            n = 0
            async def cmd(method, **params):
                nonlocal n
                n += 1
                mid = n
                await ws.send(json.dumps({"id": mid, "method": method, "params": params}))
                while True:
                    m = json.loads(await ws.recv())
                    if m.get("id") == mid:
                        if "error" in m:
                            raise RuntimeError(f"{method}: {m['error']}")
                        return m.get("result", {})
            for s in shots:
                mobile = s.get("mobile", False)
                await cmd("Emulation.setDeviceMetricsOverride", width=s["w"], height=s["h"],
                          deviceScaleFactor=s.get("scale", 1), mobile=mobile)
                await cmd("Emulation.setTouchEmulationEnabled", enabled=mobile)
                await cmd("Emulation.setEmulatedMedia", features=[{"name": "prefers-color-scheme", "value": s.get("scheme", "light")}])
                await cmd("Page.navigate", url=s["url"])
                await asyncio.sleep(s.get("wait", 4))
                for js in s.get("js", []):
                    r = await cmd("Runtime.evaluate", expression=js, awaitPromise=True, returnByValue=True)
                    if r.get("exceptionDetails"):
                        print("JS err", s["name"], r["exceptionDetails"].get("text"), file=sys.stderr)
                    await asyncio.sleep(s.get("after", 1.5))
                params = {"format": "png"}
                if s.get("full"):
                    params["captureBeyondViewport"] = True
                    m = await cmd("Page.getLayoutMetrics")
                    cs = m["cssContentSize"]
                    params["clip"] = {"x": 0, "y": 0, "width": s["w"], "height": min(cs["height"], s.get("maxh", 4000)), "scale": 1}
                r = await cmd("Page.captureScreenshot", **params)
                path = os.path.join(out, s["name"] + ".png")
                open(path, "wb").write(base64.b64decode(r["data"]))
                print("ok", path)
    finally:
        p.terminate()

shots = json.load(open(sys.argv[1]))
asyncio.run(main(shots, sys.argv[2]))
