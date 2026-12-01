import sys
p = "/etc/alloy/config.alloy"; s = open(p).read()
def once(old, new):
    global s
    assert s.count(old) == 1, ("no encontrado o repetido", old[:70]); s = s.replace(old, new)
LBL = '  external_labels = {\n    entorno = "desarrollo",\n    tipo    = "batch",\n  }\n\n'
if "external_labels" not in s:
    once('prometheus.remote_write "prom_central" {\n', 'prometheus.remote_write "prom_central" {\n' + LBL)
    once('loki.write "loki_central" {\n', 'loki.write "loki_central" {\n' + LBL)
if "filtro_sistema" not in s:
    once('''prometheus.scrape "metricas_locales" {
  targets         = prometheus.exporter.unix.servidor.targets
  forward_to      = [prometheus.remote_write.prom_central.receiver]''', '''prometheus.scrape "metricas_locales" {
  targets         = prometheus.exporter.unix.servidor.targets
  forward_to      = [prometheus.relabel.filtro_sistema.receiver]''')
    once('// Métricas internas de Alloy (salud del agente)', '''// node_systemd_unit_state publica 5 estados por unidad (~1.000 unidades): solo se
// conservan "active" y "failed", que son los que usan dashboards y alertas.
prometheus.relabel "filtro_sistema" {
  forward_to = [prometheus.remote_write.prom_central.receiver]

  rule {
    source_labels = ["__name__", "state"]
    regex         = "node_systemd_unit_state;(activating|deactivating|inactive)"
    action        = "drop"
  }
}

// Métricas internas de Alloy (salud del agente)''')
once('{ __path__ = "/u01/bicdesa/bic_supcam/execproc.log",      job = "batch_logs", component = "batch", usuario = "bicdesa", proceso = "comercial", log = "cola_bic",     host = constants.hostname },',
     '// execproc.log se recorta con mv: se lee la copia incremental del recolector (sin duplicados)\n    { __path__ = "/home/bicdesa/monitoreo/logs/cola_bic.log", job = "batch_logs", component = "batch", usuario = "bicdesa", proceso = "comercial", log = "cola_bic",     host = constants.hostname },')
once('{ __path__ = "/home/moldesa/mol_supcam/execproc.log",         job = "batch_logs", component = "batch", usuario = "moldesa", proceso = "infocom", log = "cola_mol",  host = constants.hostname },',
     '{ __path__ = "/home/moldesa/monitoreo/logs/cola_mol.log",       job = "batch_logs", component = "batch", usuario = "moldesa", proceso = "infocom", log = "cola_mol",  host = constants.hostname },')
open(p, "w").write(s); print("config editada")
