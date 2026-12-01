#!/usr/bin/env python3
"""
Fase 2 (alertas inteligentes): genera los archivos de provisioning de reglas a partir del
export real de Grafana (alertas/actual/alert_rules.yaml), con estos cambios:

- Todas las reglas conservan `entorno` y `tipo` (las agregaciones los incluyen) para poder
  rutear por entorno.
- Reglas de contenedores robustas ante series duplicadas (max by en el lado derecho).
- ServidorSinTelemetria ignora series sin `entorno` (evita falsas alarmas tras un cambio de etiquetas).
- Disco: CasiLleno > 90 % (warning), Critico > 95 % (critical) y SeLlenaEn24h (predict_linear).
- Grupo servidores_apache (no estaba cargado) con errores 5xx como proporción.
- Anotaciones runbook_url (Docmost) y dashboard_url (Grafana con variables) en todas las reglas.

Salida: alertas/provisioning/reglas-*.yaml (un archivo por grupo).
"""
import copy
import os
import yaml

BASE = os.path.dirname(os.path.abspath(__file__))
DS = "fg4oh13bohz40a"
G = "https://192.168.221.59:3000"
W = "https://wiki.ccs.cl:3002/s/bic/p/"
DOC = {
    "podman": W + "configuracion-nodos-podman-c1UOGDoTbG",
    "apache": W + "configuracion-nodos-apaches-p9gPPpGX0X",
    "sap": W + "configuracion-nodos-sap-ase-GAdFtngmxp",
    "batch": W + "configuracion-nodos-batch-kN2H3Bhadb",
    "principal": W + "grafana-fase-de-pruebas-HOq2EvQ5mf",
}
# Runbook de los procesos batch según el label `proceso` (tablas "Operación y diagnóstico")
RB_BATCH = ('{{ if eq $labels.proceso "comercial" }}' + W + 'boletin-comercial-N1Tz1nC4p1'
            '{{ else if eq $labels.proceso "infocom" }}' + W + 'boletin-infocom-3twzIV8KrY'
            '{{ else if eq $labels.proceso "concursable" }}' + W + 'boletin-concursable-XnJBtJyZmC'
            '{{ else if eq $labels.proceso "laboral" }}' + W + 'boletin-laboral-FIqyoNCWtl'
            '{{ else }}' + DOC["batch"] + '{{ end }}')
DASH = {
    "nodo": G + "/d/bic-nodo?var-instance={{ $labels.instance }}",
    "podman": G + "/d/bic-podman?var-server={{ $labels.instance }}&var-container={{ $labels.name }}",
    "batch": G + "/d/bic-batch?var-instancia={{ $labels.instance }}&var-proceso={{ $labels.proceso }}",
    "sap": G + "/d/bic-sapase?var-host={{ $labels.instance }}&var-ase_instance={{ $labels.ase_instance }}",
    "apache": G + "/d/bic-apache?var-instance={{ $labels.instance }}",
    "urls": G + "/d/boletin-urls-blackbox-v1?var-aplicacion={{ $labels.nombre_web }}",
}
EXCL = 'name!~"podman-exporter|grafana|loki|prometheus|blackbox.*"'
FS = 'mountpoint=~"/|/home|/var|/var/log|/u01", fstype!~"tmpfs|overlay"'


def regla(uid, title, expr, op, th, for_, sev, summary, desc, runbook, dash, nodata="OK"):
    return {
        "uid": uid, "title": title, "condition": "C",
        "data": [
            {"refId": "A", "relativeTimeRange": {"from": 300, "to": 0}, "datasourceUid": DS,
             "model": {"expr": expr, "intervalMs": 1000, "maxDataPoints": 43200, "refId": "A"}},
            {"refId": "B", "datasourceUid": "__expr__",
             "model": {"expression": "A", "reducer": "last", "refId": "B", "settings": {"mode": "dropNN"}, "type": "reduce"}},
            {"refId": "C", "datasourceUid": "__expr__",
             "model": {"conditions": [{"evaluator": {"params": [th], "type": op}}], "expression": "B", "refId": "C", "type": "threshold"}},
        ],
        "noDataState": nodata, "execErrState": "Error", "for": for_,
        "annotations": {"summary": summary, "description": desc, "runbook_url": runbook, "dashboard_url": dash},
        "labels": {"severity": sev},
    }


def set_expr(r, expr):
    for d in r["data"]:
        if d["model"].get("expr"):
            d["model"]["expr"] = expr


def anotar(r, runbook, dash):
    r.setdefault("annotations", {})
    r["annotations"]["runbook_url"] = runbook
    r["annotations"]["dashboard_url"] = dash


