"""Agrega marcas de despliegue (anotaciones) y enlaces métrica → logs a los dashboards BIC. Idempotente."""
import json, sys, urllib.parse
sys.path.insert(0, "dashboards"); from gapi import api

PROM = {"type": "prometheus", "uid": "fg4oh13bohz40a"}
LOKI_UID = "dg4oh4nqnkt8ge"
EXCL = 'name!~"podman-exporter|grafana|loki|prometheus|blackbox.*"'

def explore(expr):
    """URL de Explore (Loki) con la consulta y el rango de tiempo del panel. Las variables ${...} quedan sin codificar."""
    panes = {"a": {"datasource": LOKI_UID, "queries": [{"refId": "A", "expr": expr, "datasource": {"type": "loki", "uid": LOKI_UID}}],
                   "range": {"from": "${__from}", "to": "${__to}"}}}
    s = urllib.parse.quote(json.dumps(panes, separators=(",", ":")), safe="")
    for tok in ("${__from}", "${__to}"):
        s = s.replace(urllib.parse.quote(tok, safe=""), tok)
    # restaurar variables de campo/datos (${__field...}, ${__data...}, ${variable})
    import re
    s = re.sub(r"%24%7B([A-Za-z0-9_.\[\]\"']+?)%7D", lambda m: "${" + urllib.parse.unquote(m.group(1)) + "}", s)
    return "/explore?schemaVersion=1&orgId=1&panes=" + s

ANOT = [
    {"name": "Despliegues (imagen nueva)", "datasource": PROM, "enable": True, "iconColor": "purple", "hide": False,
     "expr": 'count by (instance, name, image) (podman_container_info{%s}) unless count by (instance, name, image) (podman_container_info{%s} offset 5m)' % (EXCL, EXCL),
     "step": "1m", "titleFormat": "Nueva imagen: {{name}}", "textFormat": "{{image}} en {{instance}}", "tagKeys": "instance,name"},
    {"name": "Reinicios de contenedor", "datasource": PROM, "enable": True, "iconColor": "orange", "hide": False,
     "expr": '(changes(podman_container_started_seconds[2m]) > 0) * on(instance, id) group_left(name) max by (instance, id, name) (podman_container_info{%s})' % EXCL,
     "step": "1m", "titleFormat": "Reinicio: {{name}}", "textFormat": "en {{instance}}", "tagKeys": "instance,name"},
]

def link(title, url, blank=True): return {"title": title, "url": url, "targetBlank": blank}

def set_links(p, links, data=True):
    """data=True: data links (por serie/celda); False: enlaces del panel."""
    if data:
        d = p.setdefault("fieldConfig", {}).setdefault("defaults", {})
        d["links"] = [l for l in d.get("links", []) if l["title"] not in {x["title"] for x in links}] + links
    else:
        p["links"] = [l for l in p.get("links", []) if l["title"] not in {x["title"] for x in links}] + links

def panels(ps):
    for p in ps:
        yield p; yield from panels(p.get("panels", []))

LOG_SERV = '{job="apps_logs", servicio="${__field.labels.servicio}"}'
REGLAS = {
    "bic-servicios": {
        "anotaciones": True,
        "por_titulo": {
            "Disponibilidad por servicio (TCP)": [link("Logs de ${__field.labels.servicio}", explore(LOG_SERV))],
            "Respuesta HTTP por servicio": [link("Logs de ${__field.labels.servicio}", explore(LOG_SERV))],
            "Sondas con falla": [link("Logs de ${__data.fields.Servicio} en ${__data.fields.Servidor}",
                                      explore('{job="apps_logs", host="${__data.fields.Servidor}", servicio="${__data.fields.Servicio}"}'))],
            "Latencia de la sonda HTTP (top 10)": [link("Logs de ${__field.labels.servicio}", explore('{job="apps_logs", host="${__field.labels.instance}", servicio="${__field.labels.servicio}"}'))],
            "Beyla: p95 por servicio (piloto testpodmandos)": [link("Logs de ${__field.labels.service_name}", explore('{job="apps_logs", host="${__field.labels.instance}", servicio="${__field.labels.service_name}"}'))],
            "Errores en logs por servicio (24 h)": [link("Errores de ${__data.fields.servicio}", explore('{job="apps_logs", servicio="${__data.fields.servicio}", level="ERROR"}'))],
            "Apache: p95 por virtual host": [link("Access log de ${__field.labels.instance}", explore('{component="apache", host="${__field.labels.instance}"}'))],
        },
    },
    "bic-podman": {"anotaciones": True, "por_titulo": {}},
    "bic-estado": {
        "anotaciones": False,
        "por_titulo": {
            "Qué está fallando": [
                link("Logs de ${__data.fields.Servidor}", explore('{host="${__data.fields.Servidor}"} |~ "(?i)(error|exception|fatal|fail)"')),
                link("Detalle del servidor ${__data.fields.Servidor}", "/d/bic-nodo?var-instance=${__data.fields.Servidor}&${__url_time_range}"),
            ],
        },
    },
    "bic-nodo": {
        "anotaciones": False,
        "panel_links_si_titulo_contiene": ["CPU", "Memoria", "RAM", "Disco", "Carga"],
        "panel_link": link("Journal de $instance (errores)", explore('{host="$instance", component="systemd-journal"} |~ "(?i)(error|fail|denied|critical)"')),
    },
    "bic-apache": {
        "anotaciones": False,
        "panel_links_si_titulo_contiene": ["5xx", "códigos", "Códigos", "error"],
        "panel_link": link("Access log con 5xx", explore('{component="apache", host=~"${instance:regex}"} |~ "\\" 5[0-9][0-9] "')),
    },
}

for uid, cfg in REGLAS.items():
    f = api("GET", "/api/dashboards/uid/" + uid)["data"]; d = f["dashboard"]; cambios = []
    if cfg.get("anotaciones"):
        lst = d.setdefault("annotations", {}).setdefault("list", [])
        for a in ANOT:
            if not any(x.get("name") == a["name"] for x in lst): lst.append(a); cambios.append("anotación " + a["name"])
    for p in panels(d.get("panels", [])):
        t = p.get("title", "")
        if t in cfg.get("por_titulo", {}):
            set_links(p, cfg["por_titulo"][t]); cambios.append("enlace en '%s'" % t)
        if any(k in t for k in cfg.get("panel_links_si_titulo_contiene", [])) and p.get("type") != "row":
            set_links(p, [cfg["panel_link"]], data=False); cambios.append("enlace de panel en '%s'" % t)
    r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": f["meta"]["folderUid"], "overwrite": False,
                                            "message": "Marcas de despliegue y enlaces métrica→log"})
    print("%-14s %s v%s  %d cambios" % (uid, r["status"], r["data"].get("version"), len(cambios)))
    for c in cambios: print("      ", c)
