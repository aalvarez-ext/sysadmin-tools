"""Publica dashboards versionados: publicar_dashboards.py <archivo.json>... (la carpeta es el directorio: bic-monitoreo o bic-archivo).
Usa overwrite=False: si alguien cambió el dashboard en Grafana después de exportarlo, la publicación falla en vez de pisarlo."""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); from gapi import api
for p in sys.argv[1:]:
    d = json.load(open(p)); folder = os.path.basename(os.path.dirname(os.path.abspath(p)))
    actual = api("GET", "/api/dashboards/uid/" + d["uid"]).get("data", {})
    if isinstance(actual, dict) and actual.get("dashboard"): d["id"], d["version"] = actual["dashboard"]["id"], actual["dashboard"]["version"]
    r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": folder, "overwrite": False, "message": "publicar_dashboards.py"})
    print("%-40s %s %s" % (d["uid"], r["status"], r["data"].get("version", r["data"].get("message"))))
