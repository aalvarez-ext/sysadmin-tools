"""Dashboards de BIC Monitoreo: refresco automático 15s y rango por defecto de 6 h (25-11-2026). Respalda antes de publicar."""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); from gapi import api
BASE = os.path.dirname(os.path.abspath(__file__)); RESP = os.path.join(BASE, "respaldo-refresco-15s"); os.makedirs(RESP, exist_ok=True)
INTERVALOS = ["15s", "30s", "1m", "5m", "15m", "1h"]
for h in api("GET", "/api/search?type=dash-db&folderUIDs=bic-monitoreo")["data"]:
    r = api("GET", "/api/dashboards/uid/" + h["uid"])["data"]; d = r["dashboard"]
    json.dump(r, open(os.path.join(RESP, h["uid"] + ".json"), "w"), ensure_ascii=False, indent=1)
    antes = (d.get("refresh"), d.get("time", {}).get("from"))
    d["refresh"] = "15s"; d["time"] = {"from": "now-6h", "to": "now"}
    tp = d.setdefault("timepicker", {}); ri = tp.get("refresh_intervals") or INTERVALOS
    if "15s" not in ri: ri = ["15s"] + ri
    tp["refresh_intervals"] = ri
    res = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": r["meta"]["folderUid"], "overwrite": False,
                                             "message": "Refresco 15s y rango por defecto 6 h"})
    print("%-26s %s/%s -> 15s/now-6h  %s" % (h["uid"], antes[0], antes[1], res.get("data", {}).get("status") or res))