actual = yaml.safe_load(open(os.path.join(BASE, "actual", "alert_rules.yaml")))
grupos = {g["name"]: g for g in actual["groups"]}
salida = {}

# --- podman_y_servidores ---------------------------------------------------------------
g = copy.deepcopy(grupos["podman_y_servidores"])
rules = []
for r in g["rules"]:
    t = r["title"]
    if t == "ContenedorPodmanCaido":
        set_expr(r, '((podman_container_state != 2) + 1) * on(instance, id) group_left(name) '
                    'max by (instance, id, name) (podman_container_info{%s})' % EXCL)
        anotar(r, DOC["podman"], DASH["podman"])
    elif t == "ContenedorPodmanReiniciado":
        set_expr(r, '((time() - podman_container_started_seconds) < 120) * on(instance, id) group_left(name) '
                    'max by (instance, id, name) (podman_container_info{%s})' % EXCL)
        anotar(r, DOC["podman"], DASH["podman"])
    elif t == "ContenedorBucleReinicios":
        set_expr(r, 'changes(podman_container_started_seconds[15m]) * on(instance, id) group_left(name) '
                    'max by (instance, id, name) (podman_container_info{%s}) > 2' % EXCL)
        anotar(r, DOC["podman"], DASH["podman"])
    elif t == "ServidorSinTelemetria":
        set_expr(r, '(time() - max by (instance, entorno, tipo) (timestamp(node_uname_info{entorno!=""}))) '
                    'or (max by (instance, entorno, tipo) (last_over_time(node_uname_info{entorno!=""}[24h])) * 0 + 999)')
        anotar(r, DOC["principal"], DASH["nodo"])
    elif t == "DiscoCasiLleno":
        set_expr(r, '100 - ((node_filesystem_avail_bytes{%s} / node_filesystem_size_bytes{%s}) * 100) > 90' % (FS, FS))
        r["for"] = "15m"
        r["annotations"]["summary"] = "Disco sobre 90 % en {{ $labels.instance }} ({{ $labels.mountpoint }})"
        r["annotations"]["description"] = "La partición {{ $labels.mountpoint }} en {{ $labels.instance }} supera el 90 % de ocupación."
        anotar(r, DOC["principal"], DASH["nodo"])
    elif t == "MemoriaAltaServidor":
        anotar(r, DOC["principal"], DASH["nodo"])
    rules.append(r)
rules.append(regla(
    "rule_disco_critico", "DiscoCritico",
    '100 - ((node_filesystem_avail_bytes{%s} / node_filesystem_size_bytes{%s}) * 100) > 95' % (FS, FS),
    "gt", 0, "5m", "critical",
    "Disco sobre 95 % en {{ $labels.instance }} ({{ $labels.mountpoint }})",
    "La partición {{ $labels.mountpoint }} en {{ $labels.instance }} supera el 95 %: riesgo de detener procesos o la base.",
    DOC["principal"], DASH["nodo"]))
rules.append(regla(
    "rule_disco_lleno_pronto", "DiscoSeLlenaEn24h",
    '(predict_linear(node_filesystem_avail_bytes{%s}[6h], 86400) < 0) and on(instance, mountpoint) '
    '(100 - ((node_filesystem_avail_bytes{%s} / node_filesystem_size_bytes{%s}) * 100) > 80)' % (FS, FS, FS),
    "lt", 0, "30m", "warning",
    "Disco se llenará en menos de 24 h: {{ $labels.instance }} ({{ $labels.mountpoint }})",
    "Con la tendencia de las últimas 6 horas, {{ $labels.mountpoint }} en {{ $labels.instance }} se llena antes de 24 horas (ya supera el 80 %).",
    DOC["principal"], DASH["nodo"]))
g["rules"] = rules
salida["reglas-servidores.yaml"] = g

# --- aplicaciones_web_urls -------------------------------------------------------------
g = copy.deepcopy(grupos["aplicaciones_web_urls"])
for r in g["rules"]:
    anotar(r, DOC["principal"], DASH["urls"])
salida["reglas-urls.yaml"] = g

# --- servidores_batch ------------------------------------------------------------------
g = copy.deepcopy(grupos["servidores_batch"])
for r in g["rules"]:
    if r["title"] == "BatchErrorEnLog":
        set_expr(r, 'sum by (instance, entorno, tipo, proceso, log, error) (increase(loki_process_custom_batch_errors_total[5m])) > 0')
    anotar(r, RB_BATCH, DASH["batch"])
salida["reglas-batch.yaml"] = g

