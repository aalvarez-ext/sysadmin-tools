#!/bin/bash
# Recolector batch cada 30s (como root, vía sudo /bin/su -). Uso: USUARIOS="bicqa infocomtest" bash -s
# Solo reemplaza la línea de monitoreo de cada crontab; las líneas de proceso quedan idénticas.
set -u
for U in $USUARIOS; do
  M=/home/$U/monitoreo; S=$(mktemp -d)
  crontab -l -u $U > $S/antes
  R=$M/crontab.antes-30s-$(date +%Y%m%d%H%M%S).txt; install -o $U -g $U -m 600 $S/antes $R
  grep -v 'monitoreo/export_batch_metrics.sh' $S/antes > $S/procesos
  { cat $S/procesos
    echo "* * * * * flock -n $M/.recolector.lock $M/export_batch_metrics.sh >/dev/null 2>&1   # monitoreo Grafana (solo lectura)"
    echo "* * * * * sleep 30; flock -n $M/.recolector.lock $M/export_batch_metrics.sh >/dev/null 2>&1   # monitoreo Grafana (solo lectura, +30s)"
  } > $S/nuevo
  if [ "$(wc -l < $S/nuevo)" -eq $(( $(wc -l < $S/antes) + 1 )) ] && diff -q $S/procesos <(crontab -l -u $U | grep -v 'monitoreo/export_batch_metrics.sh') >/dev/null; then
    crontab -u $U $S/nuevo
    echo "== $U: $(wc -l < $S/antes) -> $(crontab -l -u $U | wc -l) líneas (respaldo $R)"
    diff $S/antes <(crontab -l -u $U)
    diff -q $S/procesos <(crontab -l -u $U | grep -v 'monitoreo/export_batch_metrics.sh') >/dev/null && echo "   líneas de proceso idénticas"
  else
    echo "!! $U: verificación previa falló, no cambio nada"
  fi
  rm -rf $S
done
