#!/bin/bash
# SOLO LECTURA: cuánto ocupa el monitoreo en este servidor. sudo bash /tmp/espacio_nodo.sh
echo "== $(hostname) $(date '+%F %T')"
echo "-- Alloy (/var/lib/alloy)"; du -sh /var/lib/alloy 2>/dev/null; du -sh /var/lib/alloy/* /var/lib/alloy/data/* 2>/dev/null | sort -h | tail -6
echo "-- Config y respaldos de Alloy"; du -sh /etc/alloy 2>/dev/null; ls /etc/alloy | grep -c bak
echo "-- Binario Alloy"; du -sh /usr/bin/alloy 2>/dev/null
echo "-- journald"; journalctl --disk-usage; grep -hE '^\s*(SystemMaxUse|Storage|MaxRetentionSec)' /etc/systemd/journald.conf /etc/systemd/journald.conf.d/*.conf 2>/dev/null
if [ -d /var/log/httpd ]; then
  echo "-- Apache: log de tiempos del monitoreo"; ls -la --time-style=+%F /var/log/httpd/ | grep -i monitoreo; grep -l "httpd" /etc/logrotate.d/* 2>/dev/null | xargs -r grep -hE "^/|rotate|daily|weekly|size|maxsize" 2>/dev/null
fi
if [ -d /home/sybase/scripts ]; then echo "-- SAP: recolector"; ls -la /home/sybase/scripts | grep -iE "export_ase|bak"; du -sh /var/lib/alloy/textfile 2>/dev/null; fi
if id usuariopdm >/dev/null 2>&1; then
  H=$(getent passwd usuariopdm | cut -d: -f6)
  echo "-- usuariopdm: volúmenes y directorio del stack"
  for v in "$H"/.local/share/containers/storage/volumes/*/; do du -sh "$v" 2>/dev/null; done | sort -h | tail -8
  du -sh "$H"/monitoreo 2>/dev/null
  du -sh "$H"/.local/share/containers/storage/overlay 2>/dev/null
fi
echo "-- Podman exporter / Beyla (si hay)"; ls -la /usr/local/bin 2>/dev/null | grep -iE "podman_exporter|prometheus-podman|beyla"
df -h / | tail -1
rm -f /tmp/espacio_nodo.sh
