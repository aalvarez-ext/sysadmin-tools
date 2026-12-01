"""Agrega a "BIC · Clúster Apache" (bic-apache) la fila "Desarrollo vs Testing (por virtual host)". Idempotente.
Desarrollo y testing corren en el MISMO httpd de testapacheuno, así que solo se pueden separar las métricas del log de
tiempos (etiqueta vhost, corregida en Alloy el 25-11-2026 con fase3/apache_vhost_alloy.py). Workers, scoreboard, uptime
y CPU son del proceso compartido.
  desarrollo = vhost desarrollo*                      testing = vhost testing* y pruebaconsulta*
  excluidos  = chequeo-a10 (health monitor del A10) y monitoreo-interno (scrape de Alloy)
  otro       = cualquier otro vhost (p. ej. el "testapacheuno" histórico, anterior a la corrección)
Uso: python3 dashboards/agregar_fila_ambientes.py   (desde la raíz del proyecto)"""
import json, os, sys
sys.path.insert(0, os.path.dirname(os.path.abspath(__file__))); from gapi import api

UID = "bic-apache"
P = {"type": "prometheus", "uid": "${ds_prometheus}"}
FILA = "Desarrollo vs Testing (por virtual host)"
M = "loki_process_custom_apache_request_duration_microseconds"
SEL = 'instance=~"$instance", vhost!~"chequeo-a10|monitoreo-interno"'
COLOR = {"desarrollo": "blue", "testing": "orange", "otro": "text"}
NOTA = ("Desarrollo y testing comparten el mismo httpd en testapacheuno: aquí se separan por virtual host "
        "(desarrollo* = desarrollo; testing* y pruebaconsulta* = testing). Se excluyen los chequeos del A10 y el scrape "
        "interno de Alloy. Workers, scoreboard, uptime y CPU del resto del dashboard son del proceso compartido.")


def amb(x):
    return ('label_replace(label_replace(label_replace(%s, "ambiente", "otro", "vhost", ".*"), '
            '"ambiente", "desarrollo", "vhost", "desarrollo.*"), "ambiente", "testing", "vhost", "(testing|pruebaconsulta).*")' % x)


CERO = '(label_replace(vector(0), "ambiente", "desarrollo", "", "") or label_replace(vector(0), "ambiente", "testing", "", ""))'
RPM = '60 * sum by (ambiente) (%s) or %s' % (amb('rate(%s_count{%s}[$__rate_interval])' % (M, SEL)), CERO)
N1H = 'sum by (ambiente) (%s) or %s' % (amb('increase(%s_count{%s}[1h])' % (M, SEL)), CERO)
P95 = 'histogram_quantile(0.95, sum by (le, ambiente) (%s)) / 1e6' % amb('rate(%s_bucket{%s}[$__rate_interval])' % (M, SEL))
E5 = ('100 * (sum by (ambiente) (%s) or 0 * sum by (ambiente) (%s)) / sum by (ambiente) (%s)'
      % (amb('rate(%s_count{%s, codigo="5xx"}[$__rate_interval])' % (M, SEL)),
         amb('rate(%s_count{%s}[$__rate_interval])' % (M, SEL)), amb('rate(%s_count{%s}[$__rate_interval])' % (M, SEL))))
OK = ('100 * sum by (ambiente) (%s) / sum by (ambiente) (%s)'
      % (amb('increase(%s_count{%s, codigo=~"[23]xx"}[$__range])' % (M, SEL)), amb('increase(%s_count{%s}[$__range])' % (M, SEL))))


def tg(expr, legend="{{ambiente}}", ref="A", instant=False, fmt="time_series"):
    return {"datasource": P, "expr": expr, "legendFormat": legend, "refId": ref, "instant": instant, "range": not instant, "format": fmt}


def colores():
    return [{"matcher": {"id": "byName", "options": a}, "properties": [{"id": "color", "value": {"mode": "fixed", "fixedColor": c}}]}
            for a, c in COLOR.items()]


