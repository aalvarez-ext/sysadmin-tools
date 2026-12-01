#!/usr/bin/env python3
# Cambia el selector de beyla.ebpf "apps" de open_ports a exe_path "*java*". Idempotente.
# Motivo: con open_ports, Beyla barre los puertos de TODOS los procesos (lee /proc/*/net/tcp*),
# lo que en pdesa1 costaba ~12 % de CPU. Todas las apps de los nodos Podman son java.
# Uso: parche_beyla_java.py /etc/alloy/config.alloy
import sys

p = sys.argv[1]
s = open(p).read()
ini = s.find('beyla.ebpf "apps" {')
if ini < 0:
    sys.exit('ERROR: no hay beyla.ebpf "apps" en %s' % p)
fin = s.find("\n}\n", ini)
bloque = s[ini:fin]
VIEJO = '      open_ports = "10000-13999"\n'
NUEVO = ('      // Antes open_ports = "10000-13999": obligaba a barrer los puertos de todos los\n'
         '      // procesos (/proc/*/net/tcp). Cambiado a ejecutable java el 25-11-2026.\n'
         '      exe_path = "*java*"\n')
if 'exe_path = "*java*"' in bloque:
    print("CAMBIOS: ninguno (ya usa exe_path java)")
    sys.exit(0)
if bloque.count(VIEJO) != 1:
    sys.exit("ERROR: no encontré exactamente un open_ports = \"10000-13999\" en beyla.ebpf")
s = s[:ini] + bloque.replace(VIEJO, NUEVO) + s[fin:]
open(p, "w").write(s)
print("CAMBIOS: selector open_ports -> exe_path \"*java*\"")