# --- servidores_sap_ase ----------------------------------------------------------------
g = copy.deepcopy(grupos["servidores_sap_ase"])
for r in g["rules"]:
    if r["title"] == "SapAseErrorCriticoLog":
        set_expr(r, 'sum by (instance, entorno, tipo, host, ase_instance, ase_error) '
                    '(increase(loki_process_custom_sap_ase_errors_total{ase_severity=~"1[7-9]|2[0-9]"}[5m])) > 0')
    anotar(r, DOC["sap"], DASH["sap"])
salida["reglas-sap-ase.yaml"] = g

# --- servidores_apache (nuevo en Grafana) ----------------------------------------------
REQ = "loki_process_custom_apache_http_requests_total"
salida["reglas-apache.yaml"] = {
    "orgId": 1, "name": "servidores_apache", "folder": "Monitoreo Web", "interval": "1m",
    "rules": [
        regla("rule_apache_caido", "ApacheCaido", "apache_up", "lt", 1, "1m", "critical",
              "Servicio Apache caído en {{ $labels.instance }}",
              "httpd en {{ $labels.instance }} no responde en /server-status hace más de 1 minuto.",
              DOC["apache"], DASH["apache"]),
        regla("rule_apache_reiniciado", "ApacheReiniciado", "apache_uptime_seconds_total < 120", "gt", 0, "0s", "warning",
              "Servicio Apache reiniciado en {{ $labels.instance }}",
              "httpd en {{ $labels.instance }} arrancó hace menos de 2 minutos.",
              DOC["apache"], DASH["apache"]),
        regla("rule_apache_workers_saturados", "ApacheWorkersSaturados",
              '(sum by (instance, entorno, tipo) (apache_workers{state="busy"}) / sum by (instance, entorno, tipo) (apache_workers)) * 100 > 85',
              "gt", 0, "3m", "warning",
              "Workers de Apache sobre 85 % en {{ $labels.instance }}",
              "La ocupación de workers en {{ $labels.instance }} supera el 85 % hace más de 3 minutos.",
              DOC["apache"], DASH["apache"]),
        regla("rule_apache_errores_5xx", "ApacheErrores5xx",
              '(sum by (instance, entorno, tipo) (rate(%s{status=~"5.."}[5m])) / sum by (instance, entorno, tipo) (rate(%s[5m]))) * 100 > 5 '
              'and on(instance, entorno, tipo) sum by (instance, entorno, tipo) (rate(%s{status=~"5.."}[5m])) > 0.2' % (REQ, REQ, REQ),
              "gt", 0, "5m", "critical",
              "Errores 5xx sobre 5 % en {{ $labels.instance }}",
              "Más del 5 % de las respuestas de Apache en {{ $labels.instance }} son 5xx (y más de 12 por minuto): revisar los backends del proxy.",
              DOC["apache"], DASH["apache"]),
        regla("rule_apache_errores_404", "ApacheErrores404Altos",
              '(sum by (instance, entorno, tipo) (rate(%s{status="404"}[5m])) / sum by (instance, entorno, tipo) (rate(%s[5m]))) * 100 > 20 '
              'and on(instance, entorno, tipo) sum by (instance, entorno, tipo) (rate(%s{status="404"}[5m])) > 1' % (REQ, REQ, REQ),
              "gt", 0, "10m", "warning",
              "Muchas respuestas 404 en {{ $labels.instance }}",
              "Más del 20 % de las respuestas de {{ $labels.instance }} son 404 (y más de 1 por segundo): revisar enrutamiento o recursos faltantes.",
              DOC["apache"], DASH["apache"]),
    ],
}


