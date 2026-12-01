#!/usr/bin/env python3
# Fase 1 en el servidor central (como usuariopdm). Edita loki-config, prometheus.yaml,
# targets_urls.json y alert_rules.yaml con respaldo; valida y reinicia; restaura si falla.
import json, os, shutil, subprocess, sys, time, yaml
os.environ["XDG_RUNTIME_DIR"] = "/run/user/%d" % os.getuid()
os.chdir("/home/usuariopdm/monitoreo")
TS = time.strftime("%Y%m%d%H%M%S")
def sh(cmd, check=True):
    r = subprocess.run(cmd, shell=True, stdout=subprocess.PIPE, stderr=subprocess.STDOUT, universal_newlines=True)
    if check and r.returncode: raise RuntimeError("%s\n%s" % (cmd, r.stdout[-1500:]))
    return r.stdout
def montaje(cont, destino):
    mounts = json.loads(sh("podman inspect %s" % cont))[0]["Mounts"]
    for m in mounts:
        if m["Destination"] == destino: return m["Source"]
    for m in mounts:
        if destino.startswith(m["Destination"].rstrip("/") + "/"): return m["Source"] + destino[len(m["Destination"]):]
    raise RuntimeError("no encuentro el montaje de %s en %s" % (destino, cont))
F = {
  "loki": montaje("loki", "/etc/loki/local-config.yaml"),
  "prom": montaje("prometheus", "/etc/prometheus/prometheus.yaml"),
  "tgt":  montaje("prometheus", "/etc/prometheus/targets_urls.json"),
  "rules": "/home/usuariopdm/monitoreo/grafana/provisioning/alerting/alert_rules.yaml",
}
for k, v in F.items(): print("archivo %-5s %s" % (k, v))
BAK = {k: "%s.bak-fase1-%s" % (v, TS) for k, v in F.items()}
for k in F: shutil.copy2(F[k], BAK[k])
def restaurar(motivo):
    print("!! %s: restauro los 4 archivos y reinicio" % motivo)
    for k in F: shutil.copyfile(BAK[k], F[k])
    sh("podman restart loki prometheus grafana", check=False); sys.exit(1)
def escribir(path, texto):
    with open(path, "w") as fh: fh.write(texto)   # misma inode: el bind mount lo ve
try:
    # Loki: retención real y patrones
    d = yaml.safe_load(open(F["loki"]))
    c = d.setdefault("compactor", {})
    c.update({"working_directory": "/loki/compactor", "compaction_interval": "10m", "retention_enabled": True,
              "retention_delete_delay": "2h", "delete_request_store": "filesystem"})
    d.setdefault("limits_config", {}).setdefault("retention_period", "168h")
    d.setdefault("pattern_ingester", {})["enabled"] = True
    escribir(F["loki"], yaml.safe_dump(d, default_flow_style=False, sort_keys=False, allow_unicode=True))
    # Prometheus: etiquetas en jobs propios y autoobservación de Loki y Grafana
    p = yaml.safe_load(open(F["prom"]))
    lbl = {"entorno": "desarrollo", "tipo": "monitoreo"}
    jobs = {j["job_name"]: j for j in p["scrape_configs"]}
    for n in ("prometheus", "blackbox_exporter"):
        for sc in jobs[n].get("static_configs", []): sc.setdefault("labels", {}).update(lbl)
    if "loki" not in jobs:
        p["scrape_configs"].append({"job_name": "loki", "static_configs": [{"targets": ["loki:3100"], "labels": dict(lbl)}]})
    if "grafana" not in jobs:
        p["scrape_configs"].append({"job_name": "grafana", "scheme": "https", "tls_config": {"insecure_skip_verify": True},
                                    "static_configs": [{"targets": ["grafana:3000"], "labels": dict(lbl)}]})
    escribir(F["prom"], yaml.safe_dump(p, default_flow_style=False, sort_keys=False, allow_unicode=True))
    # Portales: entorno (Intranet/Internet) pasa a "red"; entorno = produccion, tipo = web
    t = json.load(open(F["tgt"]))
    for e in t:
        l = e.setdefault("labels", {})
        if l.get("entorno") in ("Intranet", "Internet"): l["red"] = l.pop("entorno")
        l["entorno"] = "produccion"; l["tipo"] = "web"
    escribir(F["tgt"], json.dumps(t, indent=2, ensure_ascii=False) + "\n")
    # Reglas: los resúmenes de las URLs usan ahora $labels.red
    r = open(F["rules"]).read(); n = r.count("$labels.entorno")
    escribir(F["rules"], r.replace("$labels.entorno", "$labels.red")); yaml.safe_load(open(F["rules"]))
    print("reglas: %d reemplazos $labels.entorno -> $labels.red" % n)
    # Validación antes de reiniciar
    print(sh("podman exec prometheus promtool check config /etc/prometheus/prometheus.yaml").strip().splitlines()[-1])
    print(sh("podman exec loki /usr/bin/loki -config.file=/etc/loki/local-config.yaml -verify-config 2>&1 | tail -2", check=False).strip() or "loki verify-config sin salida")
except Exception as ex:
    restaurar("error: %s" % ex)
sh("podman restart loki prometheus grafana"); time.sleep(40)
ok = {
  "prometheus": sh("curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:9090/-/ready", check=False),
  "loki": sh("curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:3100/ready", check=False),
  "grafana": sh("curl -sk -o /dev/null -w '%{http_code}' https://127.0.0.1:3000/api/health", check=False),
}
print("estado tras reiniciar:", ok)
if ok["prometheus"] != "200" or ok["grafana"] != "200": restaurar("un servicio no quedó listo")
print("LISTO central (respaldos *.bak-fase1-%s)" % TS)
