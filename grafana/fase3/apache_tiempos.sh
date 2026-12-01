#!/bin/bash
# Fase 3 en un Apache (como root): log aparte con tiempo de respuesta (%D) y backend, sin tocar
# los logs existentes (GlobalLog en un archivo nuevo de conf.d), y métricas en Alloy.
set -u
CONF=/etc/httpd/conf.d/zz-monitoreo-tiempos.conf; C=/etc/alloy/config.alloy
B=$C.bak-fase3-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo Alloy $B"
deshacer() { echo "!! $1: deshago"; rm -f "$CONF"; httpd -t >/dev/null 2>&1 && systemctl reload httpd; cp -p "$B" "$C"; systemctl restart alloy; rm -f /tmp/apache_tiempos.sh /tmp/apache_alloy.py; exit 1; }
cat > "$CONF" <<'CFG'
# Monitoreo Grafana (24-11-2026): log aparte con tiempo de respuesta y backend del proxy.
# No modifica los logs existentes. Para quitarlo: borrar este archivo y recargar httpd.
LogFormat "%{%Y-%m-%dT%H:%M:%S}t %v %>s %D \"%{BALANCER_WORKER_NAME}e\" %m" monitoreo_tiempos
GlobalLog "logs/monitoreo_tiempos_log" monitoreo_tiempos
CFG
httpd -t 2>&1 | tail -2; httpd -t >/dev/null 2>&1 || deshacer "httpd -t falló"
systemctl reload httpd || deshacer "reload falló"; sleep 3
curl -sk -o /dev/null https://127.0.0.1/ ; curl -s -o /dev/null http://127.0.0.1/ ; sleep 2
echo "   monitoreo_tiempos_log: $(wc -l < /var/log/httpd/monitoreo_tiempos_log 2>/dev/null || echo NO EXISTE) líneas | ejemplo: $(tail -1 /var/log/httpd/monitoreo_tiempos_log 2>/dev/null)"
sudo -u alloy head -c1 /var/log/httpd/monitoreo_tiempos_log >/dev/null 2>&1 && echo "   alloy puede leerlo" || deshacer "alloy no puede leer el log"
PY=$(command -v python3 || echo /usr/libexec/platform-python)
"$PY" /tmp/apache_alloy.py "$C" || deshacer "falló la edición de Alloy"
alloy fmt "$C" >/dev/null && alloy validate "$C" >/tmp/v.out 2>&1 || { tail -5 /tmp/v.out; deshacer "alloy validate falló"; }
systemctl restart alloy; sleep 30
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || deshacer "Alloy no quedó listo"
echo "OK $(hostname): httpd recargado y Alloy listo"
rm -f /tmp/apache_tiempos.sh /tmp/apache_alloy.py /tmp/v.out
