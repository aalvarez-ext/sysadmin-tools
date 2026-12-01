#!/bin/bash
# Renombre de "servicio" en un nodo Podman (como root): sudo bash /tmp/servicio_nombres_nodo.sh
set -u
C=/etc/alloy/config.alloy
PY=$(command -v python3 || echo /usr/libexec/platform-python)
B=$C.bak-servicio-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo $B"
restaurar() { echo "!! $1: restauro el respaldo"; cp -p "$B" "$C"; systemctl restart alloy; rm -f /tmp/parche_servicio_nombres.py /tmp/servicio_nombres_nodo.sh; exit 1; }
"$PY" /tmp/parche_servicio_nombres.py "$C" || restaurar "falló la edición"
alloy fmt "$C" >/dev/null || restaurar "sintaxis inválida"
alloy validate "$C" >/tmp/alloy_validate.out 2>&1 || { tail -5 /tmp/alloy_validate.out; restaurar "alloy validate falló"; }
systemctl restart alloy; sleep 40
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || { journalctl -u alloy --since "-1 min" --no-pager | tail -8; restaurar "Alloy no quedó listo"; }
echo "OK $(hostname): Alloy activo y listo"
journalctl -u alloy --since "-50 sec" -p err --no-pager | grep -v '^-- ' | tail -4
rm -f /tmp/parche_servicio_nombres.py /tmp/servicio_nombres_nodo.sh /tmp/alloy_validate.out
