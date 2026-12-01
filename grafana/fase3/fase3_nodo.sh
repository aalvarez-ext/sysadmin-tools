#!/bin/bash
# Fase 3 en un nodo Podman (como root): sudo bash /tmp/fase3_nodo.sh
set -u
C=/etc/alloy/config.alloy
PY=$(command -v python3 || echo /usr/libexec/platform-python)
B=$C.bak-fase3-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo $B"
restaurar() { echo "!! $1: restauro el respaldo"; cp -p "$B" "$C"; systemctl restart alloy; rm -f /tmp/agregar_apps_podman.py /tmp/fase3_nodo.sh; exit 1; }
"$PY" /tmp/agregar_apps_podman.py "$C" || restaurar "falló la edición"
alloy fmt "$C" >/dev/null || restaurar "sintaxis inválida"
alloy validate "$C" >/tmp/alloy_validate.out 2>&1 || { tail -5 /tmp/alloy_validate.out; restaurar "alloy validate falló"; }
systemctl restart alloy; sleep 30
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || { journalctl -u alloy --since "-1 min" --no-pager | tail -6; restaurar "Alloy no quedó listo"; }
echo "OK $(hostname): Alloy activo y listo"
m=$(curl -s localhost:12345/metrics)
echo "   archivos de apps leyendo: $(echo "$m" | grep -E '^loki_source_file_files_active_total\{component_id="loki.source.file.leer_logs_apps"' | awk '{print $2}')"
echo "   sondas: $(echo "$m" | grep -c 'prometheus_target_scrape_pool' >/dev/null; curl -s 'localhost:12345/api/v0/web/components/discovery.relabel.sondas_tcp' | grep -o '"__address__\|"address"' | wc -l) objetivos tcp (aprox.)"
journalctl -u alloy --since "-40 sec" -p err --no-pager | grep -v '^-- ' | tail -3
rm -f /tmp/agregar_apps_podman.py /tmp/fase3_nodo.sh /tmp/alloy_validate.out
