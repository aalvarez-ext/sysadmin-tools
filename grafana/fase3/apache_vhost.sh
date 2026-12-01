#!/bin/bash
# testapacheuno (como root): corrige la etiqueta vhost del log de tiempos en Alloy (ver apache_vhost_alloy.py).
# No toca Apache. Respalda config.alloy y lo restaura solo si algo falla.
# Uso: scp fase3/apache_vhost.sh fase3/apache_vhost_alloy.py atest1:/tmp/ && ssh -t atest1 sudo bash /tmp/apache_vhost.sh
set -u
C=/etc/alloy/config.alloy
B=$C.bak-vhost-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo Alloy $B"
deshacer() { echo "!! $1: restauro $B"; cp -p "$B" "$C"; systemctl restart alloy; rm -f /tmp/apache_vhost.sh /tmp/apache_vhost_alloy.py /tmp/v.out; exit 1; }
PY=$(command -v python3 || echo /usr/libexec/platform-python)
"$PY" /tmp/apache_vhost_alloy.py "$C" || deshacer "falló la edición"
if cmp -s "$B" "$C"; then echo "Sin cambios: ya estaba aplicado"; rm -f "$B" /tmp/apache_vhost.sh /tmp/apache_vhost_alloy.py; exit 0; fi
alloy validate "$C" >/tmp/v.out 2>&1 || { tail -5 /tmp/v.out; deshacer "alloy validate falló"; }
systemctl restart alloy; sleep 30
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || deshacer "Alloy no quedó listo"
echo "   Alloy listo. Espero 60 s para contar peticiones por vhost..."; sleep 60
journalctl -u alloy --since "-2min" --no-pager 2>/dev/null | grep -iE 'template|tiempos_apache' | tail -3
echo "   Peticiones por vhost desde el reinicio (métrica local de Alloy):"
curl -s localhost:12345/metrics | grep '^loki_process_custom_apache_request_duration_microseconds_count' \
  | sed -E 's/.*vhost="([^"]*)".*\} ([0-9.e+]+)$/\1 \2/' | awk '{n[$1]+=$2} END{for(v in n) printf "     %-40s %d\n", v, n[v]}' | sort
curl -s localhost:12345/metrics | grep -q 'vhost="monitoreo-interno"' || deshacer "no aparece vhost=monitoreo-interno: la plantilla no está funcionando"
echo "OK $(hostname): etiqueta vhost corregida. Respaldo en $B"
rm -f /tmp/apache_vhost.sh /tmp/apache_vhost_alloy.py /tmp/v.out
