#!/bin/bash
# En un nodo Podman, como root: sudo bash /tmp/beyla_excluir_nodo.sh
# Respalda config.alloy, agrega la exclusión, valida, reinicia Alloy y restaura si algo falla.
set -u
C=/etc/alloy/config.alloy
PY=$(command -v python3 || echo /usr/libexec/platform-python)
B=$C.bak-beyla-excluir-$(date +%Y%m%d%H%M%S); cp -p "$C" "$B"; echo "== $(hostname): respaldo $B"
limpiar() { rm -f /tmp/parche_beyla_excluir.py /tmp/beyla_excluir_nodo.sh /tmp/alloy_validate.out; }
restaurar() { echo "!! $1: restauro el respaldo"; cp -p "$B" "$C"; systemctl restart alloy; limpiar; exit 1; }
SALIDA=$("$PY" /tmp/parche_beyla_excluir.py "$C") || restaurar "falló la edición"
echo "   $SALIDA"
if [ "$SALIDA" = "CAMBIOS: ninguno (ya estaba excluido)" ]; then rm -f "$B"; limpiar; exit 0; fi
alloy fmt "$C" >/dev/null || restaurar "sintaxis inválida"
alloy validate "$C" >/tmp/alloy_validate.out 2>&1 || { tail -5 /tmp/alloy_validate.out; restaurar "alloy validate falló"; }
systemctl restart alloy; sleep 40
systemctl is-active -q alloy && curl -sf localhost:12345/-/ready >/dev/null || { journalctl -u alloy --since "-1 min" --no-pager | tail -8; restaurar "Alloy no quedó listo"; }
echo "OK $(hostname): Alloy activo y listo"
curl -s localhost:12345/api/v0/web/components/beyla.ebpf.apps | grep -oE '"health":\{"state":"[a-z]+","message":"[^"]{0,160}' | head -1
journalctl -u alloy --since "-50 sec" -p err --no-pager | grep -v '^-- ' | tail -4
limpiar
