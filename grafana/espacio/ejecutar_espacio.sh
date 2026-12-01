#!/bin/bash
# SOLO LECTURA. Pide la contraseña de sudo en cada servidor.
cd "$(dirname "$0")"
for h in pdesa1 pdesa2 ptest1 ptest2 atest1 atest2 sdesa; do
  echo; echo "########## $h"
  scp -q espacio_nodo.sh "$h":/tmp/ && ssh -t "$h" "sudo bash /tmp/espacio_nodo.sh" || echo "FALLÓ en $h (sigo con el siguiente)"
done
echo; echo "FIN ESPACIO"
