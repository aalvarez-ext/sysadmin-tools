#!/bin/bash
# Fase 3 en desasybase (como root): consulta testigo en el recolector de sybase. Respaldo y prueba.
set -u
F=/home/sybase/scripts/export_ase_metrics.sh; B=$F.bak-fase3-$(date +%Y%m%d%H%M%S)
cp -p "$F" "$B"; echo "== $(hostname): respaldo $B"
PY=$(command -v python3 || echo /usr/libexec/platform-python)
"$PY" /tmp/sap_testigo.py "$F" || { cp -p "$B" "$F"; echo "!! restaurado"; exit 1; }
bash -n "$F" || { cp -p "$B" "$F"; echo "!! sintaxis inválida: restaurado"; exit 1; }
(cd /tmp && su - sybase -c "$F") ; grep -E '^sap_ase_(canary_seconds|up)' /var/lib/alloy/textfile/sap_ase.prom
grep -q sap_ase_canary_seconds /var/lib/alloy/textfile/sap_ase.prom || { cp -p "$B" "$F"; echo "!! sin métrica testigo: restaurado"; exit 1; }
echo "OK $(hostname): consulta testigo activa"
rm -f /tmp/sap_testigo.py /tmp/sap_testigo.sh
