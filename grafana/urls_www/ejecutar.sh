#!/bin/bash
# Copia agregar_www.py al servidor central y lo ejecuta como usuariopdm (pide la contraseña de sudo).
cd "$(dirname "$0")"
scp -q agregar_www.py pdesa1:/tmp/ || { echo "FALLÓ la copia"; exit 1; }
ssh -t pdesa1 "sudo -iu usuariopdm python3 /tmp/agregar_www.py; r=\$?; sudo rm -f /tmp/agregar_www.py; exit \$r"