# --- servicios_aplicaciones (fase 3: sondas, logs, Beyla, Apache %D, SAP testigo) ------
DASH_SERV = G + "/d/bic-podman?var-server={{ $labels.instance }}&var-container={{ $labels.servicio }}"
SONDA = 'probe_success{job="sondas_servicios", sonda="%s"}'
salida["reglas-aplicaciones.yaml"] = {
    "orgId": 1, "name": "servicios_aplicaciones", "folder": "Monitoreo Infraestructura", "interval": "1m",
    "rules": [
        regla("rule_servicio_no_responde", "ServicioNoResponde", SONDA % "tcp", "lt", 1, "2m", "critical",
              "Servicio sin conexión: {{ $labels.servicio }} ({{ $labels.puerto }}) en {{ $labels.instance }}",
              "El puerto {{ $labels.puerto }} de {{ $labels.servicio }} no acepta conexiones TCP hace más de 2 minutos.",
              DOC["podman"], DASH_SERV),
        regla("rule_servicio_http_error", "ServicioHttpConError",
              '(%s == 0) and on(instance, servicio, puerto) (%s == 1)' % (SONDA % "http", SONDA % "tcp"),
              "lt", 1, "5m", "warning",
              "Servicio no responde HTTP: {{ $labels.servicio }} ({{ $labels.puerto }}) en {{ $labels.instance }}",
              "{{ $labels.servicio }} acepta conexiones pero no responde HTTP o responde 5xx hace más de 5 minutos (posible servicio colgado).",
              DOC["podman"], DASH_SERV),
        regla("rule_servicio_errores_log", "ServicioErroresEnLog",
              'sum by (instance, entorno, tipo, servicio) (increase(loki_process_custom_app_log_errors_total[10m])) > 10',
              "gt", 0, "0s", "warning",
              "Muchos errores en el log de {{ $labels.servicio }} ({{ $labels.instance }})",
              "{{ $labels.servicio }} registró más de 10 líneas ERROR en 10 minutos. Revisar el log (Logs Drilldown, pestaña Patterns).",
              DOC["podman"], DASH_SERV),
        regla("rule_servicio_lento", "ServicioLento",
              'histogram_quantile(0.95, sum by (le, instance, entorno, tipo, service_name) (rate(http_server_request_duration_seconds_bucket{job="beyla"}[5m]))) > 2',
              "gt", 0, "10m", "warning",
              "Servicio lento (p95 > 2 s): {{ $labels.service_name }} en {{ $labels.instance }}",
              "El percentil 95 del tiempo de respuesta de {{ $labels.service_name }} (medido con Beyla) supera 2 segundos hace 10 minutos.",
              DOC["podman"], DASH_SERV),
        regla("rule_apache_lento", "ApacheLento",
              'histogram_quantile(0.95, sum by (le, instance, entorno, tipo, vhost) (rate(loki_process_custom_apache_request_duration_microseconds_bucket[10m]))) / 1e6 > 3',
              "gt", 0, "10m", "warning",
              "Apache lento (p95 > 3 s): {{ $labels.vhost }} en {{ $labels.instance }}",
              "El percentil 95 del tiempo de respuesta del virtual host {{ $labels.vhost }} supera 3 segundos hace 10 minutos.",
              DOC["apache"], DASH["apache"]),
        regla("rule_sap_ase_lento", "SapAseRespuestaLenta", "sap_ase_canary_seconds > 1", "gt", 0, "5m", "warning",
              "SAP ASE lento: {{ $labels.ase_instance }} ({{ $labels.instance }})",
              "La consulta testigo (select 'OK') de {{ $labels.ase_instance }} tarda más de 1 segundo hace 5 minutos.",
              DOC["sap"], DASH["sap"]),
    ],
}


# --- bic_grabaciones (reglas de grabación) y slo_y_linea_base ------------------------------
def grabacion(uid, title, metric, expr):
    return {"uid": uid, "title": title,
            "data": [{"refId": "A", "relativeTimeRange": {"from": 300, "to": 0}, "datasourceUid": DS,
                      "model": {"expr": expr, "instant": True, "intervalMs": 1000, "maxDataPoints": 43200, "refId": "A"}}],
            "isPaused": False, "record": {"metric": metric, "from": "A", "targetDatasourceUid": DS}}

FALLAS = open(os.path.join(os.path.dirname(BASE), "dashboards", "fallas.promql")).read().replace('entorno="$entorno"', 'entorno=~".+"')
URL = 'probe_success{job="monitoreo_urls", red!=""}'
SRV = 'probe_success{job="sondas_servicios", sonda="http"}'
REQ = "loki_process_custom_apache_http_requests_total"
gr = [grabacion("rec_fallas", "GrabaFallasPorEntornoTipo", "bic:fallas:count", "count by (entorno, tipo) (%s)" % FALLAS)]
for w in ("5m", "30m", "1h", "6h"):
    gr.append(grabacion("rec_url_error_%s" % w, "GrabaErrorPortales%s" % w, "bic:url_error_ratio:rate%s" % w,
                        "1 - avg by (entorno, tipo, nombre_web, red) (avg_over_time(%s[%s]))" % (URL, w)))
    gr.append(grabacion("rec_servicio_error_%s" % w, "GrabaErrorServicios%s" % w, "bic:servicio_error_ratio:rate%s" % w,
                        "1 - avg by (entorno, tipo, instance, servicio) (avg_over_time(%s[%s]))" % (SRV, w)))
gr.append(grabacion("rec_apache_req", "GrabaTraficoApache", "bic:apache_requests:rate10m",
                    "sum by (entorno, tipo, instance) (rate(%s[10m]))" % REQ))
