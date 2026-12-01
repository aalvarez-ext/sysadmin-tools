#!/usr/bin/env python3
# Parche (nodos Podman, idempotente): en loki.relabel "servicio_apps", renombra el label "servicio"
# de los archivos de log cuyo nombre no coincide con el contenedor, para que los dashboards
# puedan filtrar los logs de archivo por el nombre del contenedor (decisión del 26-11-2026).
# Mapeo confirmado con los mensajes de logback en la consola de cada contenedor (los 4 nodos).
import sys

MAPEO = [
    ("backend-bo-aclaracion", "backend-bo-aclaraciones"),
    ("backend-bo-login\\\\.2\\\\.0\\\\.0", "backend-bo-loginase"),
    ("backend\\\\.login-sybase", "backend-login-sybase"),
    ("ws-bicenlinea", "ws-bicenlinea-sybase"),
]
MARCA = "// servicio = nombre del contenedor cuando el archivo se llama distinto"

p = sys.argv[1]
s = open(p).read()
if MARCA in s:
    print("CAMBIOS: ninguno (ya aplicado)")
    sys.exit(0)

cab = 'loki.relabel "servicio_apps" {'
if s.count(cab) != 1:
    sys.exit("ERROR: no encontré exactamente un bloque %s" % cab)
ini = s.index(cab)
fin = s.index("\n}\n", ini)  # cierre del bloque (llave en la columna 0)
bloque = s[ini:fin]
if 'source_labels = ["filename"]' not in bloque or 'target_label  = "servicio"' not in bloque:
    sys.exit("ERROR: el bloque servicio_apps no tiene la regla esperada (filename -> servicio)")

reglas = "\n\n  " + MARCA
for origen, destino in MAPEO:
    reglas += '''
  rule {
    source_labels = ["servicio"]
    regex         = "%s"
    target_label  = "servicio"
    replacement   = "%s"
  }''' % (origen, destino)

s = s[:fin] + reglas + s[fin:]
open(p, "w").write(s)
print("CAMBIOS: %d reglas de renombre de servicio" % len(MAPEO))