def stat(titulo, expr, unidad, x, desc, decimales=None, umbral=None):
    d = {"unit": unidad, "color": {"mode": "fixed", "fixedColor": "text"}, "noValue": "Sin peticiones"}
    if decimales is not None: d["decimals"] = decimales
    if umbral: d["thresholds"] = {"mode": "absolute", "steps": umbral}; d["color"] = {"mode": "thresholds"}
    return {"type": "stat", "title": titulo, "datasource": P, "description": desc, "gridPos": {"h": 4, "w": 6, "x": x, "y": 1},
            "targets": [tg(expr, instant=True)],
            "fieldConfig": {"defaults": d, "overrides": [] if umbral else colores()},
            "options": {"reduceOptions": {"calcs": ["lastNotNull"], "fields": "", "values": False}, "orientation": "horizontal",
                        "textMode": "value_and_name", "colorMode": "value", "graphMode": "none", "justifyMode": "auto"}}


def serie(titulo, expr, unidad, x, desc):
    # interval 5m: con poco tráfico real (25-11-2026: ~1 petición cada 5 min por ambiente) un paso fino se ve vacío
    return {"type": "timeseries", "title": titulo, "datasource": P, "description": desc, "interval": "5m",
            "gridPos": {"h": 8, "w": 8, "x": x, "y": 5},
            "targets": [tg(expr)],
            "fieldConfig": {"defaults": {"unit": unidad, "noValue": "Sin peticiones", "custom": {"lineWidth": 2, "fillOpacity": 10, "showPoints": "auto", "spanNulls": False}},
                            "overrides": colores()},
            "options": {"legend": {"displayMode": "list", "placement": "bottom"}, "tooltip": {"mode": "multi", "sort": "desc"}}}


def paneles():
    ps = [{"type": "row", "title": FILA, "collapsed": False, "gridPos": {"h": 1, "w": 24, "x": 0, "y": 0}, "panels": []},
          stat("Peticiones por ambiente (última hora)", N1H, "short", 0, NOTA, 0),
          stat("p95 de respuesta por ambiente (1 h)", P95.replace("$__rate_interval", "1h"), "s", 6,
               "Percentil 95 del tiempo de respuesta (%D) de la última hora. Vacío si no hubo peticiones.", 2),
          stat("% errores 5xx por ambiente (1 h)", E5.replace("$__rate_interval", "1h"), "percent", 12,
               "Porcentaje de respuestas 5xx sobre el total de la última hora.", 2,
               [{"color": "green", "value": None}, {"color": "orange", "value": 1}, {"color": "red", "value": 5}]),
          stat("Tasa de éxito por ambiente (rango)", OK, "percent", 18,
               "Porcentaje de respuestas 2xx/3xx en el rango de tiempo elegido.", 2,
               [{"color": "red", "value": None}, {"color": "orange", "value": 95}, {"color": "green", "value": 99}]),
          serie("Peticiones / min por ambiente", RPM, "reqpm", 0, NOTA),
          serie("p95 de respuesta por ambiente", P95, "s", 8, "Percentil 95 del tiempo de respuesta (%D), por ambiente."),
          serie("% errores 5xx por ambiente", E5, "percent", 16, "Respuestas 5xx sobre el total, por ambiente."),
          {"type": "table", "title": "Detalle por virtual host (rango)", "datasource": P, "description": NOTA,
           "gridPos": {"h": 8, "w": 16, "x": 0, "y": 13},
           "targets": [tg('sum by (ambiente, vhost) (%s)' % amb('increase(%s_count{%s}[$__range])' % (M, SEL)), "", "A", True, "table"),
                       tg('histogram_quantile(0.95, sum by (le, ambiente, vhost) (%s)) / 1e6' % amb('increase(%s_bucket{%s}[$__range])' % (M, SEL)), "", "B", True, "table"),
                       tg('sum by (ambiente, vhost) (%s)' % amb('increase(%s_count{%s, codigo="5xx"}[$__range])' % (M, SEL)), "", "C", True, "table")],
           "transformations": [{"id": "merge", "options": {}},
                               {"id": "organize", "options": {"excludeByName": {"Time": True},
                                                              "indexByName": {"ambiente": 0, "vhost": 1, "Value #A": 2, "Value #B": 3, "Value #C": 4},
                                                              "renameByName": {"ambiente": "Ambiente", "vhost": "Virtual host", "Value #A": "Peticiones",
                                                                               "Value #B": "p95 (s)", "Value #C": "Respuestas 5xx"}}},
                               {"id": "sortBy", "options": {"sort": [{"field": "Peticiones", "desc": True}]}}],
           "fieldConfig": {"defaults": {"custom": {"align": "auto", "filterable": True}},
                           "overrides": [{"matcher": {"id": "byName", "options": "Peticiones"}, "properties": [{"id": "decimals", "value": 0}]},
                                         {"matcher": {"id": "byName", "options": "Respuestas 5xx"}, "properties": [{"id": "decimals", "value": 0}]},
                                         {"matcher": {"id": "byName", "options": "p95 (s)"}, "properties": [{"id": "decimals", "value": 3}]}]},
           "options": {"showHeader": True, "cellHeight": "sm"}},
          {"type": "bargauge", "title": "Backends con más 5xx por ambiente (rango)", "datasource": P,
           "description": "Backends del proxy (BALANCER_WORKER_NAME) que más respuestas 5xx devolvieron en el rango.",
           "gridPos": {"h": 8, "w": 8, "x": 16, "y": 13},
           "targets": [tg('topk(10, sum by (ambiente, backend) (%s) > 0)' % amb('increase(%s_count{%s, codigo="5xx", backend!="-"}[$__range])' % (M, SEL)),
                          "{{ambiente}} · {{backend}}", "A", True)],
           "fieldConfig": {"defaults": {"unit": "short", "decimals": 0, "color": {"mode": "fixed", "fixedColor": "red"}}},
           "options": {"orientation": "horizontal", "displayMode": "basic", "showUnfilled": True,
                       "reduceOptions": {"calcs": ["lastNotNull"], "fields": "", "values": False}}}]
    return ps


