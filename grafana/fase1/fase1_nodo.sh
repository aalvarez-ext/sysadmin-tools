#!/bin/bash
# Fase 1 en un nodo con Alloy. Se ejecuta como root: sudo bash /tmp/fase1_nodo.sh <entorno> <tipo>
set -u
ENT=$1; TIPO=$2; C=/etc/alloy/config.alloy
PY=$(command -v python3 || echo /usr/libexec/platform-python)
B=$C.bak-fase1-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo $B"
restaurar() { echo "!! $1: restauro el respaldo"; cp -p "$B" "$C"; systemctl restart alloy; rm -f /tmp/editar_alloy.py /tmp/fase1_nodo.sh; exit 1; }
"$PY" /tmp/editar_alloy.py "$C" "$ENT" "$TIPO" || restaurar "falló la edición"
alloy fmt "$C" >/dev/null || restaurar "sintaxis inválida"
systemctl restart alloy; sleep 25
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || { journalctl -u alloy --since "-1 min" --no-pager | tail -6; restaurar "Alloy no quedó listo"; }
echo "OK $(hostname): Alloy activo y listo"
journalctl -u alloy --since "-30 sec" -p err --no-pager | grep -v '^-- ' | tail -3
rm -f /tmp/editar_alloy.py /tmp/fase1_nodo.sh
