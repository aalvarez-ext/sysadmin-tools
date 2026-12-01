#!/bin/bash
# Renombre de "servicio" en los logs de archivo (apps_logs) de los 4 nodos Podman.
# Pide la contraseña de sudo en cada servidor. Se detiene ante el primer error. Opcional: alias desde donde retomar.
cd "$(dirname "$0")"
DESDE=${1:-}
paso() {
  local h=$1
  if [ -n "$DESDE" ]; then [ "$h" = "$DESDE" ] && DESDE="" || { echo "(omito $h)"; return 0; }; fi
  echo; echo "########## $h"
  scp -q parche_servicio_nombres.py servicio_nombres_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash /tmp/servicio_nombres_nodo.sh" || { echo "FALLÓ en $h: me detengo"; exit 1; }
}
paso ptest2
paso ptest1
paso pdesa2
paso pdesa1
echo; echo "FIN RENOMBRE SERVICIO"
