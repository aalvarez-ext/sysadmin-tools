"""Agrega una fila "SLO (indicador)" arriba de Portales Web y de Servicios y Aplicaciones. Idempotente.
El SLO es solo indicador (24-11-2026): no hay alertas asociadas."""
import json, sys
sys.path.insert(0, "dashboards"); from gapi import api
P = {"type": "prometheus", "uid": "fg4oh13bohz40a"}
FILA = "SLO (indicador)"

def tg(expr, legend="", ref="A", fmt="time_series", instant=True):
    return {"datasource": P, "expr": expr, "legendFormat": legend, "refId": ref, "format": fmt, "instant": instant, "range": not instant}
def thr(*s): return {"mode": "absolute", "steps": [{"color": c, "value": v} for c, v in s]}

def fila_slo(objetivo, base_sel, por, ventana, titulo_obj, filtro_var=""):
    """base_sel: selector de probe_success; por: labels; ventana: 30d/7d."""
    budget = 1 - objetivo
    # solo lo que se vigila hoy (excluye objetivos retirados, p. ej. 7 portales quitados el 18-11)
    disp = '(avg by (%s) (avg_over_time(max by (%s) (%s)[%s:5m])) and on(%s) max by (%s) (%s))' % (por, por, base_sel, ventana, por, por, base_sel)
    restante = '100 * (1 - (1 - %s) / %g)' % (disp, budget)
    quema = 'max by (%s) (1 - avg_over_time(max by (%s) (%s)[1h:1m])) / %g' % (por, por, base_sel, budget)
    NOMBRES = {"nombre_web": "Portal", "entorno": "Entorno", "instance": "Servidor", "servicio": "Servicio"}
    cols = {l.strip(): NOMBRES.get(l.strip(), l.strip()) for l in por.split(",")}
    tabla = {"type": "table", "title": "Disponibilidad %s vs objetivo %s" % (ventana, titulo_obj), "datasource": P,
             "gridPos": {"h": 9, "w": 14, "x": 0, "y": 1},
             "targets": [tg('100 * %s' % disp, ref="A", fmt="table"), tg(restante, ref="B", fmt="table")],
             "transformations": [{"id": "merge", "options": {}},
                                 {"id": "organize", "options": {"excludeByName": {"Time": True},
                                                                "renameByName": dict(cols, **{"Value #A": "Disponibilidad %", "Value #B": "Presupuesto restante %"})}},
                                 {"id": "sortBy", "options": {"sort": [{"field": "Disponibilidad %", "desc": False}]}}],
             "fieldConfig": {"defaults": {"custom": {"align": "auto", "filterable": True}},
                             "overrides": [
                                 {"matcher": {"id": "byName", "options": "Disponibilidad %"}, "properties": [
                                     {"id": "decimals", "value": 3}, {"id": "custom.cellOptions", "value": {"type": "color-text"}},
                                     {"id": "thresholds", "value": thr(("red", None), ("orange", objetivo * 100 - 0.5), ("green", objetivo * 100))}]},
                                 {"matcher": {"id": "byName", "options": "Presupuesto restante %"}, "properties": [
                                     {"id": "decimals", "value": 1}, {"id": "min", "value": -100}, {"id": "max", "value": 100},
                                     {"id": "custom.cellOptions", "value": {"type": "gauge", "mode": "basic"}},
                                     {"id": "thresholds", "value": thr(("red", None), ("orange", 0), ("yellow", 25), ("green", 50))}]}]},
             "options": {"showHeader": True, "cellHeight": "sm"},
             "description": "Disponibilidad medida por las sondas en la ventana de %s contra el objetivo %s. Presupuesto restante: cuánto del error permitido (%g %%) queda; negativo = objetivo incumplido. Solo indicador, sin alertas." % (ventana, titulo_obj, budget * 100)}
    stat = {"type": "stat", "title": "Global %s" % ventana, "datasource": P, "gridPos": {"h": 9, "w": 4, "x": 14, "y": 1},
            "targets": [tg('100 * avg(%s)' % disp)],
            "fieldConfig": {"defaults": {"unit": "percent", "decimals": 3, "thresholds": thr(("red", None), ("orange", objetivo * 100 - 0.5), ("green", objetivo * 100))}, "overrides": []},
            "options": {"colorMode": "background", "graphMode": "none", "reduceOptions": {"calcs": ["lastNotNull"]}},
            "description": "Promedio de la disponibilidad de los elementos que se vigilan hoy."}
    q = {"type": "timeseries", "title": "Velocidad de quema del presupuesto (1 h)", "datasource": P, "gridPos": {"h": 9, "w": 6, "x": 18, "y": 1},
         "targets": [tg('topk(5, %s) > 0' % quema, "{{%s}}" % por.split(",")[-1].strip(), instant=False)],
         "fieldConfig": {"defaults": {"unit": "none", "decimals": 1, "custom": {"thresholdsStyle": {"mode": "line+area"}, "fillOpacity": 10},
                                      "thresholds": thr(("green", None), ("yellow", 1), ("orange", 6), ("red", 14.4))}, "overrides": []},
         "options": {"legend": {"displayMode": "list", "placement": "bottom", "showLegend": True}},
         "description": "Cuántas veces más rápido que lo permitido se gasta el presupuesto: 1 = justo para el mes; 6 = se agota en ~5 días; 14,4 = en ~2 días. Muestra los 5 peores."}
    return [{"type": "row", "title": FILA, "collapsed": False, "gridPos": {"h": 1, "w": 24, "x": 0, "y": 0}, "panels": []}, tabla, stat, q]

DEF = {
    "boletin-urls-blackbox-v1": dict(objetivo=0.995, base_sel='probe_success{job="monitoreo_urls", nombre_web=~"$aplicacion"}', por="nombre_web", ventana="30d", titulo_obj="99,5 %"),
    "bic-servicios": dict(objetivo=0.99, base_sel='probe_success{job="sondas_servicios", sonda="http", entorno=~"$entorno", instance=~"$instancia", servicio=~"$servicio"}', por="entorno, instance, servicio", ventana="7d", titulo_obj="99 %"),
}
for uid, cfg in DEF.items():
    f = api("GET", "/api/dashboards/uid/" + uid)["data"]; d = f["dashboard"]
    titulos = {FILA, "Velocidad de quema del presupuesto (1 h)", "Disponibilidad global 30d", "Disponibilidad global 7d"} | {x["title"] for x in fila_slo(**cfg)}
    d["panels"] = [p for p in d["panels"] if p.get("title") not in titulos]
    # la fila SLO va al final (25-11-2026: el orden por importancia lo fija ordenar_por_importancia.py)
    nuevos = fila_slo(**cfg); base = max([p["gridPos"]["y"] + p["gridPos"]["h"] for p in d["panels"]] + [0])
    for p in nuevos: p["gridPos"]["y"] += base
    maxid = max([p.get("id", 0) for p in d["panels"]] + [0])
    for k, p in enumerate(nuevos): p["id"] = maxid + 1 + k
    d["panels"] = d["panels"] + nuevos
    r = api("POST", "/api/dashboards/db", {"dashboard": d, "folderUid": f["meta"]["folderUid"], "overwrite": False, "message": "SLO como indicador"})
    print("%-26s %s v%s" % (uid, r["status"], r["data"].get("version")))
