#!/bin/bash
# Vuelve el recolector batch a cada minuto restaurando el respaldo crontab.antes-30s-*.txt,
# solo si las líneas de proceso no cambiaron desde ese respaldo. Uso: USUARIOS="..." bash -s
set -u
for U in $USUARIOS; do
  M=/home/$U/monitoreo; R=$(ls -1t $M/crontab.antes-30s-*.txt 2>/dev/null | head -1)
  [ -n "$R" ] || { echo "!! $U: no hay respaldo, no cambio nada"; continue; }
  if diff -q <(grep -v 'monitoreo/export_batch_metrics.sh' "$R") <(crontab -l -u $U | grep -v 'monitoreo/export_batch_metrics.sh') >/dev/null; then
    A=$(crontab -l -u $U | wc -l); crontab -u $U "$R"
    echo "== $U: $A -> $(crontab -l -u $U | wc -l) líneas (restaurado $R)"
    diff "$R" <(crontab -l -u $U) >/dev/null && echo "   idéntico al crontab previo al cambio"
    crontab -l -u $U | grep monitoreo
    rm -f $M/.recolector.lock
  else
    echo "!! $U: las líneas de proceso cambiaron desde el respaldo, no cambio nada"
  fi
done
