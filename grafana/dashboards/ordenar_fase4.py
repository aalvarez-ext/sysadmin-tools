"""Fase 4: variable entorno encadenada, carpetas, renombre de portales y archivo de dashboards antiguos."""
import copy, json, sys
sys.path.insert(0, "dashboards"); from gapi import api
ENC = {  # uid: (variable de servidor, métrica para entorno, otras variables a filtrar)
    "bic-nodo":   ("instance",  "node_uname_info", []),
    "bic-podman": ("server",    "podman_container_info", []),
    "bic-apache": ("instance",  "apache_up", []),
    "bic-sapase": ("host",      "sap_ase_up", ["ase_instance"]),
    "bic-batch":  ("instancia", "batch_collector_last_run_timestamp_seconds", []),
}
def qtext(v):
    q = v.get("query"); return q.get("query", "") if isinstance(q, dict) else (q or "")
def set_q(v, new):
    if isinstance(v.get("query"), dict): v["query"]["query"] = new
    else: v["query"] = new
    v["definition"] = new
def add_filter(q, metric):
    # label_values(metric, lbl) / label_values(metric{...}, lbl)  ->  agrega entorno=~"$entorno"
    if metric + "{" in q: return q.replace(metric + "{", metric + '{entorno=~"$entorno", ', 1)
    return q.replace(metric + ",", metric + '{entorno=~"$entorno"},', 1)
def publicar(d, folder, msg):
    r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": folder, "overwrite": False, "message": msg})
    return r["status"], r["data"].get("version", r["data"].get("message"))
for uid in ["bic-noc", "bic-apache", "bic-podman", "bic-batch", "bic-stack", "bic-sapase", "bic-servicios", "bic-nodo", "boletin-urls-blackbox-v1",
            "apache-cluster-alloy-02", "podman-observability-complete-v2", "sap-ase-16-multi-02"]:
    d = api("GET", "/api/dashboards/uid/" + uid)["data"]["dashboard"]; cambios = []
    if uid in ENC and not any(v["name"] == "entorno" for v in d["templating"]["list"]):
        var_srv, metric, otras = ENC[uid]; lst = d["templating"]["list"]
        i = [k for k, v in enumerate(lst) if v["name"] == var_srv][0]; srv = lst[i]
        ent = {"name": "entorno", "label": "Entorno", "type": "query", "datasource": copy.deepcopy(srv.get("datasource")),
               "query": {"query": "label_values(%s, entorno)" % metric, "refId": "entorno"}, "definition": "label_values(%s, entorno)" % metric,
               "refresh": 2, "includeAll": True, "multi": True, "current": {"text": ["All"], "value": ["$__all"]}, "sort": 1, "hide": 0}
        set_q(srv, add_filter(qtext(srv), metric)); srv["current"] = {"text": ["All"], "value": ["$__all"]} if srv.get("includeAll") else srv.get("current", {})
        for o in otras:
            v = [x for x in lst if x["name"] == o][0]; set_q(v, add_filter(qtext(v), metric))
        lst.insert(i, ent); cambios.append("variable entorno → %s" % var_srv)
    folder = "bic-monitoreo"
    if uid == "boletin-urls-blackbox-v1" and not d["title"].startswith("BIC ·"):
        d["title"] = "BIC · Portales Web"; d.setdefault("tags", []); d["tags"] = sorted(set(d["tags"] + ["bic"])); cambios.append("renombrado a BIC · Portales Web")
    if uid in ("apache-cluster-alloy-02", "podman-observability-complete-v2", "sap-ase-16-multi-02"):
        folder = "bic-archivo"
        if not d["title"].startswith("[ARCHIVADO]"):
            d["title"] = "[ARCHIVADO] " + d["title"]; d["tags"] = sorted(set([t for t in d.get("tags", []) if t != "bic"] + ["archivado"])); cambios.append("archivado")
    st, ver = publicar(d, folder, "Fase 4: " + (", ".join(cambios) or "carpeta " + folder))
    print("%-34s -> %-14s %s v%s  %s" % (uid, folder, st, ver, "; ".join(cambios)))
