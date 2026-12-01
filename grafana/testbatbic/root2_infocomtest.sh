#!/bin/bash
# testbatbic, paso root 2: recolector de infocomtest (archivos y crontab de infocomtest) + lectura de sus logs + config Alloy.
set -u
S=/tmp/btest-monitoreo; TS=$(date +%Y%m%d%H%M%S); U=infocomtest; M=/home/$U/monitoreo
echo "== 1. Permisos de lectura para Alloy (ACL)"
for d in /home/$U /home/$U/mol_shell /home/$U/mol_supcam /u01/$U /u01/$U/mol_datos /u01/$U/mol_datos/mol_apl; do setfacl -m u:alloy:x "$d"; done
D=/u01/$U/mol_datos/mol_apl/mol_log
setfacl -m u:alloy:rx "$D"; setfacl -d -m u:alloy:r "$D"; find "$D" -maxdepth 1 -type f -mmin -1440 -exec setfacl -m u:alloy:r {} +
getfacl -p "$D" | grep alloy
echo "== 2. Recolector en $M (dueño $U)"
install -d -o $U -g $U -m 755 $M $M/logs $M/estado
install -o $U -g $U -m 755 $S/export_batch_metrics.sh $S/copiar_log_incremental.py $M/
install -o $U -g $U -m 644 $S/batch_monitor.infocomtest.conf $M/batch_monitor.conf
[ -f $M/crontab.antes-monitoreo.txt ] || { crontab -l -u $U > $M/crontab.antes-monitoreo.txt; chown $U:$U $M/crontab.antes-monitoreo.txt; }
antes=$(wc -l < $M/crontab.antes-monitoreo.txt)
if ! crontab -l -u $U | grep -q "monitoreo/export_batch_metrics.sh"; then
  { crontab -l -u $U; echo "* * * * * $M/export_batch_metrics.sh >/dev/null 2>&1   # monitoreo Grafana (solo lectura)"; } > $S/crontab.nuevo
  [ "$(wc -l < $S/crontab.nuevo)" -eq $((antes+1)) ] && crontab -u $U $S/crontab.nuevo; rm -f $S/crontab.nuevo
fi
echo "crontab: antes $antes, ahora $(crontab -l -u $U | wc -l)"; diff $M/crontab.antes-monitoreo.txt <(crontab -l -u $U)
su - $U -c "$M/export_batch_metrics.sh"; ls -l /var/lib/alloy/textfile
echo "== 3. Config Alloy"
cp -p /etc/alloy/config.alloy /etc/alloy/config.alloy.bak-$TS
install -m 644 $S/config.alloy /etc/alloy/config.alloy
if ! /usr/bin/alloy validate /etc/alloy/config.alloy; then cp -p /etc/alloy/config.alloy.bak-$TS /etc/alloy/config.alloy; echo "ABORTO: restaurado"; exit 1; fi
systemctl restart alloy; sleep 15; systemctl is-active alloy
journalctl -u alloy --since "-1min" --no-pager | grep -i -E "level=(error|warn)" | cut -c1-250 | tail -10
echo LISTO root2
