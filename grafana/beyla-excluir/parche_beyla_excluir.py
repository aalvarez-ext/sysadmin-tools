#!/usr/bin/env python3
# Excluye rootlessport y pasta (reenvío de puertos de Podman rootless) de beyla.ebpf "apps".
# Idempotente. Uso: parche_beyla_excluir.py /etc/alloy/config.alloy
import sys

p = sys.argv[1]
s = open(p).read()
BLOQUE = (
    '    // rootlessport y pasta solo reenvían puertos de Podman: no son aplicaciones.\n'
    '    // Instrumentarlos hace que Beyla procese todo el tráfico reenviado (en pdesa1,\n'
    '    // el de Grafana, Prometheus y Loki) y lo descarte. Excluidos el 25-11-2026.\n'
    '    exclude_instrument {\n'
    '      exe_path = "{*rootlessport*,*pasta*}"\n'
    '    }\n'
)

ini = s.find('beyla.ebpf "apps" {')
if ini < 0:
    sys.exit("ERROR: no hay beyla.ebpf \"apps\" en %s" % p)
if "exclude_instrument" in s[ini:]:
    print("CAMBIOS: ninguno (ya estaba excluido)")
    sys.exit(0)
disc = s.find("\n  discovery {\n", ini)
inst = s.find("\n    instrument {\n", disc)
fin = s.find("\n    }\n", inst)
siguiente = s.find("\n}\n", ini)  # fin del bloque beyla.ebpf
if min(disc, inst, fin) < 0 or fin > siguiente:
    sys.exit("ERROR: no reconozco la forma del bloque discovery/instrument")
pos = fin + len("\n    }\n")
s = s[:pos] + "\n" + BLOQUE + s[pos:]
open(p, "w").write(s)
print("CAMBIOS: exclude_instrument rootlessport/pasta")