gr.append(grabacion("rec_app_errores", "GrabaErroresApps", "bic:app_errors:rate10m",
                    "sum by (entorno, tipo, instance, servicio) (rate(loki_process_custom_app_log_errors_total[10m]))"))
salida["reglas-grabaciones.yaml"] = {"orgId": 1, "name": "bic_grabaciones", "folder": "Monitoreo Infraestructura", "interval": "1m", "rules": gr}

DASH_URLS = DASH["urls"]
DASH_SERV2 = G + "/d/bic-podman?var-server={{ $labels.instance }}&var-container={{ $labels.servicio }}"
SLO_URL, SLO_SRV = 0.995, 0.99
bu, bs = 1 - SLO_URL, 1 - SLO_SRV
BASE1 = "sum by (entorno, tipo, instance) (rate(%s[10m] offset 1d))" % REQ
BASE7 = "sum by (entorno, tipo, instance) (rate(%s[10m] offset 7d))" % REQ
LINEA_BASE = "(((%s) + (%s)) / 2 or (%s))" % (BASE1, BASE7, BASE1)
salida["reglas-linea-base.yaml"] = {
    "orgId": 1, "name": "linea_base", "folder": "Monitoreo Web", "interval": "1m",
    "rules": [
        regla("rule_trafico_apache_caida", "TraficoApacheAnormalmenteBajo",
              "(sum by (entorno, tipo, instance) (rate(%s[10m])) < 0.3 * %s) and on(entorno, tipo, instance) (%s > 0.5)" % (REQ, LINEA_BASE, LINEA_BASE),
              "gt", -1, "15m", "warning",
              "Tráfico de Apache anormalmente bajo en {{ $labels.instance }}",
              "{{ $labels.instance }} recibe menos del 30 %% de lo normal para esta hora (promedio de hace 1 y 7 días). Puede indicar que el balanceador dejó de enviarle tráfico o un problema de red.",
              DOC["apache"], DASH["apache"]),
        regla("rule_trafico_apache_pico", "TraficoApacheAnormalmenteAlto",
              "(sum by (entorno, tipo, instance) (rate(%s[10m])) > 3 * %s) and on(entorno, tipo, instance) (sum by (entorno, tipo, instance) (rate(%s[10m])) > 5)" % (REQ, LINEA_BASE, REQ),
              "gt", 0, "15m", "warning",
              "Tráfico de Apache anormalmente alto en {{ $labels.instance }}",
              "{{ $labels.instance }} recibe más del triple de lo normal para esta hora (promedio de hace 1 y 7 días).",
              DOC["apache"], DASH["apache"]),
        regla("rule_errores_app_anomalos", "ErroresAppSobreLoNormal",
              "(sum by (entorno, tipo, instance, servicio) (rate(loki_process_custom_app_log_errors_total[10m])) > 5 * clamp_min(sum by (entorno, tipo, instance, servicio) (rate(loki_process_custom_app_log_errors_total[10m] offset 1d)), 0.002)) and on(entorno, tipo, instance, servicio) (sum by (entorno, tipo, instance, servicio) (increase(loki_process_custom_app_log_errors_total[10m])) > 5)",
              "gt", 0, "10m", "warning",
              "Errores fuera de lo normal en {{ $labels.servicio }} ({{ $labels.instance }})",
              "{{ $labels.servicio }} registra más de 5 veces los errores de ayer a esta hora (y más de 5 en 10 minutos). Revisar el log o la pestaña Patterns de Logs Drilldown.",
              DOC["podman"], DASH_SERV2),
    ],
}

# Reglas retiradas: deben declararse en deleteRules (24-11-2026: el SLO queda solo como indicador)
RETIRADAS = ["rule_slo_portal_rapida", "rule_slo_portal_lenta", "rule_slo_servicio_rapida", "rule_slo_servicio_lenta"]

out = os.path.join(BASE, "provisioning")
os.makedirs(out, exist_ok=True)
total = 0
for nombre, grupo in salida.items():
    total += len(grupo["rules"])
    with open(os.path.join(out, nombre), "w") as fh:
        fh.write("# Generado por alertas/generar_reglas.py — editar el generador, no este archivo.\n")
        doc = {"apiVersion": 1, "groups": [grupo]}
        if nombre == "reglas-linea-base.yaml":
            doc["deleteRules"] = [{"orgId": 1, "uid": u} for u in RETIRADAS]
        yaml.safe_dump(doc, fh, sort_keys=False, allow_unicode=True, width=200)
    print("%-22s %-24s %2d reglas" % (nombre, grupo["name"], len(grupo["rules"])))
print("total", total)
