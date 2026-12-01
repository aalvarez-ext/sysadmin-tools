"""BIC · Procesos Batch con varios servidores (desabatbic + testbatbic): el servidor entra en las
agrupaciones, leyendas y tablas, y el enlace a Servidor Linux sigue la variable. Idempotente."""
import re, sys
sys.path.insert(0, "dashboards"); from gapi import api
f = api("GET", "/api/dashboards/uid/bic-batch")["data"]; d = f["dashboard"]; n = 0
for p in d["panels"]:
    for t in p.get("targets", []):
        e = t.get("expr", "")
        e2 = re.sub(r"\b(max|sum) by \((?!instance)", r"\1 by (instance, ", e)
        if e2 != e: t["expr"] = e2; n += 1
        lf = t.get("legendFormat", "")
        if lf and "{{instance}}" not in lf: t["legendFormat"] = "{{instance}} · " + lf; n += 1
    for x in p.get("transformations", []):
        if x["id"] == "organize":
            o = x.setdefault("options", {})
            if o.get("excludeByName", {}).get("instance"): o["excludeByName"]["instance"] = False; n += 1
            o.setdefault("renameByName", {})["instance"] = "Servidor"
            o.setdefault("indexByName", {})["instance"] = 0
for l in d.get("links", []):
    if l.get("title") == "Servidor Linux" and "desabatbic" in l.get("url", ""):
        l["url"] = "/d/bic-nodo?var-entorno=${entorno}&var-instance=${instancia}&${__url_time_range}"; n += 1
r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": f["meta"]["folderUid"], "overwrite": False, "message": "Batch multi-servidor (testbatbic)"})
print("bic-batch", r["status"], "v%s" % r["data"].get("version"), n, "cambios")
