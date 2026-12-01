#!/bin/bash
# Excluye rootlessport y pasta de Beyla. Por defecto solo en pdesa1 (deasapodmanuno).
# Uso: bash ejecutar.sh [alias...]   ej.: bash ejecutar.sh pdesa1 pdesa2 ptest1 ptest2
# Pide la contraseña de sudo en cada servidor. Se detiene ante el primer error.
cd "$(dirname "$0")"
NODOS=("$@"); [ ${#NODOS[@]} -eq 0 ] && NODOS=(pdesa1)
for h in "${NODOS[@]}"; do
  echo; echo "########## $h"
  scp -q parche_beyla_excluir.py beyla_excluir_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash /tmp/beyla_excluir_nodo.sh" || { echo "FALLÓ en $h: me detengo"; exit 1; }
done
echo; echo "FIN: revisar CPU de Beyla en Grafana (Salud del Stack → CPU de Alloy) en unos 15 minutos"
