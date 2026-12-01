"""Envuelve el lado derecho de los joins con podman_container_info en max by (...), para que la convivencia de
series con y sin etiquetas (cambio de labels) no rompa los paneles. Idempotente."""
import json, re, sys
sys.path.insert(0, "dashboards"); from gapi import api
PAT = re.compile(r'group_left\(([^)]*)\)\s*podman_container_info(\{[^{}]*\})?')
def fix(e):
    def rep(m):
        g = [x.strip() for x in m.group(1).split(",") if x.strip()]
        by = ", ".join(["instance", "id"] + [x for x in g if x not in ("instance", "id")])
        return "group_left(%s) max by (%s) (podman_container_info%s)" % (m.group(1), by, m.group(2) or "")
    return PAT.sub(rep, e)
def panels(ps):
    for p in ps:
        yield p; yield from panels(p.get("panels", []))
for h in api("GET", "/api/search?type=dash-db&folderUIDs=bic-monitoreo")["data"]:
    f = api("GET", "/api/dashboards/uid/" + h["uid"])["data"]; n = 0
    for p in panels(f["dashboard"].get("panels", [])):
        for t in p.get("targets", []) or []:
            e = t.get("expr")
            if e and "podman_container_info" in e and "group_left" in e:
                ne = fix(e)
                if ne != e: t["expr"] = ne; n += 1
    for a in f["dashboard"].get("annotations", {}).get("list", []):
        if "expr" in a and "group_left" in a["expr"]:
            ne = fix(a["expr"])
            if ne != a["expr"]: a["expr"] = ne; n += 1
    if n:
        r = api("POST", "/api/dashboards/db", {"dashboard": f["dashboard"], "folderUid": f["meta"]["folderUid"], "overwrite": False, "message": "Joins con podman_container_info robustos (max by)"})
        print("%-14s %d consultas corregidas -> %s v%s" % (h["uid"], n, r["status"], r["data"].get("version")))
