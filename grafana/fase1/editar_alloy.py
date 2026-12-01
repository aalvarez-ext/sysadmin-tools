#!/usr/bin/env python3
# -*- coding: utf-8 -*-
"""
Fase 1 de mejoras de monitoreo: edita /etc/alloy/config.alloy de un nodo de forma idempotente.

  1. external_labels {entorno, tipo} en cada prometheus.remote_write y loki.write.
  2. prometheus.relabel "filtro_sistema" delante de las métricas del nodo:
     - descarta node_systemd_unit_state con estados distintos de active/failed,
     - (desasybase) entorno="testing" para la instancia BICQA.
  3. prometheus.exporter.self (si falta) y prometheus.relabel "filtro_alloy", que descarta
     las métricas loki_source_file_* por archivo (label "path").
  4. loki.process "filtro_journal" delante del journal: descarta el log de acceso de la
     API de Podman (cada consulta de Alloy y del exportador de Podman).

Uso: editar_alloy.py <config> <entorno> <tipo>     (imprime lo que cambió)
Compatible con Python 3.6.
"""
import re
import sys

p, entorno, tipo = sys.argv[1], sys.argv[2], sys.argv[3]
s = open(p).read()
hechos = []


def bloques(tipo_bloque):
    """(inicio, fin, nombre) de cada bloque de primer nivel `tipo "nombre" {`."""
    out = []
    for m in re.finditer(r'(?m)^' + re.escape(tipo_bloque) + r' "([^"]+)" \{\n', s):
        fin = s.index("\n}", m.end())
        out.append((m.start(), fin, m.group(1)))
    return out


# 1. external_labels ------------------------------------------------------------
LBL = '  external_labels = {\n    entorno = "%s",\n    tipo    = "%s",\n  }\n\n' % (entorno, tipo)
for tb in ("prometheus.remote_write", "loki.write"):
    for ini, fin, nombre in reversed(bloques(tb)):
        if "external_labels" in s[ini:fin]:
            continue
        cab = s.index("{\n", ini) + 2
        s = s[:cab] + LBL + s[cab:]
        hechos.append("external_labels en %s.%s" % (tb, nombre))

rw = bloques("prometheus.remote_write")
if not rw:
    sys.exit("ABORTO: no hay prometheus.remote_write")
RW = "prometheus.remote_write.%s.receiver" % rw[0][2]

# 2. filtro_sistema delante de todos los scrape que van directo a remote_write ----
if 'prometheus.relabel "filtro_sistema"' not in s:
    reglas = '''  rule {
    source_labels = ["__name__", "state"]
    regex         = "node_systemd_unit_state;(activating|deactivating|inactive)"
    action        = "drop"
  }
'''
    if "BICQA" in s:
        reglas += '''
  rule {
    source_labels = ["ase_instance"]
    regex         = "BICQA.*"
    target_label  = "entorno"
    replacement   = "testing"
  }

  rule {
    source_labels = ["groupname"]
    regex         = "BICQA.*"
    target_label  = "entorno"
    replacement   = "testing"
  }
'''
    n = 0
    for ini, fin, nombre in reversed(bloques("prometheus.scrape")):
        cuerpo = s[ini:fin]
        if "prometheus.exporter.self" in cuerpo:
            continue
        nuevo = cuerpo.replace("[%s]" % RW, "[prometheus.relabel.filtro_sistema.receiver]")
        if nuevo != cuerpo:
            s = s[:ini] + nuevo + s[fin:]
            n += 1
    if n:
        s += '''
// node_systemd_unit_state publica 5 estados por unidad: solo se conservan "active" y
// "failed", que son los que usan dashboards y alertas.
prometheus.relabel "filtro_sistema" {
  forward_to = [%s]

%s}
''' % (RW, reglas)
        hechos.append("filtro_sistema delante de %d scrape" % n)

# 3. métricas propias de Alloy + filtro de métricas por archivo -------------------
FILTRO_ALLOY = '''
// Las métricas por archivo de loki.source.file traen un label "path" (una serie por
// archivo, incluidos los rotados): se descartan.
prometheus.relabel "filtro_alloy" {
  forward_to = [%s]

  rule {
    source_labels = ["__name__", "path"]
    regex         = "loki_source_file_.+;.+"
    action        = "drop"
  }
}
''' % RW
if "prometheus.exporter.self" not in s:
    s += '''
// Métricas internas de Alloy (salud del agente)
prometheus.exporter.self "alloy" {}

prometheus.scrape "metricas_alloy" {
  targets         = prometheus.exporter.self.alloy.targets
  forward_to      = [prometheus.relabel.filtro_alloy.receiver]
  scrape_interval = "15s"
}
''' + FILTRO_ALLOY
    hechos.append("exporter.self agregado")
elif 'prometheus.relabel "filtro_alloy"' not in s:
    for ini, fin, nombre in reversed(bloques("prometheus.scrape")):
        cuerpo = s[ini:fin]
        if "prometheus.exporter.self" in cuerpo and "[%s]" % RW in cuerpo:
            s = s[:ini] + cuerpo.replace("[%s]" % RW, "[prometheus.relabel.filtro_alloy.receiver]") + s[fin:]
    s += FILTRO_ALLOY
    hechos.append("filtro_alloy delante de exporter.self")

# 4. filtro del journal -----------------------------------------------------------
if 'loki.process "filtro_journal"' not in s:
    for ini, fin, nombre in reversed(bloques("loki.source.journal")):
        cuerpo = s[ini:fin]
        m = re.search(r"forward_to\s*=\s*\[([^\]]+)\]", cuerpo)
        if not m:
            continue
        destino = m.group(1).strip()
        cuerpo = cuerpo[:m.start()] + "forward_to    = [loki.process.filtro_journal.receiver]" + cuerpo[m.end():]
        s = s[:ini] + cuerpo + s[fin:]
        s += '''
// La API de Podman (podman.socket) registra en el journal cada consulta de Alloy y del
// exportador de Podman ("GET /v1.44/containers/... HTTP/1.1"): ~135.000 líneas cada 6 h.
loki.process "filtro_journal" {
  forward_to = [%s]

  stage.drop {
    expression          = "^@ - - \\\\[[^\\\\]]+\\\\] \\"(GET|HEAD) /v[0-9.]+/"
    drop_counter_reason = "api_podman"
  }
}
''' % destino
        hechos.append("filtro_journal delante de %s" % nombre)
        break

# 5. desasybase: logs de BICQA con entorno=testing ----------------------------------
if "BICQA" in s:
    s2 = re.sub(r'(ase_instance = "BICQA[^"]*",)(?! entorno)', r'\1 entorno = "testing",', s)
    if s2 != s:
        s = s2
        hechos.append("logs BICQA con entorno=testing")

open(p, "w").write(s)
print("CAMBIOS: " + ("; ".join(hechos) if hechos else "ninguno (ya estaba aplicado)"))
