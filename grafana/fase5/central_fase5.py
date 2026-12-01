#!/usr/bin/env python3
# Central (usuariopdm): 1) recorta métricas de autoobservación de Grafana y Loki en Prometheus,
# 2) despliega las reglas de alerta (desplegar_alertas.py). Respaldo y restauración automáticos.
import json, os, shutil, subprocess, sys, time, yaml
os.environ["XDG_RUNTIME_DIR"] = "/run/user/%d" % os.getuid()
def sh(c, check=True):
    r = subprocess.run(c, shell=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, universal_newlines=True)
    if check and r.returncode: raise RuntimeError("%s\n%s" % (c, r.stdout[-1200:]))
    return r.stdout
PROM = "/home/usuariopdm/monitoreo/prometheus/prometheus.yaml"
B = PROM + ".bak-fase5-" + time.strftime("%Y%m%d%H%M%S"); shutil.copy2(PROM, B); print("respaldo:", B)
KEEP = {
 "grafana": "up|process_(cpu_seconds_total|resident_memory_bytes|start_time_seconds)|go_goroutines|grafana_build_info|grafana_alerting_(rule_evaluations_total|rule_evaluation_failures_total|alerts|notifications_total|notification_latency_seconds_(count|sum)|schedule_rules_scheduled)|grafana_http_request_duration_seconds_(count|sum)|grafana_datasource_request_total",
 "loki": "up|process_(cpu_seconds_total|resident_memory_bytes|start_time_seconds)|go_goroutines|loki_build_info|loki_distributor_(bytes|lines)_received_total|loki_discarded_(samples|bytes)_total|loki_ingester_(memory_streams|streams_created_total|chunks_flushed_total)|loki_request_duration_seconds_(count|sum)|loki_compactor_.*|loki_boltdb_shipper_(compact|retention).*_total|loki_panic_total|loki_internal_log_messages_total|loki_ruler_.*_total",
}
try:
    p = yaml.safe_load(open(PROM)); n = 0
    for j in p["scrape_configs"]:
        if j["job_name"] in KEEP:
            j["metric_relabel_configs"] = [{"source_labels": ["__name__"], "regex": "(%s)" % KEEP[j["job_name"]], "action": "keep"}]; n += 1
    with open(PROM, "w") as fh: fh.write(yaml.safe_dump(p, default_flow_style=False, sort_keys=False, allow_unicode=True))
    print("jobs recortados:", n)
    print(sh("podman exec prometheus promtool check config /etc/prometheus/prometheus.yaml").strip().splitlines()[-1])
    sh("cd /home/usuariopdm/monitoreo && podman restart prometheus"); time.sleep(20)
    ok = sh("curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9090/-/ready", check=False)
    print("prometheus ready:", ok)
    if ok != "200": raise RuntimeError("Prometheus no quedó listo")
except Exception as ex:
    print("!! %s: restauro prometheus.yaml" % ex); shutil.copyfile(B, PROM); sh("cd /home/usuariopdm/monitoreo && podman restart prometheus", check=False); sys.exit(1)
print("== despliegue de reglas de alerta")
r = subprocess.run(["python3", "/tmp/fase2/desplegar_alertas.py"]); sys.exit(r.returncode)
