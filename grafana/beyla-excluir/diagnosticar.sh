#!/bin/bash
# Diagnóstico de CPU de Beyla, solo lectura. Por defecto en pdesa1 (problema) y pdesa2 (referencia).
# Uso: bash diagnosticar.sh [alias...]. Pide la contraseña de sudo en cada servidor.
cd "$(dirname "$0")"
# DIAG=diag2 bash diagnosticar.sh pdesa1  → corre el diagnóstico 2 (qué procesos revisa Beyla)
D=${DIAG:-diag}
NODOS=("$@"); [ ${#NODOS[@]} -eq 0 ] && NODOS=(pdesa1 pdesa2)
mkdir -p diagnostico
for h in "${NODOS[@]}"; do
  echo; echo "########## $h"
  scp -q ${D}_beyla_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; continue; }
  ssh -t "$h" "sudo bash /tmp/${D}_beyla_nodo.sh" || echo "(el diagnóstico en $h terminó con error)"
  scp -q "$h:/tmp/${D}_beyla_*.txt" diagnostico/ && echo "copiado a beyla-excluir/diagnostico/"
done
