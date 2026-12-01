"""Correcciones de la revisión visual del 24-11-2026 (Chrome)."""
import json, sys
sys.path.insert(0, "dashboards"); from gapi import api
def get(uid): return api("GET", "/api/dashboards/uid/" + uid)["data"]
def put(full, msg):
    r = api("POST", "/api/dashboards/db", {"dashboard": full["dashboard"], "folderUid": full["meta"].get("folderUid", ""), "overwrite": False, "message": msg})
    print("%-14s %s v%s  %s" % (full["dashboard"]["uid"], r["status"], r["data"].get("version", r["data"].get("message")), msg))
def panels(ps):
    for p in ps:
        yield p; yield from panels(p.get("panels", []))
# 1. "All" de las variables encadenadas = todos los del entorno (sin allValue .*)
for uid, vs in [("bic-podman", ["server"]), ("bic-apache", ["instance"]), ("bic-sapase", ["host", "ase_instance"])]:
    f = get(uid)
    for v in f["dashboard"]["templating"]["list"]:
        if v["name"] in vs: v["allValue"] = None
    put(f, "Revisión: All de %s respeta el entorno" % ",".join(vs))
# 2. bic-nodo: carga por vCPU y reemplazo de PSI (no disponible en el kernel UEK)
f = get("bic-nodo")
for p in panels(f["dashboard"]["panels"]):
    if p.get("title") == "Carga 5m / vCPU":
        p["targets"][0]["expr"] = '100 * node_load5{instance="$instance"} / on(instance) count by (instance) (node_cpu_seconds_total{instance="$instance", mode="idle"})'
    if p.get("title") == "Pressure Stall Information":
        p["title"] = "Carga por vCPU (1 / 5 / 15 min)"
        p["description"] = "Carga del sistema dividida por la cantidad de vCPU (100 % = todas las vCPU ocupadas). Reemplaza al panel PSI: el kernel UEK no tiene PSI activado."
        ds = p["targets"][0].get("datasource")
        p["targets"] = [{"datasource": ds, "refId": r, "legendFormat": "carga %s min" % m,
                         "expr": '100 * node_load%s{instance="$instance"} / on(instance) count by (instance) (node_cpu_seconds_total{instance="$instance", mode="idle"})' % m}
                        for r, m in (("A", "1"), ("B", "5"), ("C", "15"))]
        p.setdefault("fieldConfig", {}).setdefault("defaults", {})["unit"] = "percent"
put(f, "Revisión: carga/vCPU corregida y PSI reemplazado")
# 3. bic-servicios: disponibilidad por servicio (una fila por servicio) y títulos cortos
f = get("bic-servicios")
for p in panels(f["dashboard"]["panels"]):
    t = p.get("title")
    if t in ("Disponibilidad por servicio (TCP)", "Respuesta HTTP por servicio"):
        sonda = "tcp" if "TCP" in t else "http"
        p["targets"][0]["expr"] = 'min by (servicio) (probe_success{job="sondas_servicios", sonda="%s", entorno=~"$entorno", instance=~"$instancia", servicio=~"$servicio"})' % sonda
        p["targets"][0]["legendFormat"] = "{{servicio}}"
        p["description"] = "Una fila por servicio: rojo si falla en al menos uno de los servidores seleccionados (detalle en 'Sondas con falla')."
        p["gridPos"]["h"] = 18
    ren = {"Servicios sin conexión (TCP)": "Sin conexión", "Sin respuesta HTTP": "Sin HTTP", "Sondas activas": "Sondas", "Errores en logs (1 h)": "Errores log 1 h"}
    if t in ren: p["title"] = ren[t]
put(f, "Revisión: disponibilidad legible y títulos cortos")
