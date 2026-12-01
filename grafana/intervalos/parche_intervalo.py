#!/usr/bin/env python3
# Nodos Podman (idempotente): scrape_interval = "15s" en metricas_locales, contenedores_podman,
# sondas_servicios y beyla. Sin el atributo Alloy usa 1m; a 30s una ventana de 1m tiene solo 2 muestras.
import re, sys
p = sys.argv[1]; s = open(p).read(); hechos = []
for nombre in ("metricas_locales", "contenedores_podman", "sondas_servicios", "beyla"):
    cab = 'prometheus.scrape "%s" {' % nombre
    i = s.find(cab)
    if i < 0: print("AVISO: no existe el bloque %s" % nombre); continue
    fin = s.find("\n}\n", i)
    if fin < 0: sys.exit("no encontré el cierre del bloque %s" % nombre)
    cuerpo = s[i:fin]
    m = re.search(r'scrape_interval\s*=\s*"([^"]+)"', cuerpo)
    if m and m.group(1) == "15s": continue
    if m: nuevo = cuerpo[:m.start(1)] + "15s" + cuerpo[m.end(1):]
    else: nuevo = cuerpo + '\n  scrape_interval = "15s"'
    s = s[:i] + nuevo + s[fin:]
    hechos.append(nombre + ("" if not m else " (%s→15s)" % m.group(1)))
open(p, "w").write(s); print("CAMBIOS: " + ("scrape_interval 15s en " + ", ".join(hechos) if hechos else "ninguno"))
