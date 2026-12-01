#!/bin/bash
# Lanza la fase 1 en cada servidor (pide la contraseña de sudo en cada uno). Se detiene ante el primer error.
cd "$(dirname "$0")"
NODOS=( "ptest2:testing:podman" "ptest1:testing:podman" "atest1:testing:apache" "atest2:testing:apache"
        "pdesa2:desarrollo:podman" "sdesa:desarrollo:sap_ase" "pdesa1:desarrollo:podman" )
DESDE=${1:-}   # opcional: alias del primer servidor a procesar (para retomar)
for n in "${NODOS[@]}"; do
  IFS=: read -r h ent tipo <<<"$n"
  if [ -n "$DESDE" ]; then [ "$h" = "$DESDE" ] && DESDE="" || { echo "(omito $h: ya procesado)"; continue; }; fi
  echo; echo "########## $h ($ent / $tipo)"
  scp -q editar_alloy.py fase1_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash /tmp/fase1_nodo.sh $ent $tipo" || { echo "FALLÓ en $h: me detengo"; exit 1; }
done
echo; echo "########## servidor central (deasapodmanuno, usuario usuariopdm)"
scp -q fase1_central.py pdesa1:/tmp/ && ssh -t pdesa1 "sudo -iu usuariopdm python3 /tmp/fase1_central.py; rm -f /tmp/fase1_central.py"
echo; echo "FIN FASE 1"
