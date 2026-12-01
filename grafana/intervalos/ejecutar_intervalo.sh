#!/bin/bash
# scrape_interval 15s (sistema, contenedores, sondas y Beyla) en los 4 nodos Podman. Pide la contraseña de sudo en cada uno; se detiene ante el primer error.
# Opcional: alias desde donde retomar.
cd "$(dirname "$0")"
DESDE=${1:-}
for h in ptest2 ptest1 pdesa2 pdesa1; do
  if [ -n "$DESDE" ]; then [ "$h" = "$DESDE" ] && DESDE="" || { echo "(omito $h)"; continue; }; fi
  echo; echo "########## $h"
  scp -q parche_intervalo.py intervalo_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash /tmp/intervalo_nodo.sh" || { echo "FALLÓ en $h: me detengo"; exit 1; }
done
echo; echo "FIN INTERVALOS PODMAN"
