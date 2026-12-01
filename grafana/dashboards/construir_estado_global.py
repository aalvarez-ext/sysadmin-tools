"""Genera dashboards/bic-estado.json: estado global con una fila repetida por entorno."""
import json
P = {"type": "prometheus", "uid": "fg4oh13bohz40a"}
E = 'entorno="$entorno"'
FS = 'mountpoint=~"/|/home|/var|/var/log|/u01", fstype!~"tmpfs|overlay"'
def ind(expr, nombre, obj):
    return 'label_replace(label_replace(%s, "indicador", "%s", "", ""), "objeto", "$1", "%s", "(.*)")' % (expr, nombre, obj)
FALLAS = " or ".join([
    ind('up{job="integrations/unix", %s} == 0' % E, "Servidor sin datos", "instance"),
    ind('probe_success{job="sondas_servicios", sonda="tcp", %s} == 0' % E, "Servicio sin conexión", "servicio"),
    ind('(probe_success{job="sondas_servicios", sonda="http", %s} == 0) and on(instance, servicio, puerto) (probe_success{job="sondas_servicios", sonda="tcp"} == 1)' % E, "Servicio sin respuesta HTTP", "servicio"),
    ind('probe_success{job="monitoreo_urls", %s} == 0' % E, "Portal caído", "nombre_web"),
    ind('apache_up{%s} == 0' % E, "Apache caído", "instance"),
    ind('sap_ase_up{%s} == 0' % E, "Sybase sin respuesta", "ase_instance"),
    ind('batch_daemon_up{%s} == 0' % E, "Demonio batch detenido", "demonio"),
    ind('batch_lock_age_seconds{%s} > 1800' % E, "Bloqueo batch antiguo", "bloqueo"),
    ind('(podman_container_state{%s} != 2) * on(instance, id) group_left(name) max by (instance, id, name) (podman_container_info{name!~"podman-exporter|grafana|loki|prometheus|blackbox.*"})' % E, "Contenedor detenido", "name"),
    ind('(100 - node_filesystem_avail_bytes{%s, %s} / node_filesystem_size_bytes{%s, %s} * 100) > 90' % (E, FS, E, FS), "Disco sobre 90 %", "mountpoint"),
])
pid = [0]
def nid(): pid[0] += 1; return pid[0]
def tg(expr, legend="", fmt="time_series", instant=True, ref="A"):
    return {"datasource": P, "expr": expr, "legendFormat": legend, "format": fmt, "instant": instant, "range": not instant, "refId": ref}
def pn(typ, title, targets, x, y, w, h, **kw):
    p = {"type": typ, "title": title, "datasource": P, "id": nid(), "gridPos": {"h": h, "w": w, "x": x, "y": y}, "targets": targets,
         "fieldConfig": {"defaults": kw.pop("defaults", {}), "overrides": kw.pop("overrides", [])}, "options": kw.pop("options", {})}
    p.update(kw); return p
thr = lambda *s: {"thresholds": {"mode": "absolute", "steps": [{"color": c, "value": v} for c, v in s]}}
NOMBRE = {"type": "value", "options": {"produccion": {"text": "Producción"}, "testing": {"text": "Testing"}, "desarrollo": {"text": "Desarrollo"}}}

panels = []
# Resumen general (no repetido)
panels.append({"type": "row", "title": "Resumen", "collapsed": False, "gridPos": {"h": 1, "w": 24, "x": 0, "y": 0}, "id": nid(), "panels": []})
CERO = ' or '.join('label_replace(vector(0), "entorno", "%s", "", "")' % e for e in ("produccion", "testing", "desarrollo"))
panels.append(pn("stat", "Indicadores con falla por entorno",
    [tg('count by (entorno) (%s) or (%s)' % (FALLAS.replace(E, 'entorno=~".+"'), CERO), "{{entorno}}")], 0, 1, 12, 5,
    transformations=[{"id": "renameByRegex", "options": {"regex": "produccion", "renamePattern": "Producción"}},
                     {"id": "renameByRegex", "options": {"regex": "testing", "renamePattern": "Testing"}},
                     {"id": "renameByRegex", "options": {"regex": "desarrollo", "renamePattern": "Desarrollo"}}],
    defaults={**thr(("green", None), ("orange", 1), ("red", 5)), "mappings": [NOMBRE], "noValue": "0"},
    options={"colorMode": "background", "graphMode": "none", "textMode": "value_and_name", "reduceOptions": {"calcs": ["lastNotNull"]}},
    description="Cantidad de cosas fallando ahora (servidores, servicios, portales, demonios, discos…) en cada entorno. Detalle en la sección de cada entorno."))
panels.append(pn("stat", "Servidores reportando", [tg('count(up{job="integrations/unix"} == 1)', "reportando", ref="A"), tg('count(up{job="integrations/unix"})', "total", ref="B")], 12, 1, 6, 5,
    options={"colorMode": "none", "graphMode": "none", "textMode": "value_and_name"}))
