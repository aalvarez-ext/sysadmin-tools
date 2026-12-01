#!/bin/bash
# desabatbic, 25-11-2026: Infocom pasa de moldesa a infocomdesa.
# Se ejecuta como root (sudo /bin/su -) con los archivos en /tmp/bdesa-monitoreo.
# No toca scripts, datos ni líneas de proceso del crontab; solo lo de monitoreo.
set -u
S=/tmp/bdesa-monitoreo; TS=$(date +%Y%m%d%H%M%S); U=infocomdesa; M=/home/$U/monitoreo; V=moldesa

echo "== 1. Permisos: textfile y lectura de logs para Alloy (ACL)"
setfacl -m u:$U:x /var/lib/alloy; setfacl -m u:$U:rwx /var/lib/alloy/textfile
for d in /home/$U /home/$U/mol_shell /home/$U/mol_supcam /u01/$U /u01/$U/mol_datos /u01/$U/mol_datos/mol_apl; do setfacl -m u:alloy:x "$d"; done
D=/u01/$U/mol_datos/mol_apl/mol_log
setfacl -m u:alloy:rx "$D"; setfacl -d -m u:alloy:r "$D"; find "$D" -maxdepth 1 -type f -exec setfacl -m u:alloy:r {} +
setfacl -m u:alloy:r /home/$U/mol_shell/procesaEnviosMCC.log /home/$U/mol_shell/procesaEnviosFACT.log
getfacl -p "$D" | grep alloy

echo "== 2. Recolector en $M (dueño $U); la copia traída de testbatbic queda aparte"
[ -d $M ] && mv $M $M.copia-testbatbic-$TS
install -d -o $U -g $U -m 755 $M $M/logs $M/estado
install -o $U -g $U -m 755 $S/export_batch_metrics.sh $S/copiar_log_incremental.py $M/
install -o $U -g $U -m 644 $S/batch_monitor.infocomdesa.conf $M/batch_monitor.conf
crontab -l -u $U > $M/crontab.antes-monitoreo.txt; chown $U:$U $M/crontab.antes-monitoreo.txt
antes=$(wc -l < $M/crontab.antes-monitoreo.txt)
if ! crontab -l -u $U | grep -q "monitoreo/export_batch_metrics.sh"; then
  { crontab -l -u $U; echo "* * * * * $M/export_batch_metrics.sh >/dev/null 2>&1   # monitoreo Grafana (solo lectura)"; } > $S/crontab.nuevo
  [ "$(wc -l < $S/crontab.nuevo)" -eq $((antes+1)) ] && crontab -u $U $S/crontab.nuevo; rm -f $S/crontab.nuevo
fi
echo "crontab $U: antes $antes, ahora $(crontab -l -u $U | wc -l)"; diff $M/crontab.antes-monitoreo.txt <(crontab -l -u $U)
su - $U -c "$M/export_batch_metrics.sh"; ls -l /var/lib/alloy/textfile

echo "== 3. Retiro de $V (solo la línea de monitoreo de su crontab y su archivo de métricas)"
crontab -l -u $V > /home/$V/monitoreo/crontab.antes-retiro-$TS.txt
crontab -l -u $V | grep -v "monitoreo/export_batch_metrics.sh" > $S/crontab.$V
if [ "$(wc -l < $S/crontab.$V)" -eq $(( $(crontab -l -u $V | wc -l) - 1 )) ]; then crontab -u $V $S/crontab.$V; fi; rm -f $S/crontab.$V
diff /home/$V/monitoreo/crontab.antes-retiro-$TS.txt <(crontab -l -u $V)
rm -f /var/lib/alloy/textfile/batch_$V.prom
setfacl -x u:$V /var/lib/alloy/textfile; setfacl -x u:$V /var/lib/alloy
setfacl -x u:alloy /home/$V /u01/$V
getfacl -p /var/lib/alloy/textfile | grep user:

echo "== 4. Config Alloy"
cp -p /etc/alloy/config.alloy /etc/alloy/config.alloy.bak-$TS
install -m 644 $S/config.alloy /etc/alloy/config.alloy
if ! /usr/bin/alloy validate /etc/alloy/config.alloy; then cp -p /etc/alloy/config.alloy.bak-$TS /etc/alloy/config.alloy; echo "ABORTO: restaurado"; exit 1; fi
systemctl restart alloy; sleep 15; systemctl is-active alloy
journalctl -u alloy --since "-1min" --no-pager | grep -i -E "level=(error|warn)" | cut -c1-250 | tail -10
echo LISTO
