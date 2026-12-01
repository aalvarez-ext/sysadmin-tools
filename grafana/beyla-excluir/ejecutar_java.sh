#!/bin/bash
# Cambia el selector de Beyla a procesos java (sin barrido de puertos). Por defecto solo en pdesa1.
# Uso: bash ejecutar_java.sh [alias...]   ej.: bash ejecutar_java.sh pdesa1 pdesa2 ptest1 ptest2
# Pide la contraseña de sudo en cada servidor. Se detiene ante el primer error.
cd "$(dirname "$0")"
NODOS=("$@"); [ ${#NODOS[@]} -eq 0 ] && NODOS=(pdesa1)
for h in "${NODOS[@]}"; do
  echo; echo "########## $h"
  scp -q parche_beyla_java.py beyla_java_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash /tmp/beyla_java_nodo.sh" || { echo "FALLÓ en $h: me detengo"; exit 1; }
done
echo; echo "FIN: revisar CPU de Beyla en Grafana (Salud del Stack → CPU de Alloy) en unos 15 minutos"