panels.append(pn("stat", "Alertas disparadas", [tg('count(probe_success == 0) * 0 + 0', "", ref="A")], 18, 1, 6, 5, options={"colorMode": "none"}))
panels[-1] = {"type": "alertlist", "title": "Alertas disparadas (todas)", "id": nid(), "gridPos": {"h": 5, "w": 6, "x": 18, "y": 1},
              "options": {"viewMode": "stat", "groupMode": "default", "stateFilter": {"firing": True, "pending": False, "noData": False, "normal": False, "error": True},
                          "alertInstanceLabelFilter": "", "maxItems": 50, "sortOrder": 1, "dashboardAlerts": False, "showInstances": False}}

# Fila repetida por entorno
y = 6
panels.append({"type": "row", "title": "${entorno:text}", "collapsed": False, "repeat": "entorno", "gridPos": {"h": 1, "w": 24, "x": 0, "y": y}, "id": nid(), "panels": []})
panels.append(pn("stat", "Por tipo", [tg('count by (tipo) (%s)' % FALLAS, "{{tipo}}")], 0, y + 1, 4, 9,
    defaults={**thr(("green", None), ("orange", 1), ("red", 5)), "noValue": "Sin fallas", "color": {"mode": "thresholds"}},
    options={"orientation": "horizontal", "colorMode": "background", "graphMode": "none", "textMode": "value_and_name", "text": {"titleSize": 14, "valueSize": 22}, "reduceOptions": {"calcs": ["lastNotNull"]}}))
panels.append(pn("table", "Qué está fallando", [tg(FALLAS, fmt="table")], 4, y + 1, 14, 9,
    transformations=[{"id": "organize", "options": {"excludeByName": {"Time": True, "Value": True, "__name__": True, "job": True, "entorno": True, "id": True, "puerto": True, "sonda": True, "device": True, "fstype": True, "usuario": True, "proceso": True, "ruta": True, "servicio": True, "name": True, "demonio": True, "bloqueo": True, "ase_instance": True, "nombre_web": True, "mountpoint": True, "red": True, "aplicacion": True, "image": True, "image_id": True, "pod_id": True, "pod_name": True, "ports": True, "groupname": True},
                                                     "indexByName": {"tipo": 0, "instance": 1, "indicador": 2, "objeto": 3},
                                                     "renameByName": {"tipo": "Tipo", "instance": "Servidor", "indicador": "Indicador", "objeto": "Qué"}}}],
    options={"showHeader": True, "cellHeight": "sm", "sortBy": [{"displayName": "Tipo"}]},
    defaults={"noValue": "Sin fallas", "custom": {"filterable": True}}))
panels.append({"type": "alertlist", "title": "Alertas del entorno", "id": nid(), "gridPos": {"h": 9, "w": 6, "x": 18, "y": y + 1},
               "options": {"viewMode": "list", "groupMode": "default", "stateFilter": {"firing": True, "pending": True, "noData": False, "normal": False, "error": True},
                           "alertInstanceLabelFilter": "{entorno=\"$entorno\"}", "maxItems": 30, "sortOrder": 3, "dashboardAlerts": False, "showInstances": False}})
links_md = """**Ir a (${entorno:text}):** [Servidores Linux](/d/bic-nodo?var-entorno=$entorno) · [Contenedores Podman](/d/bic-podman?var-entorno=$entorno) · [Apache](/d/bic-apache?var-entorno=$entorno) · [SAP ASE](/d/bic-sapase?var-entorno=$entorno) · [Procesos Batch](/d/bic-batch?var-entorno=$entorno) · [Portales Web](/d/boletin-urls-blackbox-v1) · [Logs (Drilldown)](/a/grafana-lokiexplore-app/explore?var-filters=entorno%7C%3D%7C$entorno)"""
panels.append({"type": "text", "title": "", "id": nid(), "gridPos": {"h": 2, "w": 24, "x": 0, "y": y + 10}, "options": {"mode": "markdown", "content": links_md}})

dash = {"uid": "bic-estado", "title": "BIC · Estado Global", "tags": ["bic", "estado", "inicio"],
        "description": "Punto de entrada: qué está fallando en cada entorno (Producción, Testing, Desarrollo), por tipo de servidor, con sus alertas y enlaces a los dashboards de detalle.",
        "timezone": "browser", "refresh": "15s", "time": {"from": "now-6h", "to": "now"}, "timepicker": {"refresh_intervals": ["15s", "30s", "1m", "5m", "15m", "1h"]}, "schemaVersion": 39, "editable": True,
        "links": [{"title": "Dashboards BIC", "type": "dashboards", "tags": ["bic"], "asDropdown": True}, {"title": "NOC", "type": "link", "url": "/d/bic-noc"}],
        "templating": {"list": [{"name": "entorno", "label": "Entorno", "type": "custom", "query": "Producción : produccion,Testing : testing,Desarrollo : desarrollo",
                                 "multi": True, "includeAll": True, "current": {"text": ["All"], "value": ["$__all"]},
                                 "options": [{"text": "All", "value": "$__all", "selected": True}] + [{"text": t, "value": v, "selected": False} for t, v in (("Producción", "produccion"), ("Testing", "testing"), ("Desarrollo", "desarrollo"))]}]},
        "panels": panels}
json.dump(dash, open("dashboards/bic-estado.json", "w"), ensure_ascii=False, indent=1)
open("dashboards/fallas.promql", "w").write(FALLAS)
print(len(panels), "paneles")
