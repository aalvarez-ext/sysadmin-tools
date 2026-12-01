"""Exporta los dashboards de las carpetas BIC a dashboards/<carpeta>/<uid>.json (sin id/version: listos para versionar)."""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); from gapi import api
BASE = os.path.dirname(os.path.abspath(__file__))
for f in ("bic-monitoreo", "bic-archivo"):
    os.makedirs(os.path.join(BASE, f), exist_ok=True)
    for h in api("GET", "/api/search?type=dash-db&folderUIDs=" + f)["data"]:
        d = api("GET", "/api/dashboards/uid/" + h["uid"])["data"]["dashboard"]
        for k in ("id", "version"): d.pop(k, None)
        json.dump(d, open(os.path.join(BASE, f, h["uid"] + ".json"), "w"), ensure_ascii=False, indent=1, sort_keys=True)
        print("exportado %s/%s" % (f, h["uid"]))