def main():
    f = api("GET", "/api/dashboards/uid/" + UID)["data"]; d = f["dashboard"]
    nuevos = paneles()
    # títulos de la primera versión (25-11-2026), para reemplazarla en su lugar
    titulos = {p["title"] for p in nuevos} | {"Peticiones / s por ambiente", "p95 de respuesta por ambiente (5m)", "% errores 5xx por ambiente (5m)"}
    viejos = [p for p in d["panels"] if p.get("title") in titulos]
    alto = max(p["gridPos"]["y"] + p["gridPos"]["h"] for p in nuevos)
    if viejos:  # ya estaba: reemplazo en el mismo lugar
        y0 = min(p["gridPos"]["y"] for p in viejos)
        d["panels"] = [p for p in d["panels"] if p.get("title") not in titulos]
    else:      # nuevo: justo después de "Estado del clúster" (antes de la segunda fila)
        filas = sorted(p["gridPos"]["y"] for p in d["panels"] if p["type"] == "row")
        y0 = filas[1] if len(filas) > 1 else max(p["gridPos"]["y"] + p["gridPos"]["h"] for p in d["panels"])
        for p in d["panels"]:
            if p["gridPos"]["y"] >= y0: p["gridPos"]["y"] += alto
    maxid = max([p.get("id", 0) for p in d["panels"]] + [0])
    for k, p in enumerate(nuevos):
        p["gridPos"]["y"] += y0; p["id"] = maxid + 1 + k
    d["panels"] = sorted(d["panels"] + nuevos, key=lambda p: (p["gridPos"]["y"], p["gridPos"]["x"]))
    r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": f["meta"]["folderUid"], "overwrite": False,
                                           "message": "Fila Desarrollo vs Testing por virtual host"})
    print("%s %s v%s" % (UID, r["status"], r["data"].get("version", r["data"].get("message"))))
    if r["status"] == 200:  # dejo la copia versionada al día (mismo formato que exportar_dashboards.py)
        e = api("GET", "/api/dashboards/uid/" + UID)["data"]["dashboard"]
        for k in ("id", "version"): e.pop(k, None)
        ruta = os.path.join(os.path.dirname(os.path.abspath(__file__)), "bic-monitoreo", UID + ".json")
        json.dump(e, open(ruta, "w"), ensure_ascii=False, indent=1, sort_keys=True); print("exportado", ruta)


if __name__ == "__main__":
    main()
