#!/bin/bash
# Central (recorte de métricas + reglas) y Beyla en los 3 nodos Podman restantes. Una contraseña por servidor.
cd "$(dirname "$0")/.."
DESDE=${1:-}
omitir() { if [ -n "$DESDE" ]; then [ "$1" = "$DESDE" ] && DESDE="" || { echo "(omito $1)"; return 0; }; fi; return 1; }
if ! omitir central; then
  echo "########## central (deasapodmanuno, usuariopdm)"
  ssh -t pdesa1 "sudo -iu usuariopdm python3 /tmp/fase2/central_fase5.py; rm -rf /tmp/fase2" || { echo "FALLÓ el central: me detengo"; exit 1; }
fi
for h in ptest1 pdesa2 pdesa1; do
  omitir $h && continue
  echo; echo "########## Beyla en $h"
  scp -q fase3/parche_fase3b.py fase3/fase3b_nodo.sh "$h":/tmp/ || { echo "FALLÓ la copia a $h"; exit 1; }
  ssh -t "$h" "sudo bash /tmp/fase3b_nodo.sh --beyla" || { echo "FALLÓ en $h: me detengo"; exit 1; }
done
echo; echo "FIN FASE 5"
