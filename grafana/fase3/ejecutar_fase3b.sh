#!/bin/bash
# Fase 3b: parche sondas/RUT (+ Beyla en ptest2), tiempos de Apache (atest1) y consulta testigo SAP (sdesa).
# Pide la contraseña de sudo en cada servidor. Se detiene ante el primer error. Opcional: alias desde donde retomar.
cd "$(dirname "$0")"
DESDE=${1:-}
paso() { # alias archivos... -- comando
  local h=$1; shift; local files=(); while [ "$1" != "--" ]; do files+=("$1"); shift; done; shift
  if [ -n "$DESDE" ]; then [ "$h" = "$DESDE" ] && DESDE="" || { echo "(omito $h)"; return 0; }; fi
  echo; echo "########## $h"
  scp -q "${files[@]}" "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash $*" || { echo "FALLÓ en $h: me detengo"; exit 1; }
}
paso ptest2 parche_fase3b.py fase3b_nodo.sh -- /tmp/fase3b_nodo.sh --beyla
paso ptest1 parche_fase3b.py fase3b_nodo.sh -- /tmp/fase3b_nodo.sh
paso pdesa2 parche_fase3b.py fase3b_nodo.sh -- /tmp/fase3b_nodo.sh
paso pdesa1 parche_fase3b.py fase3b_nodo.sh -- /tmp/fase3b_nodo.sh
paso atest1 apache_tiempos.sh apache_alloy.py -- /tmp/apache_tiempos.sh
paso sdesa sap_testigo.py sap_testigo.sh -- /tmp/sap_testigo.sh
echo; echo "FIN FASE 3B"
